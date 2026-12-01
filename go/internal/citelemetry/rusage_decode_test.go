package citelemetry

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
)

const rusageLines = `{"package":"cmd/a","wall_s":1.5,"user_s":1,"system_s":0.25,"peak_rss_mb":10,"block_in":0,"block_out":1,"ctx_voluntary":2,"ctx_involuntary":3,"exit_code":0}

{"package":"cmd/b","wall_s":0.5,"user_s":0,"system_s":0,"peak_rss_mb":0,"exit_code":0,"note":"rusage: unavailable"}
`

func TestDecodeRusage_DecodesTheTestrusageLineShapeWithItsNote(t *testing.T) {
	t.Parallel()
	got, err := DecodeRusage([]byte(rusageLines))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("decoded %d lines, want 2", len(got))
	}
	if got[0].Package != "cmd/a" || got[0].UserS != 1 || got[0].SystemS != 0.25 || got[0].WallS != 1.5 || got[0].Note != "" {
		t.Errorf("first line = %+v", got[0])
	}
	if got[1].Package != "cmd/b" || got[1].Note != "rusage: unavailable" {
		t.Errorf("second line = %+v", got[1])
	}
}

func TestPackageRusage_UnavailableIsTheNoteOfTheSharedConstant(t *testing.T) {
	t.Parallel()
	cases := []struct {
		note string
		want bool
	}{
		{UnavailableNote, true},
		{"", false},
		{"other note", false},
	}
	for _, c := range cases {
		if got := (PackageRusage{Note: c.note}).Unavailable(); got != c.want {
			t.Errorf("Unavailable() with note %q = %v, want %v", c.note, got, c.want)
		}
	}
	got, err := DecodeRusage([]byte(rusageLines))
	if err != nil || got[0].Unavailable() || !got[1].Unavailable() {
		t.Errorf("decoded lines: unavailable = %v and %v, want false and true (err %v)", got[0].Unavailable(), got[1].Unavailable(), err)
	}
}

func TestDecodeRusage_NamesTheFileLineOfAnError(t *testing.T) {
	t.Parallel()
	var syntax *json.SyntaxError
	cases := []struct {
		name, data string
		line       int
		is         func(error) bool
	}{
		{"malformed", "{\"package\":\"cmd/a\"}\n\n{not json}\n", 3, func(err error) bool { return errors.As(err, &syntax) }},
		{"no package", "{\"package\":\"cmd/a\"}\n{\"wall_s\":1}\n", 2, func(err error) bool { return errors.Is(err, errNoPackage) }},
	}
	for _, c := range cases {
		got, err := DecodeRusage([]byte(c.data))
		var lineErr *LineError
		if !errors.As(err, &lineErr) || lineErr.Line != c.line || !c.is(err) || got != nil {
			t.Errorf("%s: got %v, err %v, want a LineError at line %d", c.name, got, err, c.line)
		}
	}
}

func TestLineError_PrintsItsLineAndUnwrapsToItsCause(t *testing.T) {
	t.Parallel()
	err := &LineError{Line: 7, Err: errNoPackage}
	if got, want := err.Error(), "line 7: rusage line has no package"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if err.Unwrap() != errNoPackage {
		t.Errorf("Unwrap() = %v, want the cause", err.Unwrap())
	}
}

func TestWithPackages_RefusesARusageLineWithNoPackage(t *testing.T) {
	t.Parallel()
	dir := writeDir(t, map[string]string{testJSONFile: stream, rusageFile: "{\"wall_s\":1}\n"})
	jobs := writeDir(t, map[string]string{"jobs.json": jobsJSON})
	_, err := Run(filepath.Join(jobs, "jobs.json"), []string{"macOS job=" + dir})
	var lineErr *LineError
	if !errors.As(err, &lineErr) || lineErr.Line != 1 || !errors.Is(err, errNoPackage) {
		t.Errorf("err = %v, want a LineError at line 1 for a line with no package", err)
	}
}
