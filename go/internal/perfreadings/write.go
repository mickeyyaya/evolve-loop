package perfreadings

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasetiming"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func Path(evolveDir string, number int) string {
	return filepath.Join(evolveDir, "waves", fmt.Sprintf("wave-%d", number), FileName)
}

func tolerateMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func Write(evolveDir string) (string, error) {
	records, err := wave.NewStore(evolveDir).Records()
	if err != nil {
		return "", fmt.Errorf("read the wave records: %w", err)
	}
	if len(records) == 0 {
		return "", nil
	}
	last := len(records) - 1
	rec := records[last]
	in, readErrs := gather(evolveDir, rec, wave.BoundsOf(records, last))
	body, err := encode(build(in))
	if err != nil {
		return "", err
	}
	path := Path(evolveDir, rec.Number)
	if err := atomicwrite.Bytes(path, body); err != nil {
		return "", errors.Join(append(readErrs, fmt.Errorf("write the readings file: %w", err))...)
	}
	return path, errors.Join(readErrs...)
}

func gather(evolveDir string, rec wave.Record, bounds wave.Bounds) (waveInput, []error) {
	in := waveInput{Wave: rec.Number}
	var errs []error
	cycles, _, err := lanetime.ReadCycles(evolveDir, bounds.Floor, bounds.Ceiling)
	errs = appendIf(errs, tolerateMissing(err))
	for _, c := range cycles {
		timing, err := phasetiming.Read(filepath.Join(evolveDir, "runs", fmt.Sprintf("cycle-%d", c.ID)))
		errs = appendIf(errs, tolerateMissing(err))
		in.Lanes = append(in.Lanes, laneInput{Cycle: c, Timing: timing})
	}
	stream, _, err := lanetime.ReadStream(filepath.Join(evolveDir, signalcenter.StreamFileName))
	errs = appendIf(errs, tolerateMissing(err))
	samples, from, to := lanetime.WaveSamples(stream.Samples, rec.PID, rec.StartedAt, rec.WindowEnd())
	in.Slots, in.Samples = lanetime.SlotUse(samples, from, to), len(samples)
	return in, errs
}

func appendIf(errs []error, err error) []error {
	if err != nil {
		return append(errs, err)
	}
	return errs
}
