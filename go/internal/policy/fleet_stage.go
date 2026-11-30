package policy

type Stage string

const (
	StageShadow  Stage = "shadow"
	StageEnforce Stage = "enforce"
)

func (s Stage) valid() bool {
	return s == StageShadow || s == StageEnforce
}
