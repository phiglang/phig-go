// Package phig implements encoding and decoding of the phig configuration language.
//
// Phig has three types: strings, lists, and ordered maps with unique string keys.
// Type coercion to numbers, booleans, etc. is handled automatically during
// [Marshal] and [Unmarshal] based on the target Go type.
//
// Struct field names are used as phig keys by default. Use the "phig" struct
// tag to override: `phig:"name"` renames the key, `phig:"-"` skips the field,
// and `phig:",omitempty"` omits zero values.
package phig

import "fmt"

// Kind identifies the type of a [Value].
type Kind int

const (
	// StringKind indicates a string value.
	StringKind Kind = iota
	// ListKind indicates a list value.
	ListKind
	// MapKind indicates a map value with ordered, unique string keys.
	MapKind
)

// Value is a dynamically-typed phig value.
type Value struct {
	Kind  Kind
	Str   string     // The string content. Valid when Kind is StringKind.
	List  []Value    // The list items. Valid when Kind is ListKind.
	Pairs []KeyValue // The map entries. Valid when Kind is MapKind.
}

// KeyValue is a key-value pair in a phig map.
type KeyValue struct {
	Key   string
	Value Value
}

// Get looks up a key in a map value.
// Returns the zero Value and false if v is not a map or the key is absent.
func (v Value) Get(key string) (Value, bool) {
	if v.Kind != MapKind {
		return Value{}, false
	}
	for _, p := range v.Pairs {
		if p.Key == key {
			return p.Value, true
		}
	}
	return Value{}, false
}

// Equal reports whether v and other represent the same value.
func (v Value) Equal(other Value) bool {
	if v.Kind != other.Kind {
		return false
	}
	switch v.Kind {
	case StringKind:
		return v.Str == other.Str
	case ListKind:
		if len(v.List) != len(other.List) {
			return false
		}
		for i := range v.List {
			if !v.List[i].Equal(other.List[i]) {
				return false
			}
		}
		return true
	case MapKind:
		if len(v.Pairs) != len(other.Pairs) {
			return false
		}
		for i := range v.Pairs {
			if v.Pairs[i].Key != other.Pairs[i].Key || !v.Pairs[i].Value.Equal(other.Pairs[i].Value) {
				return false
			}
		}
		return true
	}
	return false
}

// toAny converts a Value to plain Go types:
// StringKind → string, ListKind → []any, MapKind → map[string]any.
func (v Value) toAny() any {
	switch v.Kind {
	case StringKind:
		return v.Str
	case ListKind:
		result := make([]any, len(v.List))
		for i, item := range v.List {
			result[i] = item.toAny()
		}
		return result
	case MapKind:
		result := make(map[string]any, len(v.Pairs))
		for _, p := range v.Pairs {
			result[p.Key] = p.Value.toAny()
		}
		return result
	}
	return nil
}

// Error is an error from parsing or marshaling phig.
type Error struct {
	// Msg is the error message.
	Msg string
	// Pos is the byte offset where the error occurred, or -1 if not applicable.
	Pos int
}

func (e *Error) Error() string {
	if e.Pos >= 0 {
		return fmt.Sprintf("at position %d: %s", e.Pos, e.Msg)
	}
	return e.Msg
}

func newError(msg string) *Error {
	return &Error{Msg: msg, Pos: -1}
}

func errAt(msg string, pos int) *Error {
	return &Error{Msg: msg, Pos: pos}
}
