package gotreeskip

import "testing"

func TestSkipDir_TableOfNames(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		dir  string
		want bool
	}{
		{"testdata", "testdata", true},
		{"vendor", "vendor", true},
		{"dot name", ".git", true},
		{"underscore name", "_scratch", true},
		{"normal name", "internal", false},
		{"walk root dot", ".", false},
		{"name containing testdata", "mytestdata", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := SkipDir(tc.dir); got != tc.want {
				t.Errorf("SkipDir(%q) = %v, want %v", tc.dir, got, tc.want)
			}
		})
	}
}
