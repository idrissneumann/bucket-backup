// Package notify sends the notices of the backups to a Discord webhook.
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
	webhooks = "https://discord.com/api/webhooks/"
	// maxText is the limit of Discord
	maxText = 2000

	blue  = "#95C8F3"
	green = "#5CB85C"
	red   = "#D9534F"
)

// Discord posts to a webhook. It does nothing without any token.
type Discord struct {
	token    string
	username string
	client   *http.Client
}

// Backup is what the notices are about.
type Backup struct {
	// Bucket is its address: https://s3.fr-par.scw.cloud/my-bucket
	Bucket string
	File   string
}

func (b Backup) String() string { return b.File + "\nBucket: " + b.Bucket }

// New takes the token of the webhook, <id>/<token>, or its whole address. It's
// off when the token is empty or changeit.
func New(token, username string) *Discord {
	token = strings.Trim(strings.TrimPrefix(strings.TrimSpace(token), webhooks), "/")
	if strings.Contains(token, "changeit") {
		token = ""
	}
	return &Discord{token: token, username: username, client: &http.Client{Timeout: 15 * time.Second}}
}

// Started tells that the backup begins.
func (d *Discord) Started(ctx context.Context, b Backup) error {
	return d.post(ctx, blue, "INFO :hourglass_flowing_sand:", "Backup started: "+b.String())
}

// Done tells that the backup is in the bucket.
func (d *Discord) Done(ctx context.Context, b Backup, size int64, took time.Duration) error {
	return d.post(ctx, green, "INFO :white_check_mark:", fmt.Sprintf("Backup done: %s\nSize: %s\nDuration: %s", b, Size(size), took.Round(time.Second)))
}

// Failed tells that the backup isn't in the bucket.
func (d *Discord) Failed(ctx context.Context, b Backup, reason error) error {
	return d.post(ctx, red, "ERROR :x:", fmt.Sprintf("Backup failed: %s\nReason: %v", b, reason))
}

func (d *Discord) post(ctx context.Context, color, title, text string) error {
	if d == nil || d.token == "" {
		return nil
	}
	if len(text) > maxText {
		text = strings.ToValidUTF8(text[:maxText], "")
	}
	body, err := json.Marshal(map[string]any{
		"username":    d.username,
		"attachments": []map[string]string{{"color": color, "title": title, "text": text}},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhooks+d.token+"/slack", bytes.NewReader(body))
	if err != nil {
		return errors.New("the token of the webhook is invalid")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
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
