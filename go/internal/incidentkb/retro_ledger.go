package incidentkb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	CodeUnmappedEvent    = "unmapped-event"
	CodeRetroLedgerChain = "retro-ledger-chain"

	KindSourceUnreadable = "source-unreadable"
	KindAmendment        = "amendment"
	KindRestartOverride  = "restart-override"

	MapRecord     = "record"
	MapSessionLog = "session-log"
	MapExclusion  = "exclusion"
	MapUnmapped   = "unmapped"

	scopeLedgerFile    = "scope.ndjson"
	timelineLedgerFile = "timeline.ndjson"
	genesisHash        = "0000000000000000000000000000000000000000000000000000000000000000"
)

var (
	ErrRetroChain = errors.New("retro ledger hash chain is broken")

	ExclusionReasons = []string{"expected-by-design", "duplicate-of-mapped-event", "informational-only", "outside-incident-scope"}

	retroLedgers = []string{scopeLedgerFile, timelineLedgerFile}
)

type RetroWindow struct {
	From time.Time
	To   time.Time
}

func (w RetroWindow) holds(at time.Time) bool {
	return !at.Before(w.From) && !at.After(w.To)
}

type RetroEvent struct {
	ID        string
	Source    string
	Kind      string
	Code      string
	Ref       string
	At        time.Time
	KnownThen bool
	Text      string
	Stdout    string
	Stderr    string
	ExitCode  *int
}

type RetroSource interface {
	Name() string
	Events(RetroWindow) ([]RetroEvent, error)
}

type RetroMapping struct {
	To     string
	Ref    string
	Reason string
}

type RetroMapper func(RetroEvent) (RetroMapping, bool)

type ScopeRow struct {
	Event  string `json:"event"`
	Entry  string `json:"entry"`
	Source string `json:"source"`
	Kind   string `json:"kind"`
	At     string `json:"at"`
	Map    string `json:"map"`
	Ref    string `json:"ref,omitempty"`
	Reason string `json:"reason,omitempty"`
	Text   string `json:"text,omitempty"`
}

type RetroScope struct {
	Rows     []ScopeRow
	Events   int
	Mapped   int
	Excluded int
	Unmapped int
}

func (s RetroScope) Summary() string {
	return fmt.Sprintf("events=%d mapped=%d excluded=%d unmapped=%d", s.Events, s.Mapped, s.Excluded, s.Unmapped)
}

