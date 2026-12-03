package policy

const (
	defaultIncidentEvidenceBudgetBytes     = 256 * 1024
	defaultIncidentEvidenceSourceCapBytes  = 64 * 1024
	defaultIncidentEvidenceArchiveCapBytes = 64 * 1024 * 1024
)

type IncidentPolicy struct {
	Evidence *IncidentEvidencePolicy `json:"evidence,omitempty"`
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
