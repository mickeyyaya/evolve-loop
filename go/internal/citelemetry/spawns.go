package citelemetry

import (
	"errors"
	"slices"
	"strings"
)

const (
	spawnsFile = "spawns.ndjson"
	toolGit    = "git"
	toolGo     = "go"
)

var errNoSpawnPackage = errors.New("spawn line has no package")

type SpawnCounts struct {
	Git int `json:"git"`
	Go  int `json:"go"`
}

type spawnRecord struct {
	Package string `json:"package"`
	Tool    string `json:"tool"`
}

func decodeSpawns(data []byte) ([]spawnRecord, error) {
	return decodeChecked(data, func(r spawnRecord) error {
		if r.Package == "" {
			return errNoSpawnPackage
		}
		return nil
	})
}

func countSpawns(records []spawnRecord) map[string]*SpawnCounts {
	counts := map[string]*SpawnCounts{}
	for _, r := range records {
		c := counts[r.Package]
		if c == nil {
			c = &SpawnCounts{}
			counts[r.Package] = c
		}
		switch r.Tool {
		case toolGit:
			c.Git++
		case toolGo:
			c.Go++
		}
	}
	return counts
}

func spawnPackages(records []spawnRecord) []PackageRusage {
	named := make([]PackageRusage, len(records))
	for i, r := range records {
		named[i].Package = r.Package
	}
	return named
}

type packageSpawns struct {
	counts map[string]*SpawnCounts
	prefix string
}

func spawnsByPackage(bound artifacts, records []PackageRusage, runs []*packageRun) (packageSpawns, error) {
	if !bound.hasSpawns {
		return packageSpawns{}, nil
	}
	decoded, err := decodeSpawns(bound.spawns)
	if err != nil {
		return packageSpawns{}, err
	}
	named := append(slices.Clone(records), spawnPackages(decoded)...)
	return packageSpawns{counts: countSpawns(decoded), prefix: modulePrefix(named, runs)}, nil
}

func (s packageSpawns) of(p *packageRun) *SpawnCounts {
	if s.counts == nil || p.shard != "" {
		return nil
	}
	if c, ok := s.counts[strings.TrimPrefix(p.name, s.prefix+packagePathSeparator)]; ok {
		return c
	}
	return &SpawnCounts{}
}