type timelineRow struct {
	At        string `json:"at"`
	Event     string `json:"event,omitempty"`
	Entry     string `json:"entry,omitempty"`
	Source    string `json:"source,omitempty"`
	Kind      string `json:"kind"`
	KnownThen bool   `json:"known_then"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Text      string `json:"text,omitempty"`
}

type ledgerLine struct {
	Prev string          `json:"prev"`
	Hash string          `json:"hash"`
	Row  json.RawMessage `json:"row"`
}

type retroEntry struct {
	id   string
	text string
}

func CollectRetro(dir string, w RetroWindow, sources []RetroSource, mapper RetroMapper) (RetroScope, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return RetroScope{}, err
	}
	known, err := ReadRetroScope(dir)
	if err != nil {
		return RetroScope{}, err
	}
	byEntry := make(map[string]ScopeRow, len(known.Rows))
	for _, row := range known.Rows {
		byEntry[row.Entry] = row
	}
	var scopeRows, timelineRows []any
	for _, ev := range gatherRetroEvents(w, sources) {
		m := resolveMapping(ev, mapper)
		for _, en := range retroEntries(ev) {
			old, seen := byEntry[en.id]
			if seen && (old.Map != MapUnmapped || m.To == MapUnmapped) {
				continue
			}
			row := ScopeRow{Event: ev.ID, Entry: en.id, Source: ev.Source, Kind: ev.Kind, At: utcStamp(ev.At), Map: m.To, Ref: m.Ref, Reason: m.Reason, Text: en.text}
			scopeRows = append(scopeRows, row)
			if !seen {
				timelineRows = append(timelineRows, timelineRow{At: row.At, Event: ev.ID, Entry: en.id, Source: ev.Source, Kind: ev.Kind, KnownThen: ev.KnownThen, Text: en.text})
			}
		}
	}
	if err := appendLedger(filepath.Join(dir, scopeLedgerFile), scopeRows); err != nil {
		return RetroScope{}, err
	}
	if err := appendLedger(filepath.Join(dir, timelineLedgerFile), timelineRows); err != nil {
		return RetroScope{}, err
	}
	return ReadRetroScope(dir)
}

func ReadRetroScope(dir string) (RetroScope, error) {
	lines, err := readLedger(filepath.Join(dir, scopeLedgerFile))
	if err != nil {
		return RetroScope{}, err
	}
	var scope RetroScope
	index := map[string]int{}
	for _, line := range lines {
		var row ScopeRow
		if err := json.Unmarshal(line.Row, &row); err != nil {
			return RetroScope{}, fmt.Errorf("%w: %v", ErrRetroChain, err)
		}
		if i, seen := index[row.Entry]; seen {
			scope.Rows[i] = row
			continue
		}
		index[row.Entry] = len(scope.Rows)
		scope.Rows = append(scope.Rows, row)
	}
	maps := map[string]string{}
	for _, row := range scope.Rows {
		maps[row.Event] = row.Map
	}
	scope.Events = len(maps)
	for _, m := range maps {
		switch m {
		case MapUnmapped:
			scope.Unmapped++
		case MapExclusion:
			scope.Excluded++
		default:
			scope.Mapped++
		}
	}
	return scope, nil
}

func CheckRetro(dir string) []string {
	var codes []string
	for _, name := range retroLedgers {
		if VerifyRetroChain(filepath.Join(dir, name)) != nil {
			codes = append(codes, CodeRetroLedgerChain)
		}
	}
	if scope, err := ReadRetroScope(dir); err == nil {
		for range scope.Unmapped {
			codes = append(codes, CodeUnmappedEvent)
		}
	}
	return codes
}

func VerifyRetroChain(path string) error {
	_, err := readLedger(path)
	return err
}

func AppendRetroAmendment(dir string, t RetroTransition, at time.Time) error {
	if !t.Amendment {
		return fmt.Errorf("transition %s -> %s is not an amendment", t.From, t.To)
	}
	row := timelineRow{At: utcStamp(at), Kind: KindAmendment, KnownThen: true, From: t.From, To: t.To}
	return appendLedger(filepath.Join(dir, timelineLedgerFile), []any{row})
}

func utcStamp(at time.Time) string { return at.UTC().Format(time.RFC3339) }

func gatherRetroEvents(w RetroWindow, sources []RetroSource) []RetroEvent {
	var all []RetroEvent
	for _, s := range sources {
		events, err := s.Events(w)
		if err != nil {
			all = append(all, RetroEvent{ID: s.Name() + "-unreadable", Source: s.Name(), Kind: KindSourceUnreadable, At: w.From, Text: err.Error()})
			continue
		}
		for _, ev := range events {
			if w.holds(ev.At) {
				all = append(all, ev)
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if !all[i].At.Equal(all[j].At) {
			return all[i].At.Before(all[j].At)
		}
		return all[i].ID < all[j].ID
	})
	return all
}

func resolveMapping(ev RetroEvent, mapper RetroMapper) RetroMapping {
	if ev.Kind == KindSourceUnreadable {
		return RetroMapping{To: MapUnmapped}
	}
	m, ok := mapper(ev)
	if !ok || !validMapping(m) {
		return RetroMapping{To: MapUnmapped}
	}
	return m
}

func validMapping(m RetroMapping) bool {
	switch m.To {
	case MapRecord, MapSessionLog:
		return m.Ref != ""
	case MapExclusion:
		return slices.Contains(ExclusionReasons, m.Reason)
	}
	return false
}

func retroEntries(ev RetroEvent) []retroEntry {
	if ev.Stdout == "" && ev.Stderr == "" && ev.ExitCode == nil {
		return []retroEntry{{ev.ID, ev.Text}}
	}
	exit := ""
	if ev.ExitCode != nil {
		exit = strconv.Itoa(*ev.ExitCode)
	}
	return []retroEntry{{ev.ID + "/stdout", ev.Stdout}, {ev.ID + "/stderr", ev.Stderr}, {ev.ID + "/exit", exit}}
}

func chainHash(prev string, row []byte) string {
	sum := sha256.Sum256(append([]byte(prev), row...))
	return hex.EncodeToString(sum[:])
}

func readLedger(path string) ([]ledgerLine, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("retro ledger %s: %w", path, err)
	}
	text := strings.TrimSuffix(string(raw), "\n")
	if text == "" {
		return nil, nil
	}
	var lines []ledgerLine
	prev := genesisHash
	for i, one := range strings.Split(text, "\n") {
		var line ledgerLine
		if err := json.Unmarshal([]byte(one), &line); err != nil {
			return nil, fmt.Errorf("%w: line %d: %v", ErrRetroChain, i+1, err)
		}
		if line.Prev != prev || line.Hash != chainHash(prev, line.Row) {
			return nil, fmt.Errorf("%w: line %d", ErrRetroChain, i+1)
		}
		prev = line.Hash
		lines = append(lines, line)
	}
	return lines, nil
}

func appendLedger(path string, rows []any) error {
	if len(rows) == 0 {
		return nil
	}
	existing, err := readLedger(path)
	if err != nil {
		return err
	}
	prev := genesisHash
	if n := len(existing); n > 0 {
		prev = existing[n-1].Hash
	}
	var buf bytes.Buffer
	for _, row := range rows {
		body, _ := json.Marshal(row)
		line, _ := json.Marshal(ledgerLine{Prev: prev, Hash: chainHash(prev, body), Row: body})
		prev = chainHash(prev, body)
		buf.Write(line)
		buf.WriteByte('\n')
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(buf.Bytes())
	return errors.Join(werr, f.Close())
}

func SignalRecords(root string) (map[string]string, error) {
	out := map[string]string{}
	err := walkIncidentFiles(root, func(_ string, id string, raw []byte, legacy bool) error {
		if legacy || isRetroDoc(raw) {
			return nil
		}
		rec, err := Parse(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		for _, code := range rec.Signals {
			if _, taken := out[code]; !taken {
				out[code] = id
			}
		}
		return nil
	})
	return out, err
}
