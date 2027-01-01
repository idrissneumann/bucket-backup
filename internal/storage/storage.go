// Package storage is the S3-compatible client (minio-go).
package storage

import (
	"context"
	"fmt"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// contentTypes completes the types which Go knows without any mime.types.
var contentTypes = map[string]string{
	".7z":  "application/x-7z-compressed",
	".bz2": "application/x-bzip2",
	".gz":  "application/gzip",
	".sql": "application/x-sql",
	".tar": "application/x-tar",
	".tgz": "application/x-compressed",
	".xz":  "application/x-xz",
	".zip": "application/zip",
}

// maxParts is how many parts an upload can have on Scaleway: AWS and the
// library go up to 10000. The parts grow with the file instead.
const maxParts = 1000

// Client reads and writes objects, whose paths are <bucket>/<key>.
type Client struct {
	s3 *minio.Client
}

// New connects to an endpoint: scheme://host[:port].
func New(endpoint, accessKey, secretKey string) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.Trim(u.Path, "/") != "" {
		return nil, fmt.Errorf("invalid endpoint %q: it should be scheme://host[:port]", endpoint)
	}
	s3, err := minio.New(u.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: u.Scheme == "https",

		UploadLimits: &minio.UploadLimits{MaxPartsCount: maxParts},
	})
	if err != nil {
		return nil, err
	}
	return &Client{s3: s3}, nil
}

// Upload sends a file. The MD5 replaces the checksums that some providers
// refuse, and the buckets with an object lock require it.
func (c *Client) Upload(ctx context.Context, file, path string) (int64, error) {
	info, err := os.Stat(file)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%s isn't a file: compress it before", file)
	}
	bucket, key := split(path)
	done, err := c.s3.FPutObject(ctx, bucket, key, file, minio.PutObjectOptions{ContentType: contentType(file), SendContentMd5: true})
	return done.Size, err
}

// List returns the keys under a folder, relative to it.
func (c *Client) List(ctx context.Context, folder string) ([]string, error) {
	bucket, prefix := split(folder + "/")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var keys []string
	for o := range c.s3.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if o.Err != nil {
			return nil, o.Err
		}
		keys = append(keys, strings.TrimPrefix(o.Key, prefix))
	}
	return keys, nil
}

// Remove deletes an object.
func (c *Client) Remove(ctx context.Context, path string) error {
	bucket, key := split(path)
	return c.s3.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{})
}

func split(path string) (bucket, key string) {
	bucket, key, _ = strings.Cut(path, "/")
	return bucket, key
}

func contentType(file string) string {
	ext := strings.ToLower(filepath.Ext(file))
	if t, ok := contentTypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}
