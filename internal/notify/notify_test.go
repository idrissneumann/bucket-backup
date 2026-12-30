package notify

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func through(w Webhooks, t transport) {
	for _, webhook := range w {
		webhook.client.Transport = t
	}
}

func TestNotices(t *testing.T) {
	b := Backup{Bucket: "https://s3.example.com/b", File: "x.zip"}
	got := map[string][]string{}
	d := New("https://discord.com/api/webhooks/123/secret", "db-backup", "T1/B2/secret")
	through(d, func(r *http.Request) (*http.Response, error) {
		var p struct {
			Username    string
			Attachments []struct{ Title, Text string }
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		to := r.URL.String() + " " + p.Username
		got[to] = append(got[to], p.Attachments[0].Title+" "+p.Attachments[0].Text)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
	})
	err := errors.Join(d.Started(t.Context(), b), d.Done(t.Context(), b, 1610612736, 65*time.Second), d.Failed(t.Context(), b, errors.New("<no> & space")))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("messages: %q", got)
	}
	for i, want := range []string{
		"INFO :hourglass_flowing_sand: Backup started: x.zip\nBucket: https://s3.example.com/b",
		"INFO :white_check_mark: Backup done: x.zip\nBucket: https://s3.example.com/b\nSize: 1.5 GiB\nDuration: 1m5s",
		"ERROR :x: Backup failed: x.zip\nBucket: https://s3.example.com/b\nReason: <no> & space",
	} {
		if got := got["https://discord.com/api/webhooks/123/secret/slack db-backup"][i]; got != want {
			t.Errorf("Discord: got %q, want %q", got, want)
		}
		want = strings.ReplaceAll(want, "<no> & space", "&lt;no&gt; &amp; space")
		if got := got["https://hooks.slack.com/services/T1/B2/secret bucket-backup"][i]; got != want {
			t.Errorf("Slack: got %q, want %q", got, want)
		}
	}
}

func TestErrorsHideTheToken(t *testing.T) {
	d := New("123/secret", "", "https://hooks.slack.com/services/T1/B2/secret/")
	through(d, func(*http.Request) (*http.Response, error) { return nil, errors.New("no route") })
	if err := d.Started(t.Context(), Backup{}); err == nil || err.Error() != "discord: no route\nslack: no route" {
		t.Errorf("error: %v", err)
	}
	if err := New("123/sec\nret", "", "T1/B2/sec\nret").Started(t.Context(), Backup{}); err == nil || strings.Contains(err.Error(), "ret") {
		t.Errorf("error: %v", err)
	}
}

func TestOneFailureDoesNotStopTheOther(t *testing.T) {
	d, sent := New("123/secret", "", "T1/B2/secret"), 0
	through(d, func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "discord.com" {
			return nil, errors.New("no route")
		}
		sent++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
	})
	if err := d.Started(t.Context(), Backup{}); err == nil || err.Error() != "discord: no route" || sent != 1 {
		t.Errorf("error: %v, sent to Slack: %d", err, sent)
	}
}

func TestOffWithoutToken(t *testing.T) {
	for _, token := range []string{"", " ", "changeit"} {
		if d := New(token, "", token); len(d) != 0 {
			t.Errorf("%d webhooks with the token %q", len(d), token)
		}
		if d := New(token, "", "T1/B2/secret"); len(d) != 1 || d[0].name != "slack" {
			t.Errorf("Slack alone isn't on with the Discord token %q", token)
		}
		if d := New("123/secret", "", token); len(d) != 1 || d[0].name != "discord" {
			t.Errorf("Discord alone isn't on with the Slack token %q", token)
		}
	}
}

func TestSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 73400320: "70.0 MiB", 5 << 40: "5.0 TiB"} {
		if got := Size(n); got != want {
			t.Errorf("Size(%d) = %q, want %q", n, got, want)
		}
	}
}
