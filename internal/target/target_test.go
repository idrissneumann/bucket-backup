package target

import "testing"

func TestResolve(t *testing.T) {
	for _, c := range []struct {
		endpoint, bucket string
		want             Target
	}{
		{"https://my.bucket.s3.fr-par.scw.cloud", "", Target{"fr-par", "my.bucket", "https://s3.fr-par.scw.cloud"}},
		{"https://b.s3.fr-par.scw.cloud/", "ignored", Target{"fr-par", "b", "https://s3.fr-par.scw.cloud"}},
		{"https://b.s3.gra.perf.cloud.ovh.net", "", Target{"gra", "b", "https://s3.gra.perf.cloud.ovh.net"}},
		{"https://b.s3.gra.perf.cloud.ovh.net/", "", Target{"gra", "b", "https://s3.gra.perf.cloud.ovh.net"}},
		{"https://s3.fr-par.scw.cloud", "b", Target{"", "b", "https://s3.fr-par.scw.cloud"}},
		{"https://s3.gra.perf.cloud.ovh.net", "b", Target{"", "b", "https://s3.gra.perf.cloud.ovh.net"}},
		{"https://oss-ap-southeast-3.aliyuncs.com", "b", Target{"", "b", "https://oss-ap-southeast-3.aliyuncs.com"}},
		{"http://minio:9000/", "b/prefix/", Target{"", "b/prefix", "http://minio:9000"}},
	} {
		if got := Resolve(c.endpoint, c.bucket); got != c.want {
			t.Errorf("Resolve(%q, %q) = %+v, want %+v", c.endpoint, c.bucket, got, c.want)
		}
	}
}
