package phig

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// Unmarshal parses phig-encoded data and stores the result
// in the value pointed to by v.
//
// Unmarshal supports the following target types:
//   - *Value: stores the parsed value tree directly
//   - *struct: maps phig keys to struct fields (by name or phig tag)
//   - *map[string]T: maps phig keys to map entries
//   - *any: stores as map[string]any
//
// String values are automatically coerced to numeric and boolean types
// based on the target field's type.
//
// Struct fields can be tagged with `phig:"name"` to override the key name,
// or `phig:"-"` to skip the field. Unknown keys are silently ignored.
// Field matching tries an exact match first, then a case-insensitive fallback.
func Unmarshal(data []byte, v any) error {
	val, err := parse(data)
	if err != nil {
		return err
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return newError("unmarshal requires a non-nil pointer")
	}
	return unmarshalValue(val, rv.Elem())
}

func unmarshalValue(v Value, rv reflect.Value) error {
	// Handle pointer: allocate if nil, then recurse.
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			rv.Set(reflect.New(rv.Type().Elem()))
		}
		return unmarshalValue(v, rv.Elem())
	}

	// Direct Value assignment.
	if rv.Type() == valueType {
		rv.Set(reflect.ValueOf(v))
		return nil
	}

	// Interface (any): convert to plain Go types.
	if rv.Kind() == reflect.Interface {
		rv.Set(reflect.ValueOf(v.toAny()))
		return nil
	}

	switch v.Kind {
	case StringKind:
		return unmarshalString(v.Str, rv)
	case ListKind:
		return unmarshalList(v.List, rv)
	case MapKind:
		return unmarshalMap(v.Pairs, rv)
	}
	return nil
}

func unmarshalString(s string, rv reflect.Value) error {
	switch rv.Kind() {
	case reflect.String:
		rv.SetString(s)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(s, 10, rv.Type().Bits())
		if err != nil {
			return newError(fmt.Sprintf("cannot parse %q as %s", s, rv.Type()))
		}
		rv.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(s, 10, rv.Type().Bits())
		if err != nil {
			return newError(fmt.Sprintf("cannot parse %q as %s", s, rv.Type()))
		}
		rv.SetUint(n)
	case reflect.Float32, reflect.Float64:
		n, err := strconv.ParseFloat(s, rv.Type().Bits())
		if err != nil {
			return newError(fmt.Sprintf("cannot parse %q as %s", s, rv.Type()))
		}
		rv.SetFloat(n)
	case reflect.Bool:
		switch s {
		case "true":
			rv.SetBool(true)
		case "false":
			rv.SetBool(false)
		default:
			return newError(fmt.Sprintf("cannot parse %q as bool", s))
		}
	default:
		return newError(fmt.Sprintf("cannot unmarshal string into %s", rv.Type()))
	}
	return nil
}

func unmarshalList(items []Value, rv reflect.Value) error {
	if rv.Kind() != reflect.Slice {
		return newError(fmt.Sprintf("cannot unmarshal list into %s", rv.Type()))
	}
	slice := reflect.MakeSlice(rv.Type(), len(items), len(items))
	for i, item := range items {
		if err := unmarshalValue(item, slice.Index(i)); err != nil {
			return err
		}
	}
	rv.Set(slice)
	return nil
}

func unmarshalMap(pairs []KeyValue, rv reflect.Value) error {
	switch rv.Kind() {
	case reflect.Struct:
		return unmarshalStruct(pairs, rv)
	case reflect.Map:
		return unmarshalGoMap(pairs, rv)
	default:
		return newError(fmt.Sprintf("cannot unmarshal map into %s", rv.Type()))
	}
}

func unmarshalStruct(pairs []KeyValue, rv reflect.Value) error {
	fields := structFields(rv.Type())
	for _, p := range pairs {
		idx := -1
		// Exact match first.
		for _, f := range fields {
			if f.name == p.Key {
				idx = f.index
				break
			}
		}
		// Case-insensitive fallback.
		if idx == -1 {
			for _, f := range fields {
				if strings.EqualFold(f.name, p.Key) {
					idx = f.index
					break
				}
			}
		}
		if idx == -1 {
			continue
		}
		if err := unmarshalValue(p.Value, rv.Field(idx)); err != nil {
			return err
		}
	}
	return nil
}

func unmarshalGoMap(pairs []KeyValue, rv reflect.Value) error {
	if rv.Type().Key().Kind() != reflect.String {
		return newError("map key must be string type")
	}
	if rv.IsNil() {
		rv.Set(reflect.MakeMap(rv.Type()))
	}
	for _, p := range pairs {
		elem := reflect.New(rv.Type().Elem()).Elem()
		if err := unmarshalValue(p.Value, elem); err != nil {
			return err
		}
		rv.SetMapIndex(reflect.ValueOf(p.Key), elem)
	}
	return nil
}
