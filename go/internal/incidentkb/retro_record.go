package incidentkb

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const RetroSchema = "incident-retro/1"

var retroSchemaRE = regexp.MustCompile(`(?m)^schema:\s*` + regexp.QuoteMeta(RetroSchema) + `\s*$`)

type RetroSpan struct {
	From string
	To   string
}

type RetroTrigger struct {
	Kind string
	Step string
	Ev   string
}

type RetroCounts struct {
	Events   int
	Mapped   int
	Excluded int
	Unmapped int
}

type Retro struct {
	Schema  string
	ID      string
	Title   string
	Wave    int
	Window  RetroSpan
	Trigger RetroTrigger
	Status  string
	Records []string
	Scope   RetroCounts
	Causes  []RetroCause
}

func ParseRetro(doc []byte) (Retro, error) {
	m, _, err := parseFrontmatterMap(doc)
	if err != nil {
		return Retro{}, err
	}
	return decodeRetro(m)
}

func CheckRetroBytes(id string, raw []byte) []string {
	r, err := ParseRetro(raw)
	if err != nil {
		return []string{err.Error()}
	}
	return validateRetro(r, id)
}

func isRetroDoc(raw []byte) bool {
	front, _, ok, err := splitFrontmatter(raw)
	return ok && err == nil && retroSchemaRE.MatchString(front)
}

func decodeRetro(m map[string]any) (Retro, error) {
	var r Retro
	var err error
	for k, v := range m {
		switch k {
		case "schema":
			r.Schema, err = asString(k, v)
		case "id":
			r.ID, err = asString(k, v)
		case "title":
			r.Title, err = asString(k, v)
		case "status":
			r.Status, err = asString(k, v)
		case "wave":
			r.Wave, err = asInt(k, v)
		case "records":
			r.Records, err = asStringSlice(k, v)
		case "window":
			r.Window, err = decodeRetroSpan(v)
		case "trigger":
			r.Trigger, err = decodeRetroTrigger(v)
		case "scope":
			r.Scope, err = decodeRetroCounts(v)
		case "causes":
			r.Causes, err = decodeRetroCauses(v)
		}
		if err != nil {
			return Retro{}, err
		}
	}
	return r, nil
}

func stringFields(ctx string, v any) (map[string]string, error) {
	m, err := asMap(ctx, v)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(m))
	for k, fv := range m {
		s, err := asString(ctx+"."+k, fv)
		if err != nil {
			return nil, err
		}
		out[k] = s
	}
	return out, nil
}

func decodeRetroSpan(v any) (RetroSpan, error) {
	f, err := stringFields("window", v)
	return RetroSpan{From: f["from"], To: f["to"]}, err
}

func decodeRetroTrigger(v any) (RetroTrigger, error) {
	f, err := stringFields("trigger", v)
	return RetroTrigger{Kind: f["kind"], Step: f["step"], Ev: f["ev"]}, err
}

func decodeRetroCounts(v any) (RetroCounts, error) {
	f, err := stringFields("scope", v)
	if err != nil {
		return RetroCounts{}, err
	}
	var c RetroCounts
	for key, dst := range map[string]*int{"events": &c.Events, "mapped": &c.Mapped, "excluded": &c.Excluded, "unmapped": &c.Unmapped} {
		if f[key] == "" {
			continue
		}
		n, err := strconv.Atoi(f[key])
		if err != nil {
			return RetroCounts{}, fmt.Errorf("frontmatter: scope.%s: invalid integer %q", key, f[key])
		}
		*dst = n
	}
	return c, nil
}

func validateRetro(r Retro, id string) []string {
	var problems []string
	if r.Schema != RetroSchema {
		problems = append(problems, fmt.Sprintf("invalid schema %q, want %q", r.Schema, RetroSchema))
	}
	if !ValidID(r.ID) {
		problems = append(problems, fmt.Sprintf("invalid id %q (want yyyy-mm-dd-slug)", r.ID))
	} else if r.ID != id {
		problems = append(problems, fmt.Sprintf("id %q does not match filename %q", r.ID, id))
	}
	if strings.TrimSpace(r.Title) == "" {
		problems = append(problems, "missing title")
	}
	if !slices.Contains(RetroStates, r.Status) {
		problems = append(problems, fmt.Sprintf("invalid status %q", r.Status))
	}
	if !slices.Contains(retroTriggerKinds, r.Trigger.Kind) {
		problems = append(problems, fmt.Sprintf("invalid trigger kind %q (want one of %s)", r.Trigger.Kind, strings.Join(retroTriggerKinds, ", ")))
	}
	if c := r.Scope; c.Events != c.Mapped+c.Excluded+c.Unmapped {
		problems = append(problems, fmt.Sprintf("scope events %d differ from mapped+excluded+unmapped %d", c.Events, c.Mapped+c.Excluded+c.Unmapped))
	}
	from, errFrom := time.Parse(time.RFC3339, r.Window.From)
	to, errTo := time.Parse(time.RFC3339, r.Window.To)
	if errFrom != nil || errTo != nil || to.Before(from) {
		problems = append(problems, fmt.Sprintf("invalid window %q to %q (want UTC times, from not after to)", r.Window.From, r.Window.To))
	}
	problems = append(problems, validateRetroCauses(r.Causes)...)
	return problems
}
