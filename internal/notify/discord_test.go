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

func TestNotices(t *testing.T) {
	b := Backup{Bucket: "https://s3.example.com/b", File: "x.zip"}
	var got []string
	d := New("https://discord.com/api/webhooks/123/secret", "db-backup")
	d.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		var p struct {
			Username    string
			Attachments []struct{ Title, Text string }
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		got = append(got, r.URL.String()+" "+p.Username+" "+p.Attachments[0].Title+" "+p.Attachments[0].Text)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
	})
	err := errors.Join(d.Started(t.Context(), b), d.Done(t.Context(), b, 1610612736, 65*time.Second), d.Failed(t.Context(), b, errors.New("no space")))
	if err != nil {
		t.Fatal(err)
	}
	prefix := "https://discord.com/api/webhooks/123/secret/slack db-backup "
	for i, want := range []string{
		"INFO :hourglass_flowing_sand: Backup started: x.zip\nBucket: https://s3.example.com/b",
		"INFO :white_check_mark: Backup done: x.zip\nBucket: https://s3.example.com/b\nSize: 1.5 GiB\nDuration: 1m5s",
		"ERROR :x: Backup failed: x.zip\nBucket: https://s3.example.com/b\nReason: no space",
	} {
		if got[i] != prefix+want {
			t.Errorf("got %q, want %q", got[i], prefix+want)
		}
	}
}

func TestErrorsHideTheToken(t *testing.T) {
	d := New("123/secret", "")
	d.client.Transport = transport(func(*http.Request) (*http.Response, error) { return nil, errors.New("no route") })
	if err := d.Started(t.Context(), Backup{}); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error: %v", err)
	}
	if err := New("123/sec\nret", "").Started(t.Context(), Backup{}); err == nil || strings.Contains(err.Error(), "ret") {
		t.Errorf("error: %v", err)
	}
}

func TestOffWithoutToken(t *testing.T) {
	for _, token := range []string{"", " ", "changeit"} {
		d := New(token, "")
		d.client.Transport = transport(func(*http.Request) (*http.Response, error) {
			t.Errorf("a notice is sent with the token %q", token)
			return nil, errors.New("off")
		})
		if err := d.Started(t.Context(), Backup{}); err != nil {
			t.Error(err)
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
