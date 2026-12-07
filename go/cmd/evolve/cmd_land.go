package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
)

const (
	landUsage  = "usage: evolve land --branch B (--patch F | --salvage <leaf>) [--project-root P]"
	landPrefix = "evolve land: "
)

var landDevHub = resolveDevHub

type landArgs struct {
	branch, patch, salvage, projectRoot string
}

type landInput struct {
	patch, untracked string
}

func parseLandArgs(args []string) (landArgs, error) {
	var a landArgs
	operands, err := cmdutil.Flags().Values(map[string]*string{
		"--branch": &a.branch, "--patch": &a.patch, "--salvage": &a.salvage, "--project-root": &a.projectRoot,
	}).Parse(args)
	switch {
	case err != nil:
		return a, err
	case len(operands) > 0:
		return a, fmt.Errorf("unexpected argument %q", operands[0])
	case a.branch == "":
		return a, errors.New("--branch is required")
	case (a.patch == "") == (a.salvage == ""):
		return a, errors.New("name exactly one of --patch or --salvage")
	}
	return a, nil
}

func runLand(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	a, err := parseLandArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n%s\n", landPrefix, err, landUsage)
		return exitUsage
	}
	root, err := loopStopRoot(a.projectRoot, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", landPrefix, err)
		return exitIO
	}
	in, err := resolveLandInput(a, root)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", landPrefix, err)
		return exitIO
	}
	task := strings.ReplaceAll(a.branch, "/", "-")
	if rc := runWorktreeCreateDev(root, task, a.branch, stdout, stderr); rc != 0 {
		return rc
	}
	hub, err := landDevHub(root)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", landPrefix, err)
		return exitIO
	}
	return landInto(hub.taskDir(task), in, stdout, stderr)
}

func resolveLandInput(a landArgs, root string) (landInput, error) {
	if a.patch != "" {
		patch, err := regularFile(a.patch)
		if err != nil {
			return landInput{}, fmt.Errorf("patch %s: %w", a.patch, err)
		}
		return landInput{patch: patch}, nil
	}
	leaf, err := salvageLeafDir(a.salvage, root)
	if err != nil {
		return landInput{}, err
	}
	var in landInput
	if p, err := regularFile(filepath.Join(leaf, "uncommitted.patch")); err == nil {
		in.patch = p
	} else if !errors.Is(err, os.ErrNotExist) {
		return landInput{}, fmt.Errorf("salvage leaf %s: %w", a.salvage, err)
	}
	if p, err := regularFile(filepath.Join(leaf, "untracked.tgz")); err == nil {
		in.untracked = p
	} else if !errors.Is(err, os.ErrNotExist) {
		return landInput{}, fmt.Errorf("salvage leaf %s: %w", a.salvage, err)
	}
	if in == (landInput{}) {
		return landInput{}, fmt.Errorf("salvage leaf %s holds neither uncommitted.patch nor untracked.tgz", a.salvage)
	}
	return in, nil
}

