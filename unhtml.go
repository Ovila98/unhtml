// Package unhtml provides reflection-based HTML unmarshalling on top of goquery,
// aiming for an experience similar to json.Unmarshal / xml.Unmarshal but for
// HTML DOM trees.
//
// A destination struct describes what it wants via struct tags:
//
//	type Lot struct {
//	    ID      string `html:".batch-id" opt:"required"`
//	    Product string `html:".product"`
//	}
//
//	var lot Lot
//	err := unhtml.Unmarshal(row, &lot)
package unhtml

import (
	"fmt"
	"reflect"

	"github.com/PuerkitoBio/goquery"
)

// HTMLUnmarshaler is implemented by types that know how to parse their own
// extracted text/attribute value. It takes priority over every other
// conversion, including encoding.TextUnmarshaler.
type HTMLUnmarshaler interface {
	UnmarshalHTML(raw string) error
}

// Unmarshal extracts data from sel into dest according to the struct tags
// (html, attr, conv, opt) declared on dest's type.
//
//   - If dest is a pointer to a struct, sel is treated as the single node to
//     unmarshal fields from.
//   - If dest is a pointer to a slice (of structs or of struct pointers),
//     one element is produced per node contained in sel.
func Unmarshal(sel *goquery.Selection, dest any) error {
	if sel == nil {
		return fmt.Errorf("unhtml: nil selection")
	}

	v := reflect.ValueOf(dest)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return fmt.Errorf("unhtml: dest must be a non-nil pointer")
	}

	elem := v.Elem()

	switch elem.Kind() {
	case reflect.Slice:
		return unmarshalSlice(sel, elem)
	case reflect.Struct:
		return unmarshalStructFields(sel, elem)
	default:
		return fmt.Errorf("unhtml: dest must point to a struct or a slice of structs (pointers), got %s", elem.Kind())
	}
}

func unmarshalSlice(sel *goquery.Selection, elem reflect.Value) error {
	elemType := elem.Type().Elem()

	isPtr := elemType.Kind() == reflect.Pointer
	structType := elemType
	if isPtr {
		structType = elemType.Elem()
	}
	if structType.Kind() != reflect.Struct {
		return fmt.Errorf("unhtml: slice element type must be a struct or *struct, got %s", elemType)
	}

	result := reflect.MakeSlice(elem.Type(), 0, sel.Length())
	var iterErr error

	sel.EachWithBreak(func(_ int, node *goquery.Selection) bool {
		item := reflect.New(structType) // *structType
		if err := unmarshalStructFields(node, item.Elem()); err != nil {
			iterErr = err
			return false
		}
		if isPtr {
			result = reflect.Append(result, item)
		} else {
			result = reflect.Append(result, item.Elem())
		}
		return true
	})
	if iterErr != nil {
		return iterErr
	}

	elem.Set(result)
	return nil
}
