package inboxmover

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const CodeHubFilesUnnamed signalcenter.Code = "INBOX_HUB_FILES_UNNAMED"

var hubDirectoryFamilies = map[string]string{
	"go/cmd/evolve":    "cmd_<verb>.go",
	"go/internal/core": "<feature>.go",
}

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleInbox, CodeHubFilesUnnamed, "an inbox item declared a whole hub directory instead of naming the files it changes; fields.task_id, hub, family, stage=shadow or enforce, step=intake")
}

var ErrHubFilesUnnamed = errors.New("the item declares a whole hub directory in files")

type HubFilesUnnamedError struct {
	ItemID string
	Hubs   []string
}

func (e *HubFilesUnnamedError) Error() string {
	families := make([]string, len(e.Hubs))
	for i, hub := range e.Hubs {
		families[i] = hub + "/" + hubDirectoryFamilies[hub]
	}
	return fmt.Sprintf("%s: item %s declares whole hub directory %s in files; rule: name the files the item changes (%s); stage key %s is enforce",
		CodeHubFilesUnnamed, e.ItemID, strings.Join(e.Hubs, ", "), strings.Join(families, ", "), policy.InboxHubFilesStageKey)
}

func (e *HubFilesUnnamedError) Unwrap() error { return ErrHubFilesUnnamed }

func CheckUnnamedHubFiles(item inboxbatch.Item, stage policy.InboxHubFilesStage, signals *signalcenter.Center) error {
	if stage == policy.InboxHubFilesOff {
		return nil
	}
	hubs := emitUnnamedHubFiles(item, string(stage), signals)
	if stage != policy.InboxHubFilesEnforce || len(hubs) == 0 {
		return nil
	}
	return &HubFilesUnnamedError{ItemID: item.ID, Hubs: hubs}
}

func emitUnnamedHubFiles(item inboxbatch.Item, stage string, signals *signalcenter.Center) []string {
	var matched []string
	seen := map[string]bool{}
	for _, p := range item.DeclaredPaths() {
		clean := path.Clean(strings.TrimSuffix(filepath.ToSlash(p), "/"))
		family, isHub := hubDirectoryFamilies[clean]
		if !isHub || seen[clean] {
			continue
		}
		seen[clean] = true
		matched = append(matched, clean)
		if signals != nil {
			signals.Emit(signalcenter.Event{
				Module:   signalcenter.ModuleInbox,
				Origin:   "inboxmover.CheckUnnamedHubFiles",
				Kind:     signalcenter.KindInboxWarning,
				Severity: signalcenter.SeverityWarn,
				Code:     CodeHubFilesUnnamed,
				Reason:   fmt.Sprintf("item %s declares whole hub directory %s in files; name specific %s files instead", item.ID, clean, family),
				Fields: map[string]string{
					"task_id": item.ID,
					"hub":     clean,
					"family":  family,
					"stage":   stage,
					"step":    "intake",
				},
			})
		}
	}
	return matched
}
