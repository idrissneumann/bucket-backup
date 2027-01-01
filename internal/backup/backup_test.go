package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"bucket-backup/internal/config"
	"bucket-backup/internal/notify"
)

var now = time.Date(2026, 3, 2, 3, 0, 0, 0, time.UTC)

// bench is a bucket, emptied for each test, on the object storage of docker-compose-local.yml.
type bench struct {
	*testing.T
	s3     *minio.Client
	bucket string
	stderr bytes.Buffer
	notices
}

// notices records what the notifier is told. It always fails: it must not
// change anything to the backup.
type notices []string

var errNotifier = errors.New("notifier down")

func (n *notices) Started(_ context.Context, b notify.Backup) error {
	*n = append(*n, "started "+b.Bucket+"/"+b.File)
	return errNotifier
}

func (n *notices) Done(_ context.Context, b notify.Backup, size int64, _ time.Duration) error {
	*n = append(*n, fmt.Sprintf("done %s/%s %d", b.Bucket, b.File, size))
	return errNotifier
}

func (n *notices) Failed(_ context.Context, b notify.Backup, _ error) error {
	*n = append(*n, "failed "+b.Bucket+"/"+b.File)
	return errNotifier
}

func (b *bench) expectNotices(want ...string) {
	b.Helper()
	if !slices.Equal(b.notices, want) {
		b.Errorf("notices: %q, want %q", b.notices, want)
	}
}

func newBench(t *testing.T) *bench {
	endpoint := os.Getenv("S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("S3_TEST_ENDPOINT isn't set: run ./ci/test.sh")
	}
	access, secret := os.Getenv("S3_TEST_ACCESS_KEY"), os.Getenv("S3_TEST_SECRET_KEY")
	s3, err := minio.New(strings.TrimPrefix(endpoint, "http://"), &minio.Options{Creds: credentials.NewStaticV4(access, secret, "")})
	if err != nil {
		t.Fatal(err)
	}
	b := &bench{T: t, s3: s3, bucket: "bucket-backup-test"}
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(time.Second) {
		if err = s3.MakeBucket(t.Context(), b.bucket, minio.MakeBucketOptions{}); err == nil || minio.ToErrorResponse(err).Code == "BucketAlreadyOwnedByYou" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
	}
	for o := range s3.ListObjects(t.Context(), b.bucket, minio.ListObjectsOptions{Recursive: true}) {
		if err := s3.RemoveObject(t.Context(), b.bucket, o.Key, minio.RemoveObjectOptions{}); o.Err != nil || err != nil {
			t.Fatal(o.Err, err)
		}
	}
	t.Setenv("BUCKET_ENDPOINT", endpoint)
	t.Setenv("BUCKET_NAME", b.bucket)
	t.Setenv("BUCKET_ACCESS_KEY", access)
	t.Setenv("BUCKET_SECRET_KEY", secret)
	t.Setenv("BACKUP_LOCATION", b.file("dump.zip", []byte("the backup")))
	t.Setenv("FILE_NAME", "dump.zip")
	t.Setenv("MAX_RETENTION", "2")
	return b
}

func (b *bench) file(name string, content []byte) string {
	path := filepath.Join(b.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		b.Fatal(err)
	}
	return path
}

