package integration

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

const stateLandedLocal PRState = "LANDED_LOCAL"

const briefSuffix = ".brief.txt"

var errNoRecord = errors.New("integration: no record holds this reference")

type headReader interface {
	Head(ctx context.Context) (string, error)
}

type RecordHost struct {
	Root string
	Main headReader
}

func (h RecordHost) find(ref int) (DeliverableRecord, error) {
	rec, ok := FindConsoleRecord(h.Root, ref)
	if !ok {
		return DeliverableRecord{}, fmt.Errorf("%w: reference %d under %s", errNoRecord, ref, WaveDir(h.Root, ConsoleWave))
	}
	return rec, nil
}

func (h RecordHost) Ready(context.Context) ([]int, error) {
	var refs []int
	for _, l := range ListRecords(h.Root).Listed {
		if l.Record.Console() && !l.Record.LandedLocal() {
			refs = append(refs, l.Record.Ref())
		}
	}
	slices.SortFunc(refs, cmp.Compare[int])
	return refs, nil
}

func (h RecordHost) Comment(_ context.Context, ref int, body string) error {
	rec, err := h.find(ref)
	if err != nil {
		return err
	}
	path := strings.TrimSuffix(rec.path(WaveDir(h.Root, ConsoleWave)), ".json") + briefSuffix
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return fmt.Errorf("integration: write the brief of %s: %w", rec.Label(), err)
	}
	return nil
}

func (h RecordHost) Close(ctx context.Context, ref int, _ string) error {
	rec, err := h.find(ref)
	if err != nil {
		return err
	}
	head, err := h.Main.Head(ctx)
	if err != nil {
		return err
	}
	rec.Landed = &LocalLanding{Main: head}
	_, err = WriteRecord(WaveDir(h.Root, ConsoleWave), rec)
	return err
}

func (h RecordHost) State(_ context.Context, ref int) (PRState, error) {
	rec, err := h.find(ref)
	if err != nil {
		return "", err
	}
	if rec.LandedLocal() {
		return stateLandedLocal, nil
	}
	return stateOpen, nil
}

func (RecordHost) Spend(string, DeliverableRecord) error { return nil }

func (RecordHost) OpenBatches(context.Context) ([]int, error) { return nil, nil }

func (RecordHost) HeadOID(context.Context, int) (string, error) { return "", nil }
