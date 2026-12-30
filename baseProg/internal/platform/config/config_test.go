package config

import "testing"

func TestParseRole(t *testing.T) {
	cases := map[string]Role{
		"all":    RoleAll,
		"worker": RoleWorker,
		"api":    RoleAPI,
	}
	for in, want := range cases {
		if got := parseRole(in); got != want {
			t.Errorf("parseRole(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEnvNonNegInt(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{{"", 30}, {"0", 0}, {"7", 7}, {"-1", 30}, {"x", 30}}
	for _, c := range cases {
		t.Setenv("NEWS_TEST_NONNEG", c.raw)
		if got := envNonNegInt("NEWS_TEST_NONNEG", 30); got != c.want {
			t.Errorf("envNonNegInt(%q) = %d, want %d", c.raw, got, c.want)
		}
	}
}
