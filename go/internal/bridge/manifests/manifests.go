// Package manifests embeds the bridge driver manifests and reads the driver table (names, binaries, interactive drivers) from them. It imports nothing of the repository, so llmroute and bridge share one source.
package manifests

import (
	"embed"
	"encoding/json"
	"io/fs"
	"strings"
)

//go:embed *.json
var FS embed.FS

const TmuxSuffix = "-tmux"

type header struct {
	Binary string `json:"binary"`
	Base   string `json:"base"`
}

func readHeader(name string) header {
	var h header
	if data, err := FS.ReadFile(name + ".json"); err == nil {
		_ = json.Unmarshal(data, &h)
	}
	return h
}

func Binaries() map[string]string {
	entries, _ := fs.ReadDir(FS, ".")
	out := make(map[string]string, len(entries))
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".json")
		h := readHeader(name)
		if h.Binary == "" && h.Base != "" {
			h.Binary = readHeader(h.Base).Binary
		}
		out[name] = h.Binary
	}
	return out
}

func InteractiveDrivers() map[string]string {
	out := map[string]string{}
	for name := range Binaries() {
		if family, ok := strings.CutSuffix(name, TmuxSuffix); ok {
			out[family] = name
		}
	}
	return out
}
