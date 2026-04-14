package phig

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const noClosing rune = -1

type parser struct {
	src []byte
	pos int
}

func parse(data []byte) (Value, error) {
	// Strip optional UTF-8 BOM.
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	p := &parser{src: data}
	p.wsc()
	pairs, err := p.pairs(noClosing)
	if err != nil {
		return Value{}, err
	}
	p.wsc()
	if !p.atEnd() {
		r, _ := utf8.DecodeRune(p.src[p.pos:])
		return Value{}, errAt(fmt.Sprintf("unexpected '%c'", r), p.pos)
	}
	return Value{Kind: MapKind, Pairs: pairs}, nil
}

func (p *parser) atEnd() bool {
	return p.pos >= len(p.src)
}

func (p *parser) peek() (rune, bool) {
	if p.pos >= len(p.src) {
		return 0, false
	}
	r, _ := utf8.DecodeRune(p.src[p.pos:])
	return r, true
}

func (p *parser) peekIs(r rune) bool {
	pr, ok := p.peek()
	return ok && pr == r
}

func (p *parser) advance() (rune, bool) {
	if p.pos >= len(p.src) {
		return 0, false
	}
	r, size := utf8.DecodeRune(p.src[p.pos:])
	p.pos += size
	return r, true
}

// hspace consumes horizontal whitespace (space and tab only).
func (p *parser) hspace() bool {
	start := p.pos
	for {
		r, ok := p.peek()
		if !ok || (r != ' ' && r != '\t') {
			break
		}
		p.advance()
	}
	return p.pos > start
}

// pairsep consumes a pair separator: one or more newlines, or a semicolon.
func (p *parser) pairsep() bool {
	if p.peekIs(';') {
		p.advance()
		return true
	}
	start := p.pos
	for {
		r, ok := p.peek()
		if !ok {
			break
		}
		if r == '\n' {
			p.advance()
		} else if r == '\r' {
			p.advance()
			if p.peekIs('\n') {
				p.advance()
			}
		} else {
			break
		}
	}
	return p.pos > start
}

// comment consumes a # comment to end of line.
func (p *parser) comment() bool {
	if !p.peekIs('#') {
		return false
	}
	for {
		r, ok := p.peek()
		if !ok || r == '\n' {
			break
		}
		p.advance()
	}
	return true
}

// wsc consumes ASCII whitespace (space, tab, CR, LF) and comments.
func (p *parser) wsc() {
	for {
		r, ok := p.peek()
		if !ok {
			break
		}
		if r == '#' {
			p.comment()
		} else if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			p.advance()
		} else {
			break
		}
	}
}

// qstring parses a double-quoted string with escape sequences.
func (p *parser) qstring() (string, error) {
	open := p.pos
	p.advance() // skip "

	var b strings.Builder
	for {
		r, ok := p.peek()
		if !ok {
			return "", errAt("unterminated string", open)
		}
		if r == '"' {
			p.advance()
			return b.String(), nil
		}
		if r == '\\' {
			escStart := p.pos
			p.advance()
			esc, ok := p.peek()
			if !ok {
				return "", errAt("unterminated escape", escStart)
			}
			switch esc {
			case 'n':
				b.WriteByte('\n')
				p.advance()
			case 'r':
				b.WriteByte('\r')
				p.advance()
			case 't':
				b.WriteByte('\t')
				p.advance()
			case '\\':
				b.WriteByte('\\')
				p.advance()
			case '"':
				b.WriteByte('"')
				p.advance()
			case '0':
				b.WriteByte(0)
				p.advance()
			case '\r':
				// line continuation: \<CR><LF>
				p.advance()
				if p.peekIs('\n') {
					p.advance()
				} else {
					return "", errAt("expected LF after CR in line continuation", escStart)
				}
			case '\n':
				// line continuation: \<LF>
				p.advance()
			case 'u':
				p.advance()
				if !p.peekIs('{') {
					return "", errAt("expected '{' after \\u", escStart)
				}
				p.advance() // skip {

				var hex strings.Builder
				for {
					r2, ok := p.peek()
					if !ok {
						return "", errAt("invalid unicode escape", escStart)
					}
					if r2 == '}' {
						break
					}
					if !isHexDigit(r2) {
						return "", errAt("invalid unicode escape", escStart)
					}
					hex.WriteRune(r2)
					p.advance()
				}

				hexStr := hex.String()
				if len(hexStr) == 0 || len(hexStr) > 6 {
					return "", errAt("invalid unicode escape", escStart)
				}
				p.advance() // skip }

				cp, err := strconv.ParseUint(hexStr, 16, 32)
				if err != nil {
					return "", errAt("invalid unicode escape", escStart)
				}
				if !utf8.ValidRune(rune(cp)) {
					return "", errAt("unicode codepoint out of range", escStart)
				}
				b.WriteRune(rune(cp))
			default:
				p.advance()
				return "", errAt(fmt.Sprintf("invalid escape '\\%c'", esc), escStart)
			}
			continue
		}
		p.advance()
		b.WriteRune(r)
	}
}

