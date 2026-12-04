package signalcenter

import (
	"sort"
	"strings"
)

type FieldOverflow struct {
	Module Module
	Code   Code
	Keys   []string
}

func DeclaredFieldKeys(doc string) []string {
	seen := map[string]bool{}
	pos := 0
	for pos < len(doc) {
		rel := strings.Index(doc[pos:], "fields.")
		if rel < 0 {
			break
		}
		idx := pos + rel
		if idx > 0 && isIdentByte(doc[idx-1]) {
			pos = idx + len("fields.")
			continue
		}
		key, next := readFieldKey(doc, idx+len("fields."))
		if key == "" {
			pos = idx + len("fields.")
			continue
		}
		seen[key] = true
		consumeFieldList(doc, next, seen)
		pos = next
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func FieldOverflows(docs map[Module][]CodeDoc) []FieldOverflow {
	var out []FieldOverflow
	for m, list := range docs {
		for _, cd := range list {
			keys := DeclaredFieldKeys(cd.Doc)
			if len(keys) > MaxFields {
				out = append(out, FieldOverflow{Module: m, Code: cd.Code, Keys: keys})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func consumeFieldList(doc string, i int, seen map[string]bool) {
	for {
		i = skipSpaces(doc, i)
		if i < len(doc) && doc[i] == '(' {
			i = skipSpaces(doc, skipParens(doc, i))
		}
		if i < len(doc) && doc[i] == '=' {
			i = skipAssignValue(doc, i+1)
		}
		next, ok := consumeListSep(doc, i)
		if !ok {
			return
		}
		if strings.HasPrefix(doc[next:], "fields.") {
			return
		}
		key, after := readFieldKey(doc, next)
		if key == "" {
			return
		}
		seen[key] = true
		i = after
	}
}

func consumeListSep(doc string, i int) (int, bool) {
	if i < len(doc) && doc[i] == ',' {
		j := skipSpaces(doc, i+1)
		if k, ok := consumeAndWord(doc, j); ok {
			return k, true
		}
		return j, true
	}
	if i > 0 && isSpaceByte(doc[i-1]) {
		return consumeAndWord(doc, i)
	}
	return 0, false
}

func consumeAndWord(doc string, i int) (int, bool) {
	if !strings.HasPrefix(doc[i:], "and") {
		return 0, false
	}
	j := i + len("and")
	if j >= len(doc) || !isSpaceByte(doc[j]) {
		return 0, false
	}
	return skipSpaces(doc, j), true
}

func readFieldKey(doc string, i int) (string, int) {
	if i >= len(doc) || doc[i] < 'a' || doc[i] > 'z' {
		return "", i
	}
	end := i + 1
	for end < len(doc) && isLowerKeyByte(doc[end]) {
		end++
	}
	if end-i > 32 {
		return "", i
	}
	if end < len(doc) && isIdentByte(doc[end]) {
		return "", i
	}
	return doc[i:end], end
}

func skipParens(doc string, i int) int {
	depth := 0
	for i < len(doc) {
		switch doc[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return i
}

func skipAssignValue(doc string, i int) int {
	depth := 0
	for i < len(doc) {
		switch doc[i] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return i
			}
			depth--
		case ',', ';', '.':
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return i
}

func skipSpaces(doc string, i int) int {
	for i < len(doc) && isSpaceByte(doc[i]) {
		i++
	}
	return i
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n'
}

func isLowerKeyByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

func isIdentByte(b byte) bool {
	return isLowerKeyByte(b) || (b >= 'A' && b <= 'Z')
}
