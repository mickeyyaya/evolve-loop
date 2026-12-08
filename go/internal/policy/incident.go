package policy

const (
	defaultIncidentEvidenceBudgetBytes     = 256 * 1024
	defaultIncidentEvidenceSourceCapBytes  = 64 * 1024
	defaultIncidentEvidenceArchiveCapBytes = 64 * 1024 * 1024

	defaultIncidentRetroRepeatRecords      = 2
	defaultIncidentRetroShareTrigger       = 0.20
	defaultIncidentRetroEffectivenessWaves = 3
	defaultIncidentRetroRetryRatioBudget   = 0.10

	IncidentRestartModeShadow  = "shadow"
	IncidentRestartModeEnforce = "enforce"
)

type IncidentPolicy struct {
	Evidence *IncidentEvidencePolicy `json:"evidence,omitempty"`
	Retro    *IncidentRetroPolicy    `json:"retro,omitempty"`
	Restart  *IncidentRestartPolicy  `json:"restart,omitempty"`
}

type IncidentRestartPolicy struct {
	Mode string `json:"mode,omitempty"`
}

type IncidentRetroPolicy struct {
	RepeatRecords      int     `json:"repeat_records,omitempty"`
	ShareTrigger       float64 `json:"share_trigger,omitempty"`
	EffectivenessWaves int     `json:"effectiveness_waves,omitempty"`
	RetryRatioBudget   float64 `json:"retry_ratio_budget,omitempty"`
}

type IncidentEvidencePolicy struct {
	BudgetBytes     int `json:"budget_bytes,omitempty"`
	SourceCapBytes  int `json:"source_cap_bytes,omitempty"`
	ArchiveCapBytes int `json:"archive_cap_bytes,omitempty"`
}

func (p Policy) IncidentEvidenceBudgetBytes() int {
	if p.Incident == nil || p.Incident.Evidence == nil || p.Incident.Evidence.BudgetBytes <= 0 {
		return defaultIncidentEvidenceBudgetBytes
	}
	return p.Incident.Evidence.BudgetBytes
}

func (p Policy) IncidentEvidenceSourceCapBytes() int {
	if p.Incident == nil || p.Incident.Evidence == nil || p.Incident.Evidence.SourceCapBytes <= 0 {
		return defaultIncidentEvidenceSourceCapBytes
	}
	return p.Incident.Evidence.SourceCapBytes
}

func (p Policy) IncidentEvidenceArchiveCapBytes() int {
	if p.Incident == nil || p.Incident.Evidence == nil || p.Incident.Evidence.ArchiveCapBytes <= 0 {
		return defaultIncidentEvidenceArchiveCapBytes
	}
	return p.Incident.Evidence.ArchiveCapBytes
}

func (p Policy) IncidentRetroRepeatRecords() int {
	if p.Incident == nil || p.Incident.Retro == nil || p.Incident.Retro.RepeatRecords <= 0 {
		return defaultIncidentRetroRepeatRecords
	}
	return p.Incident.Retro.RepeatRecords
}

func (p Policy) IncidentRetroShareTrigger() float64 {
	if p.Incident == nil || p.Incident.Retro == nil || p.Incident.Retro.ShareTrigger <= 0 {
		return defaultIncidentRetroShareTrigger
	}
	return p.Incident.Retro.ShareTrigger
}

func (p Policy) IncidentRetroEffectivenessWaves() int {
	if p.Incident == nil || p.Incident.Retro == nil || p.Incident.Retro.EffectivenessWaves <= 0 {
		return defaultIncidentRetroEffectivenessWaves
	}
	return p.Incident.Retro.EffectivenessWaves
}

func (p Policy) IncidentRetroRetryRatioBudget() float64 {
	if p.Incident == nil || p.Incident.Retro == nil || p.Incident.Retro.RetryRatioBudget <= 0 {
		return defaultIncidentRetroRetryRatioBudget
	}
	return p.Incident.Retro.RetryRatioBudget
}

func (p Policy) IncidentRestartMode() string {
	if p.Incident == nil || p.Incident.Restart == nil || p.Incident.Restart.Mode != IncidentRestartModeEnforce {
		return IncidentRestartModeShadow
	}
	return IncidentRestartModeEnforce
}