// qrstring parses a single-quoted raw string (no escapes).
func (p *parser) qrstring() (string, error) {
	open := p.pos
	p.advance() // skip '
	start := p.pos
	for p.pos < len(p.src) {
		r, size := utf8.DecodeRune(p.src[p.pos:])
		if r == '\'' {
			content := string(p.src[start:p.pos])
			p.pos += size
			return content, nil
		}
		p.pos += size
	}
	return "", errAt("unterminated raw string", open)
}

// bare parses a bare (unquoted) string: any chars except whitespace and specials.
func (p *parser) bare() (string, bool) {
	start := p.pos
	for p.pos < len(p.src) {
		r, size := utf8.DecodeRune(p.src[p.pos:])
		if unicode.IsSpace(r) || r == '{' || r == '}' || r == '[' || r == ']' || r == '"' || r == '#' || r == '\'' || r == ';' {
			break
		}
		p.pos += size
	}
	if p.pos == start {
		return "", false
	}
	return string(p.src[start:p.pos]), true
}

// stringVal parses a string value (quoted, raw, or bare).
func (p *parser) stringVal() (string, bool, error) {
	r, ok := p.peek()
	if !ok {
		return "", false, nil
	}
	switch r {
	case '"':
		s, err := p.qstring()
		if err != nil {
			return "", false, err
		}
		return s, true, nil
	case '\'':
		s, err := p.qrstring()
		if err != nil {
			return "", false, err
		}
		return s, true, nil
	default:
		s, ok := p.bare()
		return s, ok, nil
	}
}

// value parses a value (map, list, or string).
func (p *parser) value() (Value, bool, error) {
	r, ok := p.peek()
	if !ok {
		return Value{}, false, nil
	}
	switch r {
	case '{':
		v, err := p.mapVal()
		if err != nil {
			return Value{}, false, err
		}
		return v, true, nil
	case '[':
		v, err := p.listVal()
		if err != nil {
			return Value{}, false, err
		}
		return v, true, nil
	default:
		s, ok, err := p.stringVal()
		if err != nil || !ok {
			return Value{}, false, err
		}
		return Value{Kind: StringKind, Str: s}, true, nil
	}
}

// pair parses a key-value pair.
func (p *parser) pair(seen map[string]bool) (KeyValue, bool, error) {
	start := p.pos
	key, ok, err := p.stringVal()
	if err != nil {
		return KeyValue{}, false, err
	}
	if !ok {
		return KeyValue{}, false, nil
	}

	if seen[key] {
		return KeyValue{}, false, errAt(fmt.Sprintf("duplicate key '%s'", key), start)
	}
	seen[key] = true

	p.hspace()

	val, ok, err := p.value()
	if err != nil {
		return KeyValue{}, false, err
	}
	if !ok {
		return KeyValue{}, false, errAt("expected value after key", p.pos)
	}

	p.hspace()
	p.comment()

	return KeyValue{Key: key, Value: val}, true, nil
}

// pairs parses key-value pairs separated by newlines or semicolons.
func (p *parser) pairs(closing rune) ([]KeyValue, error) {
	var result []KeyValue
	seen := make(map[string]bool)

	for {
		if p.atEnd() || (closing != noClosing && p.peekIs(closing)) {
			break
		}

		kv, ok, err := p.pair(seen)
		if err != nil {
			return nil, err
		}
		if !ok {
			if !p.atEnd() && (closing == noClosing || !p.peekIs(closing)) {
				r, _ := p.peek()
				return nil, errAt(fmt.Sprintf("unexpected '%c'", r), p.pos)
			}
			break
		}
		result = append(result, kv)

		if p.atEnd() || (closing != noClosing && p.peekIs(closing)) {
			break
		}

		if !p.pairsep() {
			return nil, errAt("expected newline or ';' after value", p.pos)
		}
		p.wsc()
	}

	return result, nil
}

// mapVal parses { pairs }.
func (p *parser) mapVal() (Value, error) {
	open := p.pos
	p.advance() // skip {
	p.wsc()
	pairs, err := p.pairs('}')
	if err != nil {
		return Value{}, err
	}
	p.wsc()
	if p.peekIs('}') {
		p.advance()
		return Value{Kind: MapKind, Pairs: pairs}, nil
	}
	return Value{}, errAt("unclosed '{'", open)
}

// listVal parses [ items ].
func (p *parser) listVal() (Value, error) {
	open := p.pos
	p.advance() // skip [
	p.wsc()
	items, err := p.items()
	if err != nil {
		return Value{}, err
	}
	p.wsc()
	if p.peekIs(']') {
		p.advance()
		return Value{Kind: ListKind, List: items}, nil
	}
	return Value{}, errAt("unclosed '['", open)
}

// items parses list items.
func (p *parser) items() ([]Value, error) {
	var result []Value

	for {
		if p.atEnd() || p.peekIs(']') {
			break
		}

		val, ok, err := p.value()
		if err != nil {
			return nil, err
		}
		if !ok {
			if !p.atEnd() && !p.peekIs(']') {
				r, _ := p.peek()
				return nil, errAt(fmt.Sprintf("unexpected '%c'", r), p.pos)
			}
			break
		}
		result = append(result, val)

		if p.atEnd() || p.peekIs(']') {
			break
		}

		p.wsc()
		if p.peekIs(';') {
			p.advance()
		}
		p.wsc()
	}

	return result, nil
}

func isHexDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}
