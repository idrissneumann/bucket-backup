// Package cli has the commands of bucket-backup.
package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"bucket-backup/internal/backup"
	"bucket-backup/internal/config"
	"bucket-backup/internal/notify"
)

// New returns the root command. Without any subcommand, it's the batch of the
// docker image: the backup, then the cleaning, and 0 as exit code unless
// FAIL_ON_ERROR is set.
func New(version string) *cobra.Command {
	root := &cobra.Command{
		Use:           "bucket-backup",
		Short:         "Send a file to object storage buckets, and remove the expired backups",
		Long:          "Send a file to object storage buckets, and remove the expired backups.\nEverything is configured with environment variables: see the README.",
		Version:       version,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := config.FromEnv()
			if err := run(cmd, cfg); err != nil && cfg.FailOnError {
				return err
			}
			return nil
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(
		&cobra.Command{
			Use:   "backup",
			Short: "Only send the file of the day; exit with 1 when it fails",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				cfg := config.FromEnv()
				cfg.DisableBackup, cfg.DisableClean = false, true
				return run(cmd, cfg)
			},
		},
		&cobra.Command{
			Use:   "clean",
			Short: "Only remove the expired backups; exit with 1 when it fails",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				cfg := config.FromEnv()
				cfg.DisableBackup, cfg.DisableClean = true, false
				return run(cmd, cfg)
			},
		},
		&cobra.Command{
			Use:   "version",
			Short: "Show the version",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), version)
				return err
			},
		},
	)
	return root
}

// reported is an error which is already in the logs.
type reported struct{ error }

func run(cmd *cobra.Command, cfg config.Config) error {
	r := backup.Runner{Config: cfg, Now: time.Now(), Out: cmd.OutOrStdout(), Err: cmd.ErrOrStderr(), Notifier: notify.New(cfg.DiscordToken, cfg.DiscordUsername, cfg.SlackToken)}
	if err := r.Run(cmd.Context()); err != nil {
		return reported{err}
	}
	return nil
}

// Execute runs the command and returns its exit code.
func Execute(ctx context.Context, version string, args []string) int {
	root := New(version)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	if _, ok := err.(reported); !ok {
		root.PrintErrln("Error:", err)
	}
	return 1
}
