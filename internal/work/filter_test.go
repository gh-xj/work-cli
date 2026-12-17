package work

import "testing"

func TestCompareValues(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"9", "10", -1}, {"10", "9", 1}, {"2.5", "2.50", 0},
		{"2026-12-20", "2026-12-23", -1}, {"2027-01-01", "2026-12-31", 1},
		{"2026-12-20", "2026-12-20T00:00:00Z", 0},
		{"abc", "abd", -1},
	}
	for _, c := range cases {
		if got := CompareValues(c.a, c.b); got != c.want {
			t.Errorf("CompareValues(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestParseFilterOrdering(t *testing.T) {
	for _, s := range []string{"deadline<2026-12-23", "n>=3", "n<=3", "n>3", "n<3"} {
		f, err := ParseFilter(s)
		if err != nil || len(f.Values) != 1 {
			t.Errorf("%s: %v %v", s, f, err)
		}
		if f.String() != s {
			t.Errorf("String() = %q want %q", f.String(), s)
		}
	}
	if _, err := ParseFilter("n>"); err == nil {
		t.Error("n> accepted")
	}
	// a pipe is part of the value for ordering ops, not an alternation
	if f, _ := ParseFilter("n<a|b"); len(f.Values) != 1 {
		t.Errorf("values %v", f.Values)
	}
}
