package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
)

// The first part tells the size of all of them: the upload stops there.
func TestLargeFileFitsIn1000Parts(t *testing.T) {
	const size = 40 << 30
	var partSize atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Has("location"):
			_, _ = io.WriteString(w, `<LocationConstraint/>`)
		case q.Has("uploads"):
			_, _ = io.WriteString(w, `<InitiateMultipartUploadResult><UploadId>1</UploadId></InitiateMultipartUploadResult>`)
		case q.Get("partNumber") != "":
			n, err := strconv.ParseInt(r.Header.Get("X-Amz-Decoded-Content-Length"), 10, 64)
			if err != nil {
				n = r.ContentLength
			}
			partSize.Store(n)
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer srv.Close()
	// a sparse file: it takes no space
	file := filepath.Join(t.TempDir(), "large.tar.gz")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(file, size); err != nil {
		t.Fatal(err)
	}
	c, err := New(srv.URL, "access", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Upload(context.Background(), file, "bucket/large.gz"); err == nil {
		t.Error("no error while the part is refused")
	}
	if got := partSize.Load(); got == 0 || (size+got-1)/got > 1000 {
		t.Errorf("parts of %d bytes: too many of them", got)
	}
}
