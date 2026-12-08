package policy

const (
	defaultCheckinStallMinAgeMinutes   = 120
	defaultCheckinStallMinLiveLanes    = 4
	defaultCheckinMinShipsPerHour      = 0.25
	defaultCheckinAbnormalMinCycles    = 3
	defaultCheckinAbnormalMinEvents    = 15
	defaultCheckinStallLines           = 3
	defaultCheckinLoadSustainedMinutes = 15
	defaultCheckinStallWindowMinutes   = 60
	defaultCheckinLoadPerCoreLimit     = 3.5
	defaultCheckinDroughtMinutes       = 90
	defaultCheckinWindowMinutes        = 120
)

type WaveCheckinPolicy struct {
	StallMinAgeMinutes   int     `json:"stall_min_age_minutes,omitempty"`
	StallMinLiveLanes    int     `json:"stall_min_live_lanes,omitempty"`
	MinShipsPerHour      float64 `json:"min_ships_per_hour,omitempty"`
	AbnormalMinCycles    int     `json:"abnormal_min_cycles,omitempty"`
	AbnormalMinEvents    int     `json:"abnormal_min_events,omitempty"`
	StallLines           int     `json:"stall_lines,omitempty"`
	StallWindowMinutes   int     `json:"stall_window_minutes,omitempty"`
	LoadPerCoreLimit     float64 `json:"load_per_core_limit,omitempty"`
	LoadSustainedMinutes int     `json:"load_sustained_minutes,omitempty"`
	DroughtMinutes       int     `json:"drought_minutes,omitempty"`
	WindowMinutes        int     `json:"window_minutes,omitempty"`
}

type WaveCheckinConfig struct {
	StallMinAgeMinutes   int
	StallMinLiveLanes    int
	MinShipsPerHour      float64
	AbnormalMinCycles    int
	AbnormalMinEvents    int
	StallLines           int
	StallWindowMinutes   int
	LoadSustainedMinutes int
	LoadPerCoreLimit     float64
	DiskFloorBytes       uint64
	DroughtMinutes       int
	WindowMinutes        int
}

func (p Policy) WaveCheckinSettings() WaveCheckinConfig {
	var block WaveCheckinPolicy
	if p.Wave != nil && p.Wave.Checkin != nil {
		block = *p.Wave.Checkin
	}
	diskRes, _ := p.GCDiskFloor(nil)
	return WaveCheckinConfig{
		StallMinAgeMinutes:   positiveOr(block.StallMinAgeMinutes, defaultCheckinStallMinAgeMinutes),
		StallMinLiveLanes:    positiveOr(block.StallMinLiveLanes, defaultCheckinStallMinLiveLanes),
		MinShipsPerHour:      positiveFloatOr(block.MinShipsPerHour, defaultCheckinMinShipsPerHour),
		AbnormalMinCycles:    positiveOr(block.AbnormalMinCycles, defaultCheckinAbnormalMinCycles),
		AbnormalMinEvents:    positiveOr(block.AbnormalMinEvents, defaultCheckinAbnormalMinEvents),
		StallLines:           positiveOr(block.StallLines, defaultCheckinStallLines),
		LoadSustainedMinutes: positiveOr(block.LoadSustainedMinutes, defaultCheckinLoadSustainedMinutes),
		StallWindowMinutes:   positiveOr(block.StallWindowMinutes, defaultCheckinStallWindowMinutes),
		LoadPerCoreLimit:     positiveFloatOr(block.LoadPerCoreLimit, defaultCheckinLoadPerCoreLimit),
		DiskFloorBytes:       diskRes.FloorBytes,
		DroughtMinutes:       positiveOr(block.DroughtMinutes, defaultCheckinDroughtMinutes),
		WindowMinutes:        positiveOr(block.WindowMinutes, defaultCheckinWindowMinutes),
	}
}

func positiveFloatOr(v, fallback float64) float64 {
	if v > 0 {
		return v
	}
	return fallback
}
