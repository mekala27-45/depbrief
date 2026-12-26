package semver

import "testing"

func mustParse(t *testing.T, s string) Version {
	t.Helper()
	v, err := Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return v
}

func TestParseAndCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "2.0.0", -1},
		{"1.2.0", "1.10.0", -1},
		{"v1.2.3", "1.2.3", 0},
		{"1.2", "1.2.0", 0},
		{"1.0.0-rc.1", "1.0.0", -1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0-alpha.1", "1.0.0-alpha.beta", -1},
		{"1.0.0+build.5", "1.0.0", 0},
	}
	for _, c := range cases {
		if got := Compare(mustParse(t, c.a), mustParse(t, c.b)); got != c.want {
			t.Errorf("Compare(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for _, s := range []string{"", "x.y.z", "1..2", "1.2.3.4", "1.2.3-"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) should fail", s)
		}
	}
}

func TestBumpAndBaseVersion(t *testing.T) {
	if Bump(mustParse(t, "0.4.0"), mustParse(t, "0.5.0")) != "minor" {
		t.Error("0.x step should read as minor")
	}
	for spec, want := range map[string]string{
		"^1.4.0": "1.4.0", "~1.4": "1.4.0", ">=2.31,<3": "2.31.0",
		"==3.0.0": "3.0.0", "1.4.x": "1.4.0", "v0.9.1": "0.9.1",
	} {
		got, ok := BaseVersion(spec)
		if !ok || got.String() != want {
			t.Errorf("BaseVersion(%q) = %v, %v; want %s", spec, got, ok, want)
		}
	}
	for _, spec := range []string{"*", "latest", "path:../x", "git:https://example.com/x"} {
		if _, ok := BaseVersion(spec); ok {
			t.Errorf("BaseVersion(%q) should report no version", spec)
		}
	}
	if !IsPinned("1.2.3") || IsPinned("^1.2.3") || IsPinned(">=1.2.3") {
		t.Error("pin detection wrong")
	}
}
