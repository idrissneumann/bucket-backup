package cli

import "testing"

func TestExitCodes(t *testing.T) {
	t.Setenv("BUCKET_ENDPOINT", "not-an-url")
	t.Setenv("BUCKET_ACCESS_KEY", "a")
	t.Setenv("BUCKET_SECRET_KEY", "b")
	for _, c := range []struct {
		failOnError string
		args        []string
		want        int
	}{
		{"", nil, 0},
		{"1", nil, 1},
		{"", []string{"backup"}, 1},
		{"", []string{"clean"}, 1},
		{"", []string{"unknown"}, 1},
	} {
		t.Setenv("FAIL_ON_ERROR", c.failOnError)
		if got := Execute(t.Context(), "test", c.args); got != c.want {
			t.Errorf("%q with FAIL_ON_ERROR=%q: exit code %d, want %d", c.args, c.failOnError, got, c.want)
		}
	}
}
