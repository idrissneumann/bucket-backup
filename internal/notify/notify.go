// Package notify sends the notices of the backups to Discord and Slack webhooks.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	discordWebhooks = "https://discord.com/api/webhooks/"
	slackWebhooks   = "https://hooks.slack.com/services/"
	// maxText is the limit of Discord, the lowest one
	maxText = 2000

	blue  = "#95C8F3"
	green = "#5CB85C"
	red   = "#D9534F"
)

// Webhook posts to Discord or Slack: both take the messages of Slack.
type Webhook struct {
	name     string
	address  string
	username string
	escape   *strings.Replacer
	client   *http.Client
}

// Webhooks are all told about a backup: the failure of one doesn't stop the
// others.
type Webhooks []*Webhook

// Backup is what the notices are about.
type Backup struct {
	// Bucket is its address: https://s3.fr-par.scw.cloud/my-bucket
	Bucket string
	File   string
}

func (b Backup) String() string { return b.File + "\nBucket: " + b.Bucket }

// New takes the tokens of the webhooks, or their whole addresses: <id>/<token>
// for Discord, T.../B.../... for Slack. One is off when its token is empty or
// changeit.
func New(discordToken, discordUsername, slackToken string) Webhooks {
	var all Webhooks
	if token := clean(discordToken, discordWebhooks); token != "" {
		all = append(all, newWebhook("discord", discordWebhooks+token+"/slack", discordUsername, strings.NewReplacer()))
	}
	if token := clean(slackToken, slackWebhooks); token != "" {
		all = append(all, newWebhook("slack", slackWebhooks+token, "bucket-backup", strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")))
	}
	return all
}

func newWebhook(name, address, username string, escape *strings.Replacer) *Webhook {
	return &Webhook{name: name, address: address, username: username, escape: escape, client: &http.Client{Timeout: 15 * time.Second}}
}

func clean(token, webhooks string) string {
	token = strings.Trim(strings.TrimPrefix(strings.TrimSpace(token), webhooks), "/")
	if strings.Contains(token, "changeit") {
		return ""
	}
	return token
}

// Started tells that the backup begins.
func (w Webhooks) Started(ctx context.Context, b Backup) error {
	return w.post(ctx, blue, "INFO :hourglass_flowing_sand:", "Backup started: "+b.String())
}

// Done tells that the backup is in the bucket.
func (w Webhooks) Done(ctx context.Context, b Backup, size int64, took time.Duration) error {
	return w.post(ctx, green, "INFO :white_check_mark:", fmt.Sprintf("Backup done: %s\nSize: %s\nDuration: %s", b, Size(size), took.Round(time.Second)))
}

// Failed tells that the backup isn't in the bucket.
func (w Webhooks) Failed(ctx context.Context, b Backup, reason error) error {
	return w.post(ctx, red, "ERROR :x:", fmt.Sprintf("Backup failed: %s\nReason: %v", b, reason))
}

func (w Webhooks) post(ctx context.Context, color, title, text string) error {
	var failures []error
	for _, webhook := range w {
		if err := webhook.post(ctx, color, title, text); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", webhook.name, err))
		}
	}
	return errors.Join(failures...)
}

func (w *Webhook) post(ctx context.Context, color, title, text string) error {
	if len(text) > maxText {
		text = strings.ToValidUTF8(text[:maxText], "")
	}
	body, err := json.Marshal(map[string]any{
		"username":    w.username,
		"attachments": []map[string]string{{"color": color, "title": title, "text": w.escape.Replace(text)}},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.address, bytes.NewReader(body))
	if err != nil {
		return errors.New("the token of the webhook is invalid")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		// the message of an url.Error has the address, so the token
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the webhook answered %d", resp.StatusCode)
	}
	return nil
}

// Size is a number of bytes for humans: 1.5 GiB.
func Size(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	value, unit := float64(bytes)/1024, 0
	for value >= 1024 && unit < 4 {
		value /= 1024
		unit++
	}
	return fmt.Sprintf("%.1f %ciB", value, "KMGTP"[unit])
}
