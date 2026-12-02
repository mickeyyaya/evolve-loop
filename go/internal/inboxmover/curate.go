package inboxmover

import (
	"context"
	"fmt"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover/lifecycle"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

type (
	EditOp    = lifecycle.EditOp
	FieldEdit = lifecycle.FieldEdit
)

const (
	EditSet    = lifecycle.EditSet
	EditAdd    = lifecycle.EditAdd
	EditRemove = lifecycle.EditRemove
)

var ErrNotWithdrawable = lifecycle.ErrNotWithdrawable

func Edit(opts Options, target string, edits []FieldEdit) (string, error) {
	return EditBecause(opts, target, "", edits)
}

func EditBecause(opts Options, target, reason string, edits []FieldEdit) (string, error) {
	return withMover(opts, func(m *lifecycle.Mover) (string, error) { return m.EditBecause(target, reason, edits) })
}

func CheckEdit(edits []FieldEdit, reason string) error {
	return lifecycle.CheckEdit(edits, reason)
}

func EditHeld(opts Options, taskID string, cycle int, edits []FieldEdit) (string, error) {
	return withMover(opts, func(m *lifecycle.Mover) (string, error) { return m.EditHeld(taskID, cycle, edits) })
}

func Withdraw(opts Options, taskID, reason string) (string, error) {
	return withMover(opts, func(m *lifecycle.Mover) (string, error) { return m.Withdraw(taskID, reason) })
}

func VerifyPremise(opts Options, taskID, evidence string) (string, error) {
	return withMover(opts, func(m *lifecycle.Mover) (string, error) { return m.VerifyPremise(taskID, evidence) })
}

func originMainHead(root string) (string, error) {
	ctx := context.Background()
	main, err := mainsource.Resolve(ctx, root)
	if err != nil {
		return "", err
	}
	out, stderr, code, err := gitexec.Default(root).Capture(ctx, "rev-parse", "--verify", "--quiet", main.Ref+"^{commit}")
	switch {
	case err != nil:
		return "", fmt.Errorf("git rev-parse %s: %w", main.Name, err)
	case code != 0:
		return "", fmt.Errorf("git rev-parse %s exit=%d: %s", main.Name, code, strings.TrimSpace(stderr))
	}
	return strings.TrimSpace(out), nil
}
