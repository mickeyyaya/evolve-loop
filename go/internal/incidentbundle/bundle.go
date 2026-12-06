// Package incidentbundle builds and checks the redacted evidence bundle of an incident record.
// See docs/architecture/packages/internal-incidentbundle.md.
package incidentbundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/evidencex"
	"github.com/mickeyyaya/evolve-loop/go/internal/inputindex"
	"github.com/mickeyyaya/evolve-loop/go/internal/redact"
)

const (
	Schema              = "incident-bundle/1"
	StateFull           = "full"
	StateExtract        = "extract"
	StatePointer        = "pointer"
	ManifestName        = "manifest.json"
	RootDir             = "knowledge-base/incidents"
	archiveCapPolicyKey = "incident.evidence.archive_cap_bytes"
)

type Limits struct {
	BudgetBytes     int
	SourceCapBytes  int
	ArchiveCapBytes int
}

type Demotion struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
}

type Result struct {
	Entry     Entry
	Demotions []Demotion
}

type ArchiveCapError struct {
	PolicyKey string
	Err       error
}

func (e *ArchiveCapError) Error() string {
	return fmt.Sprintf("evidence archive exceeds %s: %v", e.PolicyKey, e.Err)
}

var idRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-[a-z0-9][a-z0-9-]*$`)

var digitRunRE = regexp.MustCompile(`\d+`)

var findingPhrases = map[string]string{
	redact.KindSecret:  "a secret",
	redact.KindEntropy: "a high-entropy run",
	redact.KindAccount: "an account name",
}

var errorMarkers = []string{"ERROR", "FATAL", "panic:"}

type Entry struct {
	inputindex.Entry
	CapturedAt    string   `json:"captured_at"`
	SourceAddress string   `json:"source_address"`
	SourceSHA256  string   `json:"source_sha256"`
	Redactions    int      `json:"redactions"`
	State         string   `json:"state"`
	Templates     []string `json:"templates,omitempty"`
}

type Manifest struct {
	Schema  string  `json:"schema"`
	ID      string  `json:"id"`
	Entries []Entry `json:"entries"`
}

func Dir(root, id string) string { return filepath.Join(root, filepath.FromSlash(RootDir), id) }

func ArchiveDir(root string) string {
	return filepath.Join(root, ".evolve", evidencex.ArchiveDirName)
}

func ValidID(id string) bool { return idRE.MatchString(id) }

func Add(root, id, source string, lim Limits, now time.Time) (Result, error) {
	if !ValidID(id) {
		return Result{}, fmt.Errorf("incident id %q must look like yyyy-mm-dd-slug", id)
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		return Result{}, fmt.Errorf("read source: %w", err)
	}
	return addRaw(root, id, source, filepath.Base(source), raw, lim, now)
}

func AddBytes(root, id, sourceName string, raw []byte, lim Limits, now time.Time) (Result, error) {
	if !ValidID(id) {
		return Result{}, fmt.Errorf("incident id %q must look like yyyy-mm-dd-slug", id)
	}
	base := filepath.Base(sourceName)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return Result{}, fmt.Errorf("invalid source name %q", sourceName)
	}
	return addRaw(root, id, base, base, raw, lim, now)
}

func addRaw(root, id, sourceAddress, baseName string, raw []byte, lim Limits, now time.Time) (Result, error) {
	dir := Dir(root, id)
	manifest, err := loadOrNew(dir, id)
	if err != nil {
		return Result{}, err
	}
	sum := digest(raw)
	for _, held := range manifest.Entries {
		if held.SourceSHA256 == sum {
			return Result{Entry: held}, nil
		}
	}
	archive, err := archiveSource(root, sum, raw, lim.ArchiveCapBytes)
	if err != nil {
		return Result{}, err
	}
	entry, body, err := newEntry(len(manifest.Entries)+1, sourceAddress, baseName, raw, sum, lim.SourceCapBytes, now)
	if err != nil {
		return Result{}, err
	}
	manifest.Entries = append(manifest.Entries, entry)
	initialStates := make([]string, len(manifest.Entries))
	for i, e := range manifest.Entries {
		initialStates[i] = e.State
	}
	steps := []func() error{
		func() error { return atomicwrite.Bytes(filepath.Join(dir, entry.Path), body) },
		func() error { return evictOverBudget(dir, manifest.Entries, lim, archive) },
		func() error { return atomicwrite.JSON(filepath.Join(dir, ManifestName), manifest) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return Result{}, err
		}
	}
	var demotions []Demotion
	for i, e := range manifest.Entries {
		if e.State != initialStates[i] {
			demotions = append(demotions, Demotion{ID: e.ID, From: initialStates[i], To: e.State})
		}
	}
	return Result{Entry: manifest.Entries[len(manifest.Entries)-1], Demotions: demotions}, nil
}

func archiveSource(root, sum string, raw []byte, capBytes int) (evidencex.EvidenceArchive, error) {
	archive, err := evidencex.NewLocalArchive(ArchiveDir(root), int64(capBytes))
	if err != nil {
		return nil, err
	}
	if err := archive.Put(sum, raw); err != nil {
		if errors.Is(err, evidencex.ErrArchiveTooLarge) {
			return nil, &ArchiveCapError{PolicyKey: archiveCapPolicyKey, Err: err}
		}
		return nil, err
	}
	return archive, nil
}

func Check(root, id string) ([]string, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("incident id %q must look like yyyy-mm-dd-slug", id)
	}
	dir := Dir(root, id)
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	manifest, err := load(dir)
	if err != nil {
		return nil, err
	}
	var problems []string
	listed := map[string]bool{ManifestName: true}
	for _, entry := range manifest.Entries {
		switch entry.State {
		case StateFull, StateExtract:
			listed[entry.Path] = true
			problems = append(problems, checkCopy(dir, entry)...)
		case StatePointer:
			if !evidencex.ArchiveContains(ArchiveDir(root), entry.SourceSHA256) {
				problems = append(problems, fmt.Sprintf("%s: pointer source is not in archive (%s)", entry.ID, entry.SourceSHA256))
			}
		}
	}
	problems = append(problems, unlistedFiles(files, listed)...)
	return problems, nil
}

func CheckAll(root string) (map[string][]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(RootDir)))
	if errors.Is(err, os.ErrNotExist) {
		return map[string][]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		problems, err := Check(root, e.Name())
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		out[e.Name()] = problems
	}
	return out, nil
}

func newEntry(seq int, sourceAddress, baseName string, raw []byte, sum string, sourceCapBytes int, now time.Time) (Entry, []byte, error) {
	redacted, findings := redact.Scan(string(raw))
	address, _ := redact.Scan(sourceAddress)
	body := []byte(redacted)
	state := StateFull
	if len(raw) > sourceCapBytes {
		ext, err := extractRedacted(redacted, sourceCapBytes)
		if err != nil {
			return Entry{}, nil, err
		}
		body = ext
		state = StateExtract
	}
	id := fmt.Sprintf("src-%02d", seq)
	copySum := digest(body)
	return Entry{
		Entry: inputindex.Entry{
			ID:      id,
			Class:   "evidence",
			Kind:    "log",
			Path:    id + "-" + baseName,
			Summary: fmt.Sprintf("copy of %s, %d bytes", baseName, len(body)),
			Bytes:   int64(len(body)),
			SHA256:  copySum,
		},
		CapturedAt:    now.UTC().Format(time.RFC3339),
		SourceAddress: address,
		SourceSHA256:  sum,
		Redactions:    len(findings),
		State:         state,
		Templates:     errorTemplates(redacted),
	}, body, nil
}

func extractRedacted(redacted string, budget int) ([]byte, error) {
	res, err := evidencex.Extract([]byte(redacted), evidencex.Options{Mode: evidencex.ModeExtract, Budget: budget})
	if err != nil {
		return nil, err
	}
	return []byte(res.Text), nil
}

func errorTemplates(text string) []string {
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if template, ok := templateOf(line); ok {
			seen[template] = true
		}
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func templateOf(line string) (string, bool) {
	marked := false
	for _, m := range errorMarkers {
		marked = marked || strings.Contains(line, m)
	}
	if !marked {
		return "", false
	}
	fields := strings.Fields(line)
	if len(fields) > 0 && fields[0][0] >= '0' && fields[0][0] <= '9' {
		fields = fields[1:]
	}
	return digitRunRE.ReplaceAllString(strings.Join(fields, " "), "#"), len(fields) > 0
}

func evictOverBudget(dir string, entries []Entry, lim Limits, archive evidencex.EvidenceArchive) error {
	if err := demotePhase(entries, StateFull, lim.BudgetBytes, func(e *Entry) error {
		return demoteToExtract(dir, e, lim.SourceCapBytes, archive)
	}); err != nil {
		return err
	}
	return demotePhase(entries, StateExtract, lim.BudgetBytes, func(e *Entry) error {
		return demoteToPointer(dir, e)
	})
}

func demotePhase(entries []Entry, state string, budgetBytes int, demote func(*Entry) error) error {
	for keptBytes(entries) > int64(budgetBytes) {
		idx := largestWithState(entries, state)
		if idx < 0 {
			return nil
		}
		if err := demote(&entries[idx]); err != nil {
			return err
		}
	}
	return nil
}

func demoteToExtract(dir string, entry *Entry, sourceCapBytes int, archive evidencex.EvidenceArchive) error {
	raw, err := archive.Get(entry.SourceSHA256)
	if err != nil {
		return err
	}
	redacted, _ := redact.Scan(string(raw))
	body, err := extractRedacted(redacted, sourceCapBytes)
	if err != nil {
		return err
	}
	if err := atomicwrite.Bytes(filepath.Join(dir, entry.Path), body); err != nil {
		return err
	}
	entry.State = StateExtract
	entry.Bytes = int64(len(body))
	entry.SHA256 = digest(body)
	entry.Summary = fmt.Sprintf("copy of %s, %d bytes", filepath.Base(entry.Path), len(body))
	return nil
}

func demoteToPointer(dir string, entry *Entry) error {
	if err := os.Remove(filepath.Join(dir, entry.Path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("drop %s: %w", entry.Path, err)
	}
	entry.State = StatePointer
	entry.Path = ""
	entry.SHA256 = ""
	return nil
}

func keptBytes(entries []Entry) int64 {
	var total int64
	for _, e := range entries {
		if e.State != StatePointer {
			total += e.Bytes
		}
	}
	return total
}

func largestWithState(entries []Entry, state string) int {
	best := -1
	for i, e := range entries {
		if e.State == state && (best < 0 || e.Bytes > entries[best].Bytes) {
			best = i
		}
	}
	return best
}

func checkCopy(dir string, entry Entry) []string {
	body, err := os.ReadFile(filepath.Join(dir, entry.Path))
	if err != nil {
		return []string{fmt.Sprintf("%s: copy is unreadable: %v", entry.ID, err)}
	}
	var problems []string
	if got := digest(body); got != entry.SHA256 {
		problems = append(problems, fmt.Sprintf("%s: %s changed since capture (sha256 %s, manifest %s)", entry.ID, entry.Path, got, entry.SHA256))
	}
	text := string(body)
	_, findings := redact.Scan(text)
	for _, finding := range findings {
		problems = append(problems, fmt.Sprintf("%s: %s holds %s that redact.Scan would replace", entry.ID, entry.Path, findingPhrases[finding.Kind]))
	}
	return problems
}

func unlistedFiles(files []os.DirEntry, listed map[string]bool) []string {
	var problems []string
	for _, e := range files {
		if !listed[e.Name()] {
			problems = append(problems, fmt.Sprintf("%s is in the bundle but not in the manifest", e.Name()))
		}
	}
	return problems
}

func loadOrNew(dir, id string) (*Manifest, error) {
	manifest, err := load(dir)
	if errors.Is(err, os.ErrNotExist) {
		return &Manifest{Schema: Schema, ID: id}, nil
	}
	return manifest, err
}

func load(dir string) (*Manifest, error) {
	raw, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return nil, err
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	return &manifest, nil
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
