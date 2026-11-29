package docmd

import "testing"

func TestFenceOpen_ReadsTheCommonMarkOpeners(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"```":         "```",
		"```go":       "```",
		"````md":      "````",
		"~~~":         "~~~",
		"~~~~go":      "~~~~",
		"``":          "",
		"~~":          "",
		"```x```":     "",
		"``` a`b":     "",
		"~~~ a`b":     "~~~",
		"text":        "",
		"":            "",
		"` ``":        "",
		"`~~~":        "",
		"~~~```x":     "~~~",
		"```~~~":      "```",
		"``` go lang": "```",
	}
	for line, want := range cases {
		if got := FenceOpen(line); got != want {
			t.Errorf("FenceOpen(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestFenceCloses_NeedsOnlyTheMarkerAtLeastAsLong(t *testing.T) {
	t.Parallel()
	cases := []struct {
		line, marker string
		want         bool
	}{
		{"```", "```", true},
		{"````", "```", true},
		{"``", "```", false},
		{"```go", "```", false},
		{"``` ", "```", false},
		{"~~~", "```", false},
		{"~~~", "~~~", true},
		{"~~~~", "~~~", true},
		{"~~~x", "~~~", false},
		{"", "```", false},
		{"```", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		if got := FenceCloses(c.line, c.marker); got != c.want {
			t.Errorf("FenceCloses(%q, %q) = %v, want %v", c.line, c.marker, got, c.want)
		}
	}
}

func TestRegionEdge_ReadsABeginAnEndAndNeitherOfAGeneratedRegion(t *testing.T) {
	t.Parallel()
	cases := map[string]int{
		"<!-- GENERATED:x BEGIN from y -->": 1,
		"<!-- GENERATED:APPEND BEGIN -->":   1,
		"  <!-- GENERATED:x END -->  ":      -1,
		"<!-- GENERATED:odd -->":            0,
		"<!-- plain comment BEGIN -->":      0,
		"<!-- plain BEGIN -->":              0,
		"<!-- plain END -->":                0,
		"GENERATED:x BEGIN outside comment": 0,
		"text":                              0,
	}
	for line, want := range cases {
		if got := RegionEdge(line); got != want {
			t.Errorf("RegionEdge(%q) = %d, want %d", line, got, want)
		}
	}
}

func TestRegionMarker_IsTheTokenOfAGeneratedRegionLine(t *testing.T) {
	t.Parallel()
	if RegionEdge("<!-- "+RegionMarker+"x BEGIN -->") != 1 || RegionEdge("<!-- x BEGIN -->") != 0 {
		t.Errorf("RegionMarker %q must decide whether a comment is a region edge", RegionMarker)
	}
}

func TestHeading_ReadsAnAtxHeadingText(t *testing.T) {
	t.Parallel()
	cases := []struct {
		line, text string
		ok         bool
	}{
		{"# Title", "Title", true},
		{"###### Six", "Six", true},
		{"####### Seven", "", false},
		{"   ## Indented", "Indented", true},
		{"    ## Code", "", false},
		{"## Closed ##", "Closed", true},
		{"##\tTab", "Tab", true},
		{"#", "", true},
		{"#hash", "", false},
		{"text", "", false},
		{"## a #b", "a #b", true},
		{"", "", false},
	}
	for _, c := range cases {
		text, ok := Heading(c.line)
		if text != c.text || ok != c.ok {
			t.Errorf("Heading(%q) = %q, %v, want %q, %v", c.line, text, ok, c.text, c.ok)
		}
	}
}

func TestFence_SkipsFromTheOpenerThroughTheCloser(t *testing.T) {
	t.Parallel()
	lines := []string{"before", "```go", "inside", "```go", "``` x", "```", "after", "~~~", "~~~x", "~~~~", "tail"}
	want := []bool{false, true, true, true, true, true, false, true, true, true, false}
	var f Fence
	for i, line := range lines {
		if got := f.Skips(line); got != want[i] {
			t.Errorf("Skips(%q) at %d = %v, want %v", line, i, got, want[i])
		}
	}
}
