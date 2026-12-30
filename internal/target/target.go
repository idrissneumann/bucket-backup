// Package target rewrites the endpoints which have the name of the bucket in
// their host, for the providers which only answer on their global endpoint.
package target

import (
	"regexp"
	"strings"
)

// Target is where the backups go.
type Target struct {
	Region   string
	Bucket   string
	Endpoint string
}

// https://<bucket>.s3.<region>.scw.cloud becomes https://s3.<region>.scw.cloud
var providers = []struct {
	virtualHost *regexp.Regexp
	domain      string
}{
	{regexp.MustCompile(`^https://(.+)\.s3\.(.+)\.scw\.cloud$`), "scw.cloud"},
	{regexp.MustCompile(`^https://(.+)\.s3\.(.+)\.perf\.cloud\.ovh\.net$`), "perf.cloud.ovh.net"},
}

// Resolve returns the endpoint to call. The bucket of the host wins over
// bucket (BUCKET_NAME). The region is only known, and only logged, for the
// rewritten endpoints.
func Resolve(endpoint, bucket string) Target {
	trimmed := strings.TrimRight(endpoint, "/")
	for _, p := range providers {
		if m := p.virtualHost.FindStringSubmatch(trimmed); m != nil {
			return Target{Region: m[2], Bucket: m[1], Endpoint: "https://s3." + m[2] + "." + p.domain}
		}
	}
	return Target{Bucket: strings.Trim(bucket, "/"), Endpoint: trimmed}
}

// Path is the folder of the backups: the bucket, then the prefix if any.
func (t Target) Path(folders ...string) string {
	var parts []string
	for _, f := range append([]string{t.Bucket}, folders...) {
		if f = strings.Trim(f, "/"); f != "" {
			parts = append(parts, f)
		}
	}
	return strings.Join(parts, "/")
}
