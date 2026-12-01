package testdup

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestReportKeys_OneSortedKeyForEachSiteAndEqualBodiesShareTheHash(t *testing.T) {
	t.Parallel()
	report := Report{Groups: []Group{
		{Body: "one", Sites: []string{"p/b_test.go:b", "p/a_test.go:a"}},
		{Body: "two", Sites: []string{"p/c_test.go:c", "p/d_test.go:d"}},
	}}

	keys := report.Keys()

	if len(keys) != 4 || !slices.IsSorted(keys) {
		t.Fatalf("Keys = %q, want four sorted keys: one for each site", keys)
	}
	hashes := map[string]bool{}
	for _, key := range keys {
		hash, _, ok := strings.Cut(key, " ")
		if !ok || len(hash) != 16 {
			t.Fatalf("key %q, want a 16 character hash, a space and a site", key)
		}
		hashes[hash] = true
	}
	if len(hashes) != 2 {
		t.Errorf("hashes = %v, want one hash for each distinct body", hashes)
	}
}

func TestReportKeys_AnEmptyReportHasNoKeys(t *testing.T) {
	t.Parallel()
	if keys := (Report{}).Keys(); len(keys) != 0 {
		t.Errorf("Keys = %q, want none", keys)
	}
}

const methodSource = `package p

type %s struct{}

func (r *%s) Launch(name string) string {
	prefix := name + "-"
	return prefix + name
}
`

func methodFile(types ...string) string {
	var out strings.Builder
	out.WriteString("package p\n")
	for _, typeName := range types {
		out.WriteString(strings.ReplaceAll(strings.TrimPrefix(methodSource, "package p\n"), "%s", typeName))
	}
	return out.String()
}

func TestScan_TheKeyOfAMethodNamesItsReceiverSoEqualMethodsOfOneFileKeepOneKeyEach(t *testing.T) {
	root := t.TempDir()
	plant(t, root, map[string]string{"internal/p/p_test.go": methodFile("da", "db")})

	report, err := Scan(root, baselineDay)

	if err != nil {
		t.Fatal(err)
	}
	want := []string{"internal/p/p_test.go:da.Launch", "internal/p/p_test.go:db.Launch"}
	if len(report.Groups) != 1 || !slices.Equal(report.Groups[0].Sites, want) {
		t.Fatalf("Groups = %+v, want one group with the sites %q", report.Groups, want)
	}
	if keys := report.Keys(); len(keys) != 2 {
		t.Errorf("Keys = %q, want one key for each method", keys)
	}
}

func TestRatchet_AThirdEqualMethodOfOneNameInOneFileIsARed(t *testing.T) {
	root := t.TempDir()
	plant(t, root, map[string]string{"internal/p/p_test.go": methodFile("da", "db")})
	atBaseline, err := Scan(root, baselineDay)
	if err != nil {
		t.Fatal(err)
	}
	baseline := Baseline{Keys: atBaseline.Keys(), Date: baselineDay}
	plant(t, root, map[string]string{"internal/p/p_test.go": methodFile("da", "db", "dc")})
	withThird, err := Scan(root, baselineDay)
	if err != nil {
		t.Fatal(err)
	}

	err = Check(withThird, baseline)

	if !errors.Is(err, ErrNewDuplicate) {
		t.Fatalf("Check = %v, want ErrNewDuplicate for the third method", err)
	}
}

func TestScan_TheKeyOfAGenericMethodNamesTheBareReceiverType(t *testing.T) {
	root := t.TempDir()
	generic := "package p\n\ntype box[T any] struct{}\n\nfunc (b box[T]) Launch(name string) string {\n\tprefix := name + \"-\"\n\treturn prefix + name\n}\n\nfunc plain(name string) string {\n\tprefix := name + \"-\"\n\treturn prefix + name\n}\n"
	plant(t, root, map[string]string{"internal/p/p_test.go": generic})

	report, err := Scan(root, baselineDay)

	if err != nil {
		t.Fatal(err)
	}
	want := []string{"internal/p/p_test.go:box.Launch", "internal/p/p_test.go:plain"}
	if len(report.Groups) != 1 || !slices.Equal(report.Groups[0].Sites, want) {
		t.Fatalf("Groups = %+v, want one group with the sites %q", report.Groups, want)
	}
}

func TestScan_TheKeyOfAnUncommonReceiverFormIsStable(t *testing.T) {
	root := t.TempDir()
	body := "(name string) string {\n\tprefix := name + \"-\"\n\treturn prefix + name\n}\n"
	src := "package p\n\ntype pair[K, V any] struct{}\n\nfunc (b *pair[K, V]) one" + body +
		"\nfunc (b (pair[K, V])) two" + body +
		"\nfunc (b other.Thing) three" + body
	plant(t, root, map[string]string{"internal/p/p_test.go": src})

	report, err := Scan(root, baselineDay)

	if err != nil {
		t.Fatal(err)
	}
	want := []string{"internal/p/p_test.go:pair.one", "internal/p/p_test.go:pair.two", "internal/p/p_test.go:three"}
	if len(report.Groups) != 1 || !slices.Equal(report.Groups[0].Sites, want) {
		t.Fatalf("Groups = %+v, want one group with the sites %q", report.Groups, want)
	}
}

func TestCheck_ANewSiteInTheSecondGroupFails(t *testing.T) {
	t.Parallel()
	old := Report{Groups: []Group{
		{Body: "one", Sites: []string{"p/a_test.go:a", "p/b_test.go:b"}},
		{Body: "two", Sites: []string{"p/c_test.go:c", "p/d_test.go:d"}},
	}}
	now := Report{Groups: []Group{
		old.Groups[0],
		{Body: "two", Sites: []string{"p/c_test.go:c", "p/d_test.go:d", "p/e_test.go:e"}},
	}}

	err := Check(now, Baseline{Keys: old.Keys()})

	if !errors.Is(err, ErrNewDuplicate) {
		t.Fatalf("Check = %v, want a red for the new site in the second group", err)
	}
}