func salvageLeafDir(leaf, root string) (string, error) {
	candidates := []string{leaf}
	if !strings.ContainsAny(leaf, `/\`) {
		candidates = append(candidates, filepath.Join(gc.OperatorSalvageDir(paths.EvolveDirOf(root)), leaf))
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return filepath.Abs(c)
		}
	}
	return "", fmt.Errorf("salvage leaf %s: no such directory (looked in %s)", leaf, strings.Join(candidates, ", "))
}

func regularFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	return filepath.Abs(path)
}

func landInto(dir string, in landInput, stdout, stderr io.Writer) int {
	rc := 0
	if in.patch != "" {
		rc = applyLandPatch(dir, in.patch, stderr)
		if rc == exitIO {
			return rc
		}
	}
	if in.untracked != "" {
		if err := extractUntracked(in.untracked, dir); err != nil {
			fmt.Fprintf(stderr, "%srestore untracked files into %s: %v\n", landPrefix, dir, err)
			return exitIO
		}
	}
	if rc != 0 {
		return rc
	}
	fmt.Fprintf(stdout, "land: landed uncommitted on origin/main in %s; nothing was committed or pushed\n", dir)
	fmt.Fprintf(stdout, "land: next: cd %s, review the diff, commit through the commit gate (/commit), then evolve ship --class manual\n", dir)
	return 0
}

func applyLandPatch(dir, patch string, stderr io.Writer) int {
	ctx := context.Background()
	wt := gitexec.Default(dir)
	if info, err := os.Stat(patch); err == nil && info.Size() == 0 {
		return 0
	}
	_, applyErr, code, err := wt.Capture(ctx, "apply", "--3way", patch)
	if err != nil {
		fmt.Fprintf(stderr, "%sgit apply --3way: %v\n", landPrefix, err)
		return exitIO
	}
	if code == 0 {
		return checkLandRebuildFidelity(ctx, wt, dir, patch, stderr)
	}
	conflicted, _, diffCode, err := wt.Capture(ctx, "diff", "--name-only", "--diff-filter=U")
	if err != nil || diffCode != 0 {
		fmt.Fprintf(stderr, "%sgit apply --3way rc=%d: %s\n", landPrefix, code, strings.TrimSpace(applyErr))
		return exitIO
	}
	if files := strings.Fields(conflicted); len(files) > 0 {
		fmt.Fprintf(stderr, "%srefused: the patch conflicts with origin/main in %s; resolve the conflict markers in %s\n", landPrefix, strings.Join(files, ", "), dir)
		return exitRefused
	}
	fmt.Fprintf(stderr, "%srefused: the patch does not apply to origin/main (worktree %s left for inspection): %s\n", landPrefix, dir, strings.TrimSpace(applyErr))
	return exitRefused
}

type landFileStat struct {
	added   string
	deleted string
}

func checkLandRebuildFidelity(ctx context.Context, wt gitexec.Git, dir, patch string, stderr io.Writer) int {
	patchBytes, err := os.ReadFile(patch)
	if err != nil {
		fmt.Fprintf(stderr, "%sread patch %s: %v\n", landPrefix, patch, err)
		return exitIO
	}
	patchStatOut, patchStatErr, code, err := wt.Capture(ctx, "-c", "core.quotepath=off", "apply", "--numstat", "-z", patch)
	if err != nil || code != 0 {
		fmt.Fprintf(stderr, "%sgit apply --numstat rc=%d: %v %s\n", landPrefix, code, err, strings.TrimSpace(patchStatErr))
		return exitIO
	}
	diffStatOut, diffStatErr, code, err := wt.Capture(ctx, "-c", "core.quotepath=off", "diff-index", "--numstat", "-z", "-M", "HEAD")
	if err != nil || code != 0 {
		fmt.Fprintf(stderr, "%sgit diff-index --numstat rc=%d: %v %s\n", landPrefix, code, err, strings.TrimSpace(diffStatErr))
		return exitIO
	}
	diffText, diffTextErr, code, err := wt.Capture(ctx, "-c", "core.quotepath=off", "diff-index", "-p", "-M", "--no-color", "--no-ext-diff", "HEAD")
	if err != nil || code != 0 {
		fmt.Fprintf(stderr, "%sgit diff-index HEAD rc=%d: %v %s\n", landPrefix, code, err, strings.TrimSpace(diffTextErr))
		return exitIO
	}
	mismatched := landDiffMismatches(
		parseNumstatZ(patchStatOut),
		parseDiffHunkBodies(string(patchBytes)),
		parseNumstatZ(diffStatOut),
		parseDiffHunkBodies(diffText),
	)
	if len(mismatched) == 0 {
		return 0
	}
	fmt.Fprintf(stderr, "%srefused: the rebuilt diff differs from the patch in %s (worktree %s left for inspection)\n", landPrefix, strings.Join(mismatched, ", "), dir)
	return exitRefused
}

func landDiffMismatches(wantStats map[string]landFileStat, wantBodies map[string][]string, gotStats map[string]landFileStat, gotBodies map[string][]string) []string {
	seen := make(map[string]struct{}, len(wantStats)+len(gotStats)+len(wantBodies)+len(gotBodies))
	for k := range wantStats {
		seen[k] = struct{}{}
	}
	for k := range gotStats {
		seen[k] = struct{}{}
	}
	for k := range wantBodies {
		seen[k] = struct{}{}
	}
	for k := range gotBodies {
		seen[k] = struct{}{}
	}
	paths := make([]string, 0, len(seen))
	for k := range seen {
		paths = append(paths, k)
	}
	slices.Sort(paths)
	var mismatched []string
	for _, p := range paths {
		ws, wok := wantStats[p]
		gs, gok := gotStats[p]
		if wok != gok || ws != gs || !slices.Equal(wantBodies[p], gotBodies[p]) {
			mismatched = append(mismatched, p)
		}
	}
	return mismatched
}

func parseNumstatZ(out string) map[string]landFileStat {
	stats := make(map[string]landFileStat)
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); i++ {
		rec := parts[i]
		if rec == "" {
			continue
		}
		fields := strings.SplitN(rec, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		path := fields[2]
		if path == "" && i+2 < len(parts) {
			path = parts[i+2]
			i += 2
		}
		stats[path] = landFileStat{added: fields[0], deleted: fields[1]}
	}
	return stats
}

type hunkBodyParser struct {
	bodies     map[string][]string
	oldPath    string
	newPath    string
	curPath    string
	oldRem     int
	newRem     int
	inHunk     bool
	prevChange bool
}

func parseDiffHunkBodies(diffText string) map[string][]string {
	p := hunkBodyParser{bodies: make(map[string][]string)}
	for _, line := range strings.Split(diffText, "\n") {
		if p.inHunk && p.consumeHunkLine(line) {
			continue
		}
		p.consumeHeaderLine(line)
	}
	return p.bodies
}

func (p *hunkBodyParser) consumeHunkLine(line string) bool {
	if p.oldRem <= 0 && p.newRem <= 0 {
		if p.prevChange && line == `\ No newline at end of file` {
			p.bodies[p.curPath] = append(p.bodies[p.curPath], line)
			p.prevChange = false
			p.inHunk = false
			return true
		}
		p.inHunk = false
		return false
	}
	switch {
	case strings.HasPrefix(line, "+"):
		p.bodies[p.curPath] = append(p.bodies[p.curPath], line)
		p.newRem--
		p.prevChange = true
	case strings.HasPrefix(line, "-"):
		p.bodies[p.curPath] = append(p.bodies[p.curPath], line)
		p.oldRem--
		p.prevChange = true
	case strings.HasPrefix(line, `\ No newline at end of file`):
		if p.prevChange {
			p.bodies[p.curPath] = append(p.bodies[p.curPath], line)
		}
		p.prevChange = false
	default:
		p.oldRem--
		p.newRem--
		p.prevChange = false
	}
	return true
}

func (p *hunkBodyParser) consumeHeaderLine(line string) {
	switch {
	case strings.HasPrefix(line, "diff --git "):
		p.oldPath, p.newPath, p.curPath = "", "", ""
		p.prevChange = false
	case strings.HasPrefix(line, "rename from "):
		p.oldPath = strings.TrimPrefix(line, "rename from ")
	case strings.HasPrefix(line, "rename to "):
		p.newPath = strings.TrimPrefix(line, "rename to ")
	case strings.HasPrefix(line, "--- "):
		p.oldPath = parseDiffHeaderPath(strings.TrimPrefix(line, "--- "), "a/")
	case strings.HasPrefix(line, "+++ "):
		p.newPath = parseDiffHeaderPath(strings.TrimPrefix(line, "+++ "), "b/")
	case strings.HasPrefix(line, "@@ "):
		oc, nc, ok := parseHunkHeaderCounts(line)
		if !ok {
			return
		}
		p.curPath = p.newPath
		if p.curPath == "" {
			p.curPath = p.oldPath
		}
		p.oldRem, p.newRem = oc, nc
		p.inHunk = true
		p.prevChange = false
	}
}

func parseDiffHeaderPath(rest, prefix string) string {
	if rest == "/dev/null" {
		return ""
	}
	if strings.HasPrefix(rest, `"`) {
		if u, err := strconv.Unquote(rest); err == nil {
			rest = u
		}
	}
	return strings.TrimPrefix(rest, prefix)
}

