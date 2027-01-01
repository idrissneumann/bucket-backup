// Package backup uploads the file of the day to the buckets, then removes the
// expired ones.
package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"bucket-backup/internal/config"
	"bucket-backup/internal/dateformat"
	"bucket-backup/internal/notify"
	"bucket-backup/internal/storage"
	"bucket-backup/internal/target"
)

// Notifier is told about the backups. Its errors are only logged.
type Notifier interface {
	Started(ctx context.Context, b notify.Backup) error
	Done(ctx context.Context, b notify.Backup, size int64, took time.Duration) error
	Failed(ctx context.Context, b notify.Backup, reason error) error
}

// Runner runs the batch once.
type Runner struct {
	Config config.Config
	Now    time.Time
	Out    io.Writer
	Err    io.Writer
	Notifier
}

// Run handles BUCKET_*, then BUCKET_*_1, BUCKET_*_2... until one is missing. A
// bucket which fails doesn't stop the others.
func (r Runner) Run(ctx context.Context) error {
	r.Now = r.Now.UTC()
	var failures []error
	found := false
	for i := 0; ; i++ {
		suffix := ""
		if i > 0 {
			suffix = fmt.Sprintf("_%d", i)
		}
		b := config.BucketFromEnv(suffix)
		r.log("apply_bucket_backup", "suffix=%s endpoint=%s bucket_name=%s", b.Suffix, b.Endpoint, b.Name)
		if b.Complete() {
			found = true
			failures = append(failures, r.apply(ctx, b))
		} else if i > 0 {
			break
		}
	}
	r.log("main", "No more backup buckets...")
	if !found {
		failures = append(failures, r.fail("main", errors.New("no bucket is configured: BUCKET_ENDPOINT, BUCKET_ACCESS_KEY and BUCKET_SECRET_KEY are required")))
	}
	return errors.Join(failures...)
}

func (r Runner) apply(ctx context.Context, b config.Bucket) error {
	t := target.Resolve(b.Endpoint, b.Name)
	client, err := storage.New(t.Endpoint, b.AccessKey, b.SecretKey)
	if err != nil {
		if !r.Config.DisableBackup {
			r.notified(r.Failed(ctx, notice(t, r.path(t)), err))
		}
		return r.fail("apply_bucket_backup", err)
	}
	var failures []error
	if !r.Config.DisableBackup {
		if err := r.backup(ctx, client, t); err != nil {
			failures = append(failures, r.fail("bucket_backup", err))
			if r.Config.FailOnError {
				return errors.Join(failures...)
			}
		}
	}
	if !r.Config.DisableClean {
		if err := r.clean(ctx, client, t); err != nil {
			failures = append(failures, r.fail("clean_backups", err))
		}
	}
	return errors.Join(failures...)
}

func (r Runner) backup(ctx context.Context, client *storage.Client, t target.Target) error {
	path, start := r.path(t), time.Now()
	r.log("bucket_backup", "region=%s, bucket_name=%s, endpoint=%s", t.Region, t.Bucket, t.Endpoint)
	r.log("bucket_backup", "Copying backup file. %s -> %s", r.Config.Location, path)
	r.notified(r.Started(ctx, notice(t, path)))
	size, err := client.Upload(ctx, r.Config.Location, path)
	if err != nil {
		// even when the batch is interrupted
		r.notified(r.Failed(context.WithoutCancel(ctx), notice(t, path), err))
		return fmt.Errorf("unable to copy %q to %s: %w", r.Config.Location, path, err)
	}
	r.log("bucket_backup", "Copied %d bytes", size)
	r.notified(r.Done(ctx, notice(t, path), size, time.Since(start)))
	return nil
}

