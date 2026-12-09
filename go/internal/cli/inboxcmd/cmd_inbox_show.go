package inboxcmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/heldproposal"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover"
)

var menuStatusNames = [...]string{
	inboxmover.MenuReady:   "ready",
	inboxmover.MenuConsole: "console",
	inboxmover.MenuWaiting: "waiting",
}

type shownItem struct {
	ID     string          `json:"id"`
	Path   string          `json:"path"`
	Status string          `json:"status"`
	Reason string          `json:"reason,omitempty"`
	Item   json.RawMessage `json:"item"`
}

func runInboxShow(root string, args []string, stdout, stderr io.Writer, deps Deps) int {
	id, asJSON, ok := parseInboxShowArgs(args)
	if !ok {
		fmt.Fprintln(stderr, inboxUsage("show"))
		return 10
	}
	inbox, err := loadPendingInbox(root, "show", stderr, deps)
	if err != nil {
		fmt.Fprintf(stderr, "inbox show: %v\n", err)
		return 2
	}
	for _, it := range inbox.items {
		if it.ID == id {
			return printShownItem(inbox, it, asJSON, stdout, stderr)
		}
	}
	if shown, held := heldShownItem(root, inbox.opts, id); held {
		return writeShownItem(shown, shown.Item, asJSON, stdout, stderr)
	}
	fmt.Fprintf(stderr, "inbox show: %s\n", notPendingReason(inbox.opts, id))
	return 1
}

func heldShownItem(root string, opts inboxmover.Options, id string) (shownItem, bool) {
	ds := inboxmover.ResolveDispatchState(opts, id)
	cycle, _ := inboxbatch.ParseProcessingCycle(ds.Detail)
	rec, found, err := heldproposal.ReadRecord(filepath.Join(root, ".evolve"), cycle)
	raw, readErr := os.ReadFile(ds.Path)
	if ds.State != inboxmover.StateProcessing || err != nil || readErr != nil || !found || rec.Status != heldproposal.StatusHeld {
		return shownItem{}, false
	}
	rel := strings.TrimPrefix(ds.Path, opts.InboxDir+string(filepath.Separator))
	return shownItem{ID: id, Path: ".evolve/inbox/" + filepath.ToSlash(rel), Status: heldproposal.StatusHeld, Reason: fmt.Sprintf("cycle %d", cycle), Item: raw}, true
}

func parseInboxShowArgs(args []string) (id string, asJSON, ok bool) {
	for _, a := range args {
		switch {
		case a == "--json":
			asJSON = true
		case strings.HasPrefix(a, "-") || id != "" || strings.TrimSpace(a) == "":
			return "", false, false
		default:
			id = a
		}
	}
	return id, asJSON, id != ""
}

func notPendingReason(opts inboxmover.Options, id string) string {
	ds := inboxmover.ResolveDispatchState(opts, id)
	if ds.State == inboxmover.StateUnknown {
		return "no inbox item " + id
	}
	return strings.TrimSpace(fmt.Sprintf("%s is not pending: it is %s %s", id, ds.State, ds.Detail))
}

func printShownItem(inbox pendingInbox, it inboxbatch.Item, asJSON bool, stdout, stderr io.Writer) int {
	raw, err := os.ReadFile(filepath.Join(inbox.opts.InboxDir, it.Path))
	if err != nil {
		fmt.Fprintf(stderr, "inbox show: %v\n", err)
		return 2
	}
	place, reason := inbox.place(it)
	shown := shownItem{ID: it.ID, Path: ".evolve/inbox/" + it.Path, Status: menuStatusNames[place], Reason: reason, Item: raw}
	return writeShownItem(shown, raw, asJSON, stdout, stderr)
}

func writeShownItem(shown shownItem, raw []byte, asJSON bool, stdout, stderr io.Writer) int {
	if asJSON {
		return encodeInboxJSON("show", shown, stdout, stderr)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err != nil {
		fmt.Fprintf(stderr, "inbox show: %s: %v\n", shown.Path, err)
		return 2
	}
	fmt.Fprintf(stdout, "%s: %s\npath: %s\n%s\n", shown.ID, statusLine(shown.Status, shown.Reason), shown.Path, pretty.String())
	return 0
}

func statusLine(status, reason string) string {
	if reason == "" {
		return status
	}
	return status + " (" + reason + ")"
}

func encodeInboxJSON(verb string, doc any, stdout, stderr io.Writer) int {
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(doc); err != nil {
		fmt.Fprintf(stderr, "inbox %s: encode: %v\n", verb, err)
		return 2
	}
	return 0
}