func parseHunkHeaderCounts(line string) (oldCount, newCount int, ok bool) {
	rest := strings.TrimPrefix(line, "@@ ")
	end := strings.Index(rest, " @@")
	if end < 0 {
		return 0, 0, false
	}
	fields := strings.Fields(rest[:end])
	if len(fields) < 2 {
		return 0, 0, false
	}
	oc, ok1 := parseHunkRangeCount(strings.TrimPrefix(fields[0], "-"))
	nc, ok2 := parseHunkRangeCount(strings.TrimPrefix(fields[1], "+"))
	return oc, nc, ok1 && ok2
}

func parseHunkRangeCount(spec string) (int, bool) {
	if _, after, hasComma := strings.Cut(spec, ","); hasComma {
		n, err := strconv.Atoi(after)
		return n, err == nil
	}
	_, err := strconv.Atoi(spec)
	return 1, err == nil
}

func extractUntracked(archive, dir string) (err error) {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := restoreEntry(tr, hdr, dir); err != nil {
			return fmt.Errorf("%s: %w", hdr.Name, err)
		}
	}
}

func restoreEntry(r io.Reader, hdr *tar.Header, dir string) error {
	name := filepath.FromSlash(hdr.Name)
	if !filepath.IsLocal(name) {
		return errors.New("entry escapes the worktree")
	}
	dest := filepath.Join(dir, name)
	switch hdr.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(dest, 0o755)
	case tar.TypeReg:
	default:
		return fmt.Errorf("unsupported entry type %q; restore it by hand", hdr.Typeflag)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, hdr.FileInfo().Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	return errors.Join(err, out.Close())
}

func init() {
	registerVerb(subcommand{Name: "land", Summary: "Land a patch or a salvage on a dev worktree; never commits or pushes", Group: "ship", Run: runLand})
}