// path is where the backup of the day goes. With a time in DATE_FORMAT, it's
// the one of the file when its name has it, rather than the one of the upload.
func (r Runner) path(t target.Target) string {
	date := dateformat.Format(r.Now, r.Config.DateFormat)
	if dateformat.HasClock(r.Config.DateFormat) {
		days, _ := r.Config.Retention()
		if m := datesToKeep(r.Now, days, r.Config.DateFormat).FindStringSubmatch(r.Config.FileName); m != nil {
			date = m[2]
		}
	}
	return t.Path(r.Config.Folder) + "/" + date + "." + r.Config.Extension()
}

func (r Runner) clean(ctx context.Context, client *storage.Client, t target.Target) error {
	if r.Config.Folder == "" {
		r.log("clean_backups", "Nothing is removed at the root of a bucket: BACKUP_FOLDER is empty")
		return nil
	}
	days, err := r.Config.Retention()
	if err != nil {
		return err
	}
	// the last two: a new DATE_FORMAT doesn't remove the recent backups
	kept := datesToKeep(r.Now, days, r.Config.DateFormat, dateformat.Default, dateformat.Gitness)
	r.log("clean_backups", "Deleting data older than %s", dateformat.Format(r.Now.AddDate(0, 0, -days), dateformat.Default))
	r.log("clean_backups", "region=%s, bucket_name=%s, endpoint=%s", t.Region, t.Bucket, t.Endpoint)

	folders := []string{t.Path(r.Config.Folder)}
	if t.Bucket != "" {
		// the first versions wrote the name of the bucket twice
		folders = append(folders, t.Path(t.Bucket, r.Config.Folder))
	}
	var failures []error
	for _, folder := range folders {
		failures = append(failures, r.cleanFolder(ctx, client, folder, kept))
	}
	return errors.Join(failures...)
}

func (r Runner) cleanFolder(ctx context.Context, client *storage.Client, folder string, kept *regexp.Regexp) error {
	keys, err := client.List(ctx, folder)
	if err != nil {
		return fmt.Errorf("unable to list %s: %w", folder, err)
	}
	// a lonely backup is never removed, even expired
	if len(keys) < 2 {
		r.log("clean_folder", "Nothing to clean in %s", folder)
		return nil
	}
	var failures []error
	for _, key := range keys {
		switch {
		case kept.MatchString(key), key == "", strings.HasSuffix(key, "/"):
			continue
		case strings.ContainsAny(key, " \t\r\n"):
			r.log("clean_folder", "Ignoring %s/%s: there is a space in its name", folder, key)
			continue
		}
		r.log("clean_folder", "Removing %s/%s", folder, key)
		if err := client.Remove(ctx, folder+"/"+key); err != nil {
			failures = append(failures, fmt.Errorf("unable to remove %s/%s: %w", folder, key, err))
		}
	}
	return errors.Join(failures...)
}

// datesToKeep matches the keys which have a kept date as a whole word, today
// included, in one of the formats. A dot of the format matches any character,
// like the grep of 2.x.
func datesToKeep(now time.Time, days int, formats ...string) *regexp.Regexp {
	dates := make([]string, 0, (days+1)*len(formats))
	for i := 0; i <= days; i++ {
		for _, format := range formats {
			date := dateformat.DayPattern(now.AddDate(0, 0, -i), format)
			dates = append(dates, strings.ReplaceAll(date, `\.`, `.`))
		}
	}
	return regexp.MustCompile(`(^|\W)(` + strings.Join(dates, "|") + `)(\W|$)`)
}

func (r Runner) log(step, format string, args ...any) {
	_, _ = fmt.Fprintf(r.Out, "["+step+"] "+format+"\n", args...)
}

func notice(t target.Target, path string) notify.Backup {
	bucket, file, _ := strings.Cut(path, "/")
	return notify.Backup{Bucket: t.Endpoint + "/" + bucket, File: file}
}

func (r Runner) notified(err error) {
	if err != nil {
		_ = r.fail("notify", err)
	}
}

func (r Runner) fail(step string, err error) error {
	_, _ = fmt.Fprintf(r.Err, "[%s] ERROR %v\n", step, err)
	return err
}
