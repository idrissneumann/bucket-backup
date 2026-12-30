// Package config reads the environment variables of the batch.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"bucket-backup/internal/dateformat"
)

const (
	defaultFolder    = "backup-data"
	defaultRetention = 5
)

// Config is what to back up, and how long to keep it.
type Config struct {
	Location     string
	FileName     string
	Folder       string
	DateFormat   string
	MaxRetention string

	DisableBackup bool
	DisableClean  bool
	FailOnError   bool

	DiscordToken    string
	DiscordUsername string
	SlackToken      string
}

// Bucket is one destination: the variables BUCKET_*, or BUCKET_*_<n>.
type Bucket struct {
	Suffix    string
	Endpoint  string
	Name      string
	AccessKey string
	SecretKey string
}

// FromEnv reads the configuration. An empty variable is like a missing one,
// but BACKUP_FOLDER: it's then the root of the bucket. A flag is on with any
// value, "false" included.
func FromEnv() Config {
	folder, set := os.LookupEnv("BACKUP_FOLDER")
	if !set {
		folder = defaultFolder
	}
	return Config{
		Location:      os.Getenv("BACKUP_LOCATION"),
		FileName:      os.Getenv("FILE_NAME"),
		Folder:        strings.Trim(folder, "/"),
		DateFormat:    env("DATE_FORMAT", dateformat.Default),
		MaxRetention:  env("MAX_RETENTION", strconv.Itoa(defaultRetention)),
		DisableBackup: os.Getenv("DISABLE_BACKUP") != "",
		DisableClean:  os.Getenv("DISABLE_CLEAN") != "",
		FailOnError:   os.Getenv("FAIL_ON_ERROR") != "",

		DiscordToken:    os.Getenv("DISCORD_TOKEN"),
		DiscordUsername: env("DISCORD_USERNAME", "bucket-backup"),
		SlackToken:      os.Getenv("SLACK_TOKEN"),
	}
}

// Retention is the number of days to keep, today excluded.
func (c Config) Retention() (int, error) {
	days, err := strconv.Atoi(strings.TrimSpace(c.MaxRetention))
	if err != nil || days < 0 {
		return 0, fmt.Errorf("MAX_RETENTION must be a number of days: %q", c.MaxRetention)
	}
	return days, nil
}

// Extension is what follows the last dot of FILE_NAME, or the whole name.
func (c Config) Extension() string {
	return c.FileName[strings.LastIndexByte(c.FileName, '.')+1:]
}

// BucketFromEnv reads the bucket of a suffix: "", "_1", "_2"...
func BucketFromEnv(suffix string) Bucket {
	return Bucket{
		Suffix:    suffix,
		Endpoint:  os.Getenv("BUCKET_ENDPOINT" + suffix),
		Name:      os.Getenv("BUCKET_NAME" + suffix),
		AccessKey: os.Getenv("BUCKET_ACCESS_KEY" + suffix),
		SecretKey: os.Getenv("BUCKET_SECRET_KEY" + suffix),
	}
}

// Complete tells whether the bucket can be used.
func (b Bucket) Complete() bool {
	return b.Endpoint != "" && b.AccessKey != "" && b.SecretKey != ""
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
