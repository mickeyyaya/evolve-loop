package core

import (
	"context"
	"errors"
	"fmt"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipmanifest"
)

var errNoTreeKey = errors.New("no receipt tree key")

type TreeKey struct{ id string }

func NewTreeKey(id string) (TreeKey, error) {
	if id == "" {
		return TreeKey{}, errNoTreeKey
	}
	return TreeKey{id: id}, nil
}

func (k TreeKey) Valid() bool { return k.id != "" }

func (k TreeKey) String() string { return k.id }

func (k TreeKey) Matches(other TreeKey) bool { return k.id != "" && k.id == other.id }

func ReceiptTreeKey(ctx context.Context, in ReviewInput) (TreeKey, error) {
	if in.Worktree == "" || in.Workspace == "" || inPlaceWorktree(in.Worktree, in.ProjectRoot) {
		return TreeKey{}, errNoTreeKey
	}
	snap, err := shipmanifest.TakeShipTree(ctx, shipmanifest.GitIn(ctx, in.Worktree), in.Worktree, in.Workspace)
	if err != nil {
		return TreeKey{}, fmt.Errorf("receipt tree key: %w", err)
	}
	return NewTreeKey(snap.Tree)
}
