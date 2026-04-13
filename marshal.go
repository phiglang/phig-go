package phig

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

var valueType = reflect.TypeFor[Value]()

// Marshal returns the phig encoding of v.
//
// v must encode as a map (struct, map[string]T, or Value with MapKind).
func Marshal(v any) ([]byte, error) {
	if val, ok := v.(Value); ok {
		return format(val)
	}
	if v == nil {
		return nil, newError("cannot marshal nil")
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return nil, newError("cannot marshal nil pointer")
		}
		rv = rv.Elem()
	}
	val, err := marshalToValue(rv)
	if err != nil {
		return nil, err
	}
	if val.Kind != MapKind {
		return nil, newError("top-level value must be a map")
	}
	return format(val)
}

func marshalToValue(rv reflect.Value) (Value, error) {
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return Value{Kind: StringKind}, nil
		}
		rv = rv.Elem()
	}

	if rv.Type() == valueType {
		return rv.Interface().(Value), nil
	}

	switch rv.Kind() {
	case reflect.String:
		return Value{Kind: StringKind, Str: rv.String()}, nil
	case reflect.Bool:
		if rv.Bool() {
			return Value{Kind: StringKind, Str: "true"}, nil
		}
		return Value{Kind: StringKind, Str: "false"}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return Value{Kind: StringKind, Str: strconv.FormatInt(rv.Int(), 10)}, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return Value{Kind: StringKind, Str: strconv.FormatUint(rv.Uint(), 10)}, nil
	case reflect.Float32:
		return Value{Kind: StringKind, Str: strconv.FormatFloat(rv.Float(), 'f', -1, 32)}, nil
	case reflect.Float64:
		return Value{Kind: StringKind, Str: strconv.FormatFloat(rv.Float(), 'f', -1, 64)}, nil
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			return Value{Kind: ListKind}, nil
		}
		items := make([]Value, rv.Len())
		for i := range rv.Len() {
			v, err := marshalToValue(rv.Index(i))
			if err != nil {
				return Value{}, err
			}
			items[i] = v
		}
		return Value{Kind: ListKind, List: items}, nil
	case reflect.Struct:
		return marshalStruct(rv)
	case reflect.Map:
		return marshalGoMap(rv)
	default:
		return Value{}, newError(fmt.Sprintf("unsupported type: %s", rv.Type()))
	}
}

func marshalStruct(rv reflect.Value) (Value, error) {
	fields := structFields(rv.Type())
	var pairs []KeyValue
	for _, f := range fields {
		fv := rv.Field(f.index)
		if fv.Kind() == reflect.Pointer && fv.IsNil() {
			continue
		}
		if f.omitempty && isZero(fv) {
			continue
		}
		val, err := marshalToValue(fv)
		if err != nil {
			return Value{}, err
		}
		pairs = append(pairs, KeyValue{Key: f.name, Value: val})
	}
	return Value{Kind: MapKind, Pairs: pairs}, nil
}

func marshalGoMap(rv reflect.Value) (Value, error) {
	if rv.Type().Key().Kind() != reflect.String {
		return Value{}, newError("map key must be string type")
	}
	if rv.IsNil() {
		return Value{Kind: MapKind}, nil
	}
	keys := rv.MapKeys()
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].String() < keys[j].String()
	})
	pairs := make([]KeyValue, 0, len(keys))
	for _, k := range keys {
		val, err := marshalToValue(rv.MapIndex(k))
		if err != nil {
			return Value{}, err
		}
		pairs = append(pairs, KeyValue{Key: k.String(), Value: val})
	}
	return Value{Kind: MapKind, Pairs: pairs}, nil
}

type fieldInfo struct {
	name      string
	index     int
	omitempty bool
}

func structFields(t reflect.Type) []fieldInfo {
	var fields []fieldInfo
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name := f.Name
		omitempty := false
		if tag := f.Tag.Get("phig"); tag != "" {
			if tag == "-" {
				continue
			}
			tagName, opts, _ := strings.Cut(tag, ",")
			if tagName != "" {
				name = tagName
			}
			omitempty = opts == "omitempty"
		}
		fields = append(fields, fieldInfo{name: name, index: i, omitempty: omitempty})
	}
	return fields
}

func isZero(rv reflect.Value) bool {
	switch rv.Kind() {
	case reflect.String:
		return rv.Len() == 0
	case reflect.Bool:
		return !rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return rv.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return rv.Float() == 0
	case reflect.Slice, reflect.Map:
		return rv.IsNil() || rv.Len() == 0
	case reflect.Pointer, reflect.Interface:
		return rv.IsNil()
	}
	return false
}
