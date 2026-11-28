package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const ShadowSchema = "evolve.kb.shadow/1"

var ErrNilSink = errors.New("research: shadow sink is nil")

type ShadowRecord struct {
	Schema         string   `json:"schema"`
	At             string   `json:"at"`
	Query          Query    `json:"query"`
	Current        []string `json:"current"`
	Candidate      []string `json:"candidate,omitempty"`
	CandidateError string   `json:"candidate_error,omitempty"`
}

type ShadowSink interface {
	Record(ctx context.Context, r ShadowRecord) error
}

type ShadowKB struct {
	current   KB
	candidate KB
	sink      ShadowSink
	now       func() time.Time
	mu        sync.Mutex
	sinkErr   error
}

func NewShadowKB(current, candidate KB, sink ShadowSink, now func() time.Time) (*ShadowKB, error) {
	if current == nil || candidate == nil {
		return nil, ErrNilSource
	}
	if sink == nil {
		return nil, ErrNilSink
	}
	if now == nil {
		now = time.Now
	}
	return &ShadowKB{current: current, candidate: candidate, sink: sink, now: now}, nil
}

func (s *ShadowKB) Lookup(ctx context.Context, q Query) ([]Lesson, error) {
	cur, err := s.current.Lookup(ctx, q)
	if err != nil {
		return nil, err
	}
	rec := ShadowRecord{Schema: ShadowSchema, At: s.now().UTC().Format(time.RFC3339), Query: q, Current: lessonIDs(cur)}
	if cand, cerr := s.candidate.Lookup(ctx, q); cerr != nil {
		rec.CandidateError = cerr.Error()
	} else {
		rec.Candidate = lessonIDs(cand)
	}
	if serr := s.sink.Record(ctx, rec); serr != nil {
		s.mu.Lock()
		s.sinkErr = fmt.Errorf("research: shadow record: %w", serr)
		s.mu.Unlock()
	}
	return cur, nil
}

func (s *ShadowKB) LastSinkError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sinkErr
}

func lessonIDs(ls []Lesson) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.ID
	}
	return out
}

type NDJSONShadowSink struct {
	path string
	mu   sync.Mutex
}

func NewNDJSONShadowSink(path string) *NDJSONShadowSink { return &NDJSONShadowSink{path: path} }

func (n *NDJSONShadowSink) Record(_ context.Context, r ShadowRecord) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(n.path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(n.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(f).Encode(r), f.Close())
}

type warnSink struct {
	inner ShadowSink
	warn  io.Writer
}

func (w warnSink) Record(ctx context.Context, r ShadowRecord) error {
	err := w.inner.Record(ctx, r)
	if err != nil && w.warn != nil {
		fmt.Fprintf(w.warn, "WARN: kb shadow record failed: %v\n", err)
	}
	return err
}
