package integration

import "strings"

type outputLine struct {
	start int
	text  string
}

func isFailureLine(line string) bool {
	return strings.HasPrefix(line, "FAIL") ||
		strings.Contains(line, "--- FAIL") ||
		strings.Contains(line, "panic:") ||
		strings.Contains(line, "make: ***") ||
		strings.Contains(line, "timed out")
}

func FailureLines(s string) string {
	var b strings.Builder
	for _, l := range failureLines(s) {
		b.WriteString(l.text)
	}
	return b.String()
}

func failureLines(s string) []outputLine {
	var found []outputLine
	inFailBlock := false
	for start := 0; start < len(s); {
		end := strings.IndexByte(s[start:], '\n')
		next := len(s)
		if end >= 0 {
			next = start + end + 1
		}
		line := strings.TrimSuffix(s[start:next], "\n")
		trimmed := strings.TrimLeft(line, " \t")
		indented := len(trimmed) < len(line)
		switch {
		case strings.Contains(line, "--- FAIL"):
			inFailBlock = true
			found = append(found, outputLine{start: start, text: line + "\n"})
		case inFailBlock && indented && !strings.HasPrefix(trimmed, "--- PASS:") && !strings.HasPrefix(trimmed, "--- SKIP:"):
			found = append(found, outputLine{start: start, text: line + "\n"})
		case isFailureLine(line):
			inFailBlock = false
			found = append(found, outputLine{start: start, text: line + "\n"})
		default:
			inFailBlock = false
		}
		start = next
	}
	return found
}

func headBefore(lines []outputLine, limit int) (string, int) {
	var b strings.Builder
	for _, l := range lines {
		if l.start >= limit {
			break
		}
		b.WriteString(l.text)
	}
	return b.String(), b.Len()
}

func keepOutput(s string) string {
	if len(s) <= tierOutputLimit {
		return s
	}
	lines := failureLines(s)
	tailStart := len(s) - tierOutputLimit
	for {
		_, size := headBefore(lines, tailStart)
		next := len(s) - max(tierOutputLimit-size, 0)
		if next == tailStart {
			break
		}
		tailStart = next
	}
	head, _ := headBefore(lines, tailStart)
	if len(head) >= tierOutputLimit {
		return head[:tierOutputLimit]
	}
	return head + s[tailStart:]
}
