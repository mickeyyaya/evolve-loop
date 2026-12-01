package policy

type FailureDispositionPolicy struct {
	Stage     string `json:"stage,omitempty"`
	Threshold int    `json:"threshold,omitempty"`
}

type FailureDispositionConfig struct {
	Stage     string
	Threshold int
}

func (c FailureDispositionConfig) Enforce() bool { return c.Stage == "enforce" }

func (p Policy) FailureDispositionConfig() FailureDispositionConfig {
	c := FailureDispositionConfig{
		Stage:     p.ChronicleConfig().Escalation,
		Threshold: 2,
	}
	if p.FailureDisposition == nil {
		return c
	}
	if p.FailureDisposition.Stage != "" {
		c.Stage = p.FailureDisposition.Stage
	}
	if p.FailureDisposition.Threshold > 0 {
		c.Threshold = p.FailureDisposition.Threshold
	}
	return c
}
