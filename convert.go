package unhtml

import (
	"encoding"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

var (
	htmlUnmarshalerType = reflect.TypeFor[HTMLUnmarshaler]()          // unhtml.HTMLUnmarshaler Type
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]() // encoding.TextUnmarshaler Type
	timeType            = reflect.TypeFor[time.Time]()                // time.Time Type
	selectionType       = reflect.TypeFor[goquery.Selection]()        // goquery.Selection Type
)

// convertLeaf sets fieldValue (an addressable, non-struct-recursion, non-escape-hatch
// value) from raw, following the conversion priority:
// HTMLUnmarshaler -> encoding.TextUnmarshaler -> string -> signed integers ->
// unsigned integers -> floats -> bool -> time.Time.
func convertLeaf(raw string, fieldValue reflect.Value, layout string) error {
	if fieldValue.CanAddr() {
		addr := fieldValue.Addr()
		if addr.Type().Implements(htmlUnmarshalerType) {
			return addr.Interface().(HTMLUnmarshaler).UnmarshalHTML(raw)
		}
	}

	// time.Time is special-cased ahead of encoding.TextUnmarshaler: time.Time
	// itself implements TextUnmarshaler with a fixed RFC3339 layout, which
	// would silently defeat the conv struct tag's custom-layout support.
	if fieldValue.Type() == timeType {
		l := layout
		if l == "" {
			l = time.RFC3339
		}
		t, err := time.Parse(l, raw)
		if err != nil {
			return err
		}
		fieldValue.Set(reflect.ValueOf(t))
		return nil
	}

	if fieldValue.CanAddr() {
		addr := fieldValue.Addr()
		if addr.Type().Implements(textUnmarshalerType) {
			return addr.Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(raw))
		}
	}

	switch fieldValue.Kind() {
	case reflect.String:
		fieldValue.SetString(raw)
		return nil

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(raw, 10, fieldValue.Type().Bits())
		if err != nil {
			return err
		}
		fieldValue.SetInt(n)
		return nil

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(raw, 10, fieldValue.Type().Bits())
		if err != nil {
			return err
		}
		fieldValue.SetUint(n)
		return nil

	case reflect.Float32, reflect.Float64:
		n, err := strconv.ParseFloat(raw, fieldValue.Type().Bits())
		if err != nil {
			return err
		}
		fieldValue.SetFloat(n)
		return nil

	case reflect.Bool:
		b, err := parseBool(raw)
		if err != nil {
			return err
		}
		fieldValue.SetBool(b)
		return nil

	default:
		return fmt.Errorf("unsupported destination type %s", fieldValue.Type())
	}
}

// parseBool accepts the widest reasonable set of truthy/falsy tokens,
// case-insensitively. Anything more exotic (e.g. "oui"/"non") is out of
// scope here -- implement HTMLUnmarshaler on the field's type instead, since
// that takes priority over this conversion entirely.
func parseBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "t", "1", "yes", "y", "on":
		return true, nil
	case "false", "f", "0", "no", "n", "off":
		return false, nil
	default:
		return false, fmt.Errorf("cannot convert %q to bool", raw)
	}
}
