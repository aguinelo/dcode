package version

import "testing"

func TestDescribe(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ version, commit, date, want string }{
		{"0.0.0-dev+abc1234", "", "", "0.0.0-dev+abc1234 (local build)"},
		{"1.2.3", "abc1234", "2026-12-22", "1.2.3 (abc1234, 2026-12-22)"},
	} {
		if got := describe(c.version, c.commit, c.date); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

// A build without the release script never passes for a release.
func TestFull(t *testing.T) {
	t.Parallel()
	if got := Full(); got != Version+" (local build)" {
		t.Errorf("got %q", got)
	}
}
