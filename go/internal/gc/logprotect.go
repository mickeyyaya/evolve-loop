package gc

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/channel"
)

const (
	subscriptionsDir = "events/subs"
	pelSuffix        = ".pel.json"
	cursorSuffix     = ".cursor"
	configSuffix     = ".json"
)

type subscriptionConfig struct {
	Channels []string `json:"channels"`
	Group    bool     `json:"group"`
	Paused   bool     `json:"paused"`
}

type pelFile struct {
	Entries []struct {
		Channel string `json:"channel"`
		Cursor  int64  `json:"cursor"`
	} `json:"entries"`
}

type holdSet struct {
	floors map[string]int64
	whole  map[string]bool
	all    bool
}

func (h holdSet) lower(channelName string, cursor int64) {
	if floor, ok := h.floors[channelName]; !ok || cursor < floor {
		h.floors[channelName] = cursor
	}
}

func readJSON(path string, into any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

func loadHolds(evolveDir string, warn func(string)) holdSet {
	h := holdSet{floors: map[string]int64{}, whole: map[string]bool{}}
	dir := filepath.Join(evolveDir, filepath.FromSlash(subscriptionsDir))
	configs, _ := filepath.Glob(filepath.Join(dir, "*"+configSuffix))
	sort.Strings(configs)
	for _, path := range configs {
		if strings.HasSuffix(path, pelSuffix) {
			continue
		}
		h.addSubscription(strings.TrimSuffix(path, configSuffix), path, warn)
	}
	return h
}

func (h *holdSet) addSubscription(stem, configPath string, warn func(string)) {
	var cfg subscriptionConfig
	if err := readJSON(configPath, &cfg); err != nil {
		warn("gc: keeping every event channel: " + filepath.Base(configPath) + " is unreadable: " + err.Error())
		h.all = true
		return
	}
	if cfg.Paused {
		return
	}
	cursors := map[string]int64{}
	if err := readJSON(stem+cursorSuffix, &cursors); err != nil {
		warn("gc: keeping the channels of " + filepath.Base(stem+cursorSuffix) + ": the cursor file is unreadable: " + err.Error())
		h.keepWhole(cfg.Channels)
		return
	}
	var pel pelFile
	if cfg.Group {
		if err := readJSON(stem+pelSuffix, &pel); err != nil {
			warn("gc: keeping the channels of " + filepath.Base(stem+pelSuffix) + ": the PEL file is unreadable: " + err.Error())
			h.keepWhole(cfg.Channels)
			return
		}
	}
	for _, name := range cfg.Channels {
		h.lower(name, cursors[name])
	}
	for _, e := range pel.Entries {
		h.lower(e.Channel, e.Cursor)
	}
}

func (h holdSet) keepWhole(channels []string) {
	for _, name := range channels {
		h.whole[name] = true
	}
}

func (h holdSet) pinned(channelName string, entries []logEntry) map[string]bool {
	out := map[string]bool{}
	floor, held := h.floors[channelName]
	for _, e := range entries {
		out[e.path] = h.all || h.whole[channelName]
	}
	if !held {
		return out
	}
	keepFrom, found := int64(-1), false
	for _, e := range entries {
		if base, ok := channel.SegmentBase(filepath.Base(e.path)); ok && base <= floor && base > keepFrom {
			keepFrom, found = base, true
		}
	}
	for _, e := range entries {
		base, ok := channel.SegmentBase(filepath.Base(e.path))
		if ok && (!found || base >= keepFrom) {
			out[e.path] = true
		}
	}
	return out
}