func (b *bench) put(keys ...string) {
	for _, key := range keys {
		if _, err := b.s3.PutObject(b.Context(), b.bucket, key, strings.NewReader("old"), 3, minio.PutObjectOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

func (b *bench) run() error {
	return Runner{Config: config.FromEnv(), Now: now, Out: b.Output(), Err: io.MultiWriter(b.Output(), &b.stderr), Notifier: &b.notices}.Run(context.Background())
}

func (b *bench) expect(want ...string) {
	b.Helper()
	var got []string
	for o := range b.s3.ListObjects(b.Context(), b.bucket, minio.ListObjectsOptions{Recursive: true}) {
		if o.Err != nil {
			b.Fatal(o.Err)
		}
		got = append(got, o.Key)
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		b.Errorf("objects: %q, want %q", got, want)
	}
}

func TestBackupCanBeRestored(t *testing.T) {
	b := newBench(t)
	// over 16 MiB: several parts
	content := make([]byte, 40<<20)
	_, _ = rand.Read(content)
	t.Setenv("BACKUP_LOCATION", b.file("dump.tar.gz", content))
	t.Setenv("FILE_NAME", "dump.tar.gz")
	b.put("backup-data/2026-03-02.gz")
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	b.expect("backup-data/2026-03-02.gz")
	path := os.Getenv("BUCKET_ENDPOINT") + "/" + b.bucket + "/backup-data/2026-03-02.gz"
	b.expectNotices("started "+path, fmt.Sprintf("done %s %d", path, len(content)))
	o, err := b.s3.GetObject(t.Context(), b.bucket, "backup-data/2026-03-02.gz", minio.GetObjectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	restored, err := io.ReadAll(o)
	if err != nil || !bytes.Equal(restored, content) {
		t.Errorf("restored %d bytes, want the %d of the file (%v)", len(restored), len(content), err)
	}
	if info, _ := o.Stat(); info.ContentType != "application/gzip" {
		t.Errorf("content type %q", info.ContentType)
	}
}

func TestCleanKeepsTheRetention(t *testing.T) {
	b := newBench(t)
	kept := []string{
		"backup-data/2026-03-01.zip", "backup-data/2026-02-28.zip", "backup-data/db-2026-03-01.zip", "backup-data/sub/2026-03-01.zip",
		"backup-data/an old one.zip", "other/2020-01-01.zip", b.bucket + "/backup-data/2026-03-01.zip",
	}
	b.put(kept...)
	b.put("backup-data/2026-02-27.zip", "backup-data/2026-03-01_x.zip", "backup-data/notes.txt", "backup-data/sub/2026-02-01.zip",
		b.bucket+"/backup-data/2026-02-01.zip")
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	b.expect(append(kept, "backup-data/2026-03-02.zip")...)
}

func TestDateFormatOfGitness(t *testing.T) {
	for name, want := range map[string]string{
		"gitness-zrapbe7v-20260302T011525Z.tar.gz": "20260302T011525Z.gz",
		"gitness-zrapbe7v-20260301T235959Z.tar.gz": "20260301T235959Z.gz",
		"dump.zip": "20260302T030000Z.zip",
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			t.Setenv("DATE_FORMAT", "+%Y%m%dT%H%M%SZ")
			t.Setenv("FILE_NAME", name)
			kept := []string{
				"backup-data/20260228T000000Z.gz", "backup-data/gitness-abcdefgh-20260301T101112Z.tar.gz",
				"backup-data/2026-03-01.gz", // from before DATE_FORMAT
			}
			b.put(kept...)
			b.put("backup-data/20260227T235959Z.gz", "backup-data/gitness-abcdefgh-20260227T101112Z.tar.gz", "backup-data/2026-02-27.gz")
			if err := b.run(); err != nil {
				t.Fatal(err)
			}
			b.expect(append(kept, "backup-data/"+want)...)
		})
	}
}

func TestCleanNeverRemovesALonelyBackup(t *testing.T) {
	b := newBench(t)
	t.Setenv("DISABLE_BACKUP", "1")
	b.put("backup-data/2020-01-01.zip")
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	b.expect("backup-data/2020-01-01.zip")
}

func TestCleanRefusesAWrongRetention(t *testing.T) {
	b := newBench(t)
	old := []string{"backup-data/2020-01-01.zip", "backup-data/2020-01-02.zip"}
	b.put(old...)
	for _, wrong := range []string{"abc", "-1"} {
		t.Setenv("MAX_RETENTION", wrong)
		if err := b.run(); err == nil {
			t.Errorf("no error with MAX_RETENTION=%s", wrong)
		}
	}
	b.expect(append(old, "backup-data/2026-03-02.zip")...)
}

func TestRootOfTheBucketIsNeverCleaned(t *testing.T) {
	b := newBench(t)
	t.Setenv("BACKUP_FOLDER", "")
	b.put("2020-01-01.zip", "app/data.bin")
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	b.expect("2020-01-01.zip", "app/data.bin", "2026-03-02.zip")
}

func TestFlagsAreOnWithAnyValue(t *testing.T) {
	b := newBench(t)
	old := []string{"backup-data/2020-01-01.zip", "backup-data/2020-01-02.zip"}
	b.put(old...)
	t.Setenv("DISABLE_BACKUP", "true")
	t.Setenv("DISABLE_CLEAN", "false")
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	b.expect(old...)
	b.expectNotices()
}

func TestSeveralBuckets(t *testing.T) {
	b := newBench(t)
	for _, v := range []string{"BUCKET_ENDPOINT", "BUCKET_ACCESS_KEY", "BUCKET_SECRET_KEY"} {
		for _, suffix := range []string{"_1", "_2", "_4"} {
			t.Setenv(v+suffix, os.Getenv(v))
		}
		t.Setenv(v, "")
	}
	t.Setenv("BUCKET_NAME_1", "missing-bucket")
	t.Setenv("BUCKET_NAME_2", b.bucket+"/second")
	t.Setenv("BUCKET_NAME_4", b.bucket+"/after-a-gap")
	if err := b.run(); err == nil || !strings.Contains(b.stderr.String(), "missing-bucket") {
		t.Errorf("the failure of the first bucket isn't reported: %v", err)
	}
	b.expect("second/backup-data/2026-03-02.zip")
	host := os.Getenv("BUCKET_ENDPOINT_1") + "/"
	first, second := host+"missing-bucket/backup-data/2026-03-02.zip", host+b.bucket+"/second/backup-data/2026-03-02.zip"
	b.expectNotices("started "+first, "failed "+first, "started "+second, "done "+second+" 10")
}

func TestFailedBackup(t *testing.T) {
	for flag, want := range map[string][]string{
		"":  nil,
		"1": {"backup-data/2020-01-01.zip", "backup-data/2020-01-02.zip"},
	} {
		t.Run("FAIL_ON_ERROR="+flag, func(t *testing.T) {
			b := newBench(t)
			t.Setenv("FAIL_ON_ERROR", flag)
			t.Setenv("BACKUP_LOCATION", "/missing.zip")
			b.put("backup-data/2020-01-01.zip", "backup-data/2020-01-02.zip")
			if err := b.run(); err == nil {
				t.Error("no error without the file")
			}
			b.expect(want...)
		})
	}
}
