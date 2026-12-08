package gcpolicy

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	LogCategoryDispatch = "dispatch"
	LogCategoryLoop     = "loop"
	LogCategoryConsole  = "console"
	LogsDir             = "logs"
	LogsCurrentLink     = "current"
	LoopLogName         = "loop.log"
	LogWriterPIDSuffix  = ".writer-pid"
	LegacyLogRunSuffix  = "-legacy"

	logRunIDLayout          = "20060102T150405Z"
	pollutedArchiveInfix    = ".polluted-"
	pollutedArchiveLayout   = "20060102T150405.000000000"
	bytesPerMB              = int64(1) << 20
	defaultDispatchCapMB    = 512
	defaultLoopCapMB        = 2048
	defaultConsoleCapMB     = 1024
	ShipRepoContractScanLog = "ship-repocontract-scan.log"
	IntegrationTierLog      = "integration-tier.log"
)

var (
	logRunIDShape = layoutShape(logRunIDLayout)
	LogRunDirGlob = logRunIDShape + "*"
	logRunIDRe    = regexp.MustCompile("^" + logRunIDShape + "$")
)

func layoutShape(layout string) string {
	digit := string([]byte{'[', '0', '-', '9', ']'})
	var b strings.Builder
	for _, r := range layout {
		if r >= '0' && r <= '9' {
			b.WriteString(digit)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var pollutedArchiveRe = regexp.MustCompile(`^cycle-\d+\.polluted-\d{8}T\d{6}\.\d{9}$`)

type LogRetention struct {
	TTLDays    int `json:"ttl_days,omitempty"`
	MaxTotalMB int `json:"max_total_mb,omitempty"`
}

type LogsPolicy struct {
	Dispatch LogRetention `json:"dispatch,omitempty"`
	Loop     LogRetention `json:"loop,omitempty"`
	Console  LogRetention `json:"console,omitempty"`
}

type LogHome struct {
	Dir   string
	Glob  string
	IsDir bool
}

type LogCategory struct {
	Name          string
	Homes         []LogHome
	TTLDays       int
	MaxTotalBytes int64
	Pin           PinRule
	RulePrefix    string
}

func (p Policy) LogCatalog() []LogCategory {
	ttl := p.WithDefaults().LogsTTLDays
	return []LogCategory{
		resolveCategory(LogCategoryDispatch, p.Logs.Dispatch, ttl, defaultDispatchCapMB,
			LogHome{Dir: "dispatch-logs", Glob: "*.log"}),
		resolveCategory(LogCategoryLoop, p.Logs.Loop, ttl, defaultLoopCapMB,
			LogHome{Dir: LogsDir, Glob: LogRunDirGlob, IsDir: true}),
		resolveCategory(LogCategoryConsole, p.Logs.Console, ttl, defaultConsoleCapMB,
			LogHome{Dir: ".", Glob: "loop-*.log"}, LogHome{Dir: ".", Glob: "wave*.log"}, LogHome{Dir: LogsDir, Glob: "batch-*.log"}),
	}
}

func resolveCategory(name string, r LogRetention, defaultTTL, defaultCapMB int, homes ...LogHome) LogCategory {
	ttl, capMB := defaultTTL, defaultCapMB
	if r.TTLDays > 0 {
		ttl = r.TTLDays
	}
	if r.MaxTotalMB > 0 {
		capMB = r.MaxTotalMB
	}
	return LogCategory{Name: name, Homes: homes, TTLDays: ttl, MaxTotalBytes: int64(capMB) * bytesPerMB}
}

func ToolOutputFiles() []string {
	return []string{ShipRepoContractScanLog, IntegrationTierLog}
}

func LogRunDir(evolveDir, runID string) string {
	return filepath.Join(evolveDir, LogsDir, runID)
}

func LoopLogPath(evolveDir, runID string) string {
	return filepath.Join(LogRunDir(evolveDir, runID), LoopLogName)
}

func LogRunIDOfLoopLog(loopLogPath string) (string, bool) {
	if filepath.Base(loopLogPath) != LoopLogName {
		return "", false
	}
	runDir := filepath.Dir(loopLogPath)
	id := filepath.Base(runDir)
	if !IsLogRunID(id) || filepath.Base(filepath.Dir(runDir)) != LogsDir {
		return "", false
	}
	return id, true
}

func LegacyLogRunDir(evolveDir, runID string) string {
	return LogRunDir(evolveDir, runID+LegacyLogRunSuffix)
}

func LogRunID(at time.Time) string { return at.UTC().Format(logRunIDLayout) }

func ParseLogRunID(id string) (time.Time, bool) {
	at, err := time.Parse(logRunIDLayout, id)
	return at, err == nil
}

func IsLogRunDir(name string) bool {
	ok, err := filepath.Match(LogRunDirGlob, name)
	return err == nil && ok
}

func PollutedArchiveName(at time.Time) string {
	return pollutedArchiveInfix + at.UTC().Format(pollutedArchiveLayout)
}

func IsPollutedArchive(name string) bool { return pollutedArchiveRe.MatchString(name) }

func IsLogRunID(name string) bool { return logRunIDRe.MatchString(name) }
