package phig

import (
	"bytes"
	"fmt"
	"unicode"
)

func format(v Value) ([]byte, error) {
	if v.Kind != MapKind {
		return nil, newError("top-level value must be a map")
	}
	var buf bytes.Buffer
	formatMap(v.Pairs, 0, true, &buf)
	return buf.Bytes(), nil
}

func formatValue(v Value, indent int, buf *bytes.Buffer) {
	switch v.Kind {
	case StringKind:
		formatString(v.Str, buf)
	case ListKind:
		formatList(v.List, indent, buf)
	case MapKind:
		formatMap(v.Pairs, indent, false, buf)
	}
}

func formatString(s string, buf *bytes.Buffer) {
	if canBeBare(s) {
		buf.WriteString(s)
		return
	}
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		case 0:
			buf.WriteString(`\0`)
		default:
			if unicode.IsControl(r) {
				fmt.Fprintf(buf, `\u{%x}`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
}

func canBeBare(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsSpace(r) || r == '{' || r == '}' || r == '[' || r == ']' || r == '"' || r == '#' || r == '\'' || r == ';' {
			return false
		}
	}
	return true
}

func formatList(items []Value, indent int, buf *bytes.Buffer) {
	if len(items) == 0 {
		buf.WriteString("[]")
		return
	}

	hasCompound := false
	for _, item := range items {
		if item.Kind == MapKind || item.Kind == ListKind {
			hasCompound = true
			break
		}
	}

	if hasCompound {
		inner := indent + 1
		buf.WriteString("[\n")
		for _, item := range items {
			writeIndent(inner, buf)
			formatValue(item, inner, buf)
			buf.WriteByte('\n')
		}
		writeIndent(indent, buf)
		buf.WriteByte(']')
	} else {
		buf.WriteByte('[')
		for i, item := range items {
			if i > 0 {
				buf.WriteByte(' ')
			}
			formatValue(item, indent, buf)
		}
		buf.WriteByte(']')
	}
}

func formatMap(pairs []KeyValue, indent int, topLevel bool, buf *bytes.Buffer) {
	if len(pairs) == 0 {
		if !topLevel {
			buf.WriteString("{}")
		}
		return
	}

	inner := indent
	if !topLevel {
		inner = indent + 1
		buf.WriteString("{\n")
	}

	for _, p := range pairs {
		writeIndent(inner, buf)
		formatString(p.Key, buf)
		buf.WriteByte(' ')
		formatValue(p.Value, inner, buf)
		buf.WriteByte('\n')
	}

	if !topLevel {
		writeIndent(indent, buf)
		buf.WriteByte('}')
	}
}

func writeIndent(indent int, buf *bytes.Buffer) {
	for range indent {
		buf.WriteString("  ")
	}
}
