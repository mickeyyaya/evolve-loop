package ship

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type compositionReceipt struct {
	TreeID   string   `json:"tree_id"`
	Packages []string `json:"packages"`
}

func receiptPath(root string) string {
	return filepath.Join(root, ".evolve", "composition-receipt.json")
}

func receiptTreeID(ctx context.Context, root string) (string, error) {
	return treeID(ctx, sysexec.DefaultRunner, root, policy.ScanCacheFor(root).MaxBytes)
}

func WriteCompositionReceipt(ctx context.Context, root string, packages []string) error {
	id, err := receiptTreeID(ctx, root)
	if err != nil {
		return fmt.Errorf("composition receipt tree id: %w", err)
	}
	body, _ := json.Marshal(compositionReceipt{TreeID: id, Packages: packages})
	return atomicwrite.Bytes(receiptPath(root), body)
}

func receiptPackages(ctx context.Context, root string) []string {
	body, err := os.ReadFile(receiptPath(root))
	if err != nil {
		return nil
	}
	var r compositionReceipt
	if json.Unmarshal(body, &r) != nil {
		return nil
	}
	if id, err := receiptTreeID(ctx, root); err != nil || id != r.TreeID {
		return nil
	}
	return r.Packages
}
