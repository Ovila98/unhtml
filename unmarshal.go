package unhtml

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// unmarshalStructFields fills every tagged, exported field of dest (a struct
// value, addressable) by resolving each field's selector against scope.
func unmarshalStructFields(scope *goquery.Selection, dest reflect.Value) error {
	for _, plan := range getSchema(dest.Type()) {
		fieldValue := dest.Field(plan.Index)
		if err := unmarshalField(scope, fieldValue, plan.Tag, plan.Name); err != nil {
			return err
		}
	}
	return nil
}

// unmarshalField resolves the structural shape of fieldValue (slice, pointer,
// struct, or leaf scalar / goquery.Selection escape hatch) against scope.
func unmarshalField(scope *goquery.Selection, fieldValue reflect.Value, tag fieldTag, fieldName string) error {
	ft := fieldValue.Type()

	switch {
	case ft.Kind() == reflect.Slice:
		return unmarshalSliceField(scope, fieldValue, tag, fieldName)

	case ft.Kind() == reflect.Pointer:
		return unmarshalPtrField(scope, fieldValue, tag, fieldName)

	default:
		node := resolveNode(scope, tag)
		return unmarshalLeafOrStruct(node, fieldValue, tag, fieldName)
	}
}

func unmarshalSliceField(scope *goquery.Selection, fieldValue reflect.Value, tag fieldTag, fieldName string) error {
	ft := fieldValue.Type()

	if tag.Last || tag.HasEq {
		return newFieldError(fieldName, tag.Selector, ft, "last/eq= not applicable to slice fields")
	}

	// []*goquery.Selection escape hatch: one raw node per match, no conversion.
	if ft.Elem().Kind() == reflect.Pointer && ft.Elem().Elem() == selectionType {
		nodes := scope.Find(tag.Selector)
		if nodes.Length() == 0 {
			if tag.Required {
				return newFieldError(fieldName, tag.Selector, ft, "required nodes not found")
			}
			return nil
		}
		result := reflect.MakeSlice(ft, 0, nodes.Length())
		nodes.Each(func(_ int, node *goquery.Selection) {
			result = reflect.Append(result, reflect.ValueOf(node))
		})
		fieldValue.Set(result)
		return nil
	}

	nodes := scope.Find(tag.Selector)
	if nodes.Length() == 0 {
		if tag.Required {
			return newFieldError(fieldName, tag.Selector, ft, "required nodes not found")
		}
		return nil
	}

	elemType := ft.Elem()
	result := reflect.MakeSlice(ft, 0, nodes.Length())
	var iterErr error

	nodes.EachWithBreak(func(_ int, node *goquery.Selection) bool {
		elem := reflect.New(elemType).Elem()
		if err := unmarshalLeafOrStruct(node, elem, tag, fieldName); err != nil {
			if tag.Ignore {
				return true
			}
			iterErr = err
			return false
		}
		result = reflect.Append(result, elem)
		return true
	})
	if iterErr != nil {
		return iterErr
	}

	fieldValue.Set(result)
	return nil
}

func unmarshalPtrField(scope *goquery.Selection, fieldValue reflect.Value, tag fieldTag, fieldName string) error {
	ft := fieldValue.Type()

	// *goquery.Selection escape hatch.
	if ft.Elem() == selectionType {
		node := resolveNode(scope, tag)
		if node.Length() == 0 {
			if tag.Required {
				return newFieldError(fieldName, tag.Selector, ft, "required node not found")
			}
			return nil
		}
		fieldValue.Set(reflect.ValueOf(node))
		return nil
	}

	node := resolveNode(scope, tag)
	if node.Length() == 0 {
		if tag.Required {
			return newFieldError(fieldName, tag.Selector, ft, "required value not found")
		}
		if !tag.HasDefault {
			return nil
		}
		ptr := reflect.New(ft.Elem())
		if err := convertLeaf(tag.DefaultRaw, ptr.Elem(), tag.ConvLayout); err != nil && !tag.Ignore {
			return newFieldError(fieldName, tag.Selector, ft, err.Error())
		}
		fieldValue.Set(ptr)
		return nil
	}

	ptr := reflect.New(ft.Elem())
	if err := unmarshalLeafOrStruct(node, ptr.Elem(), tag, fieldName); err != nil {
		if tag.Ignore {
			return nil
		}
		return err
	}
	fieldValue.Set(ptr)
	return nil
}

// unmarshalLeafOrStruct handles a single resolved node against a
// non-slice, non-pointer destination value: the goquery.Selection escape
// hatch, a nested struct (recursed), or a leaf scalar (converted).
func unmarshalLeafOrStruct(node *goquery.Selection, fieldValue reflect.Value, tag fieldTag, fieldName string) error {
	ft := fieldValue.Type()

	if ft == selectionType {
		if node.Length() == 0 {
			if tag.Required {
				return newFieldError(fieldName, tag.Selector, ft, "required node not found")
			}
			return nil
		}
		fieldValue.Set(reflect.ValueOf(*node))
		return nil
	}

	// recursive calls tu unmarshalStructFields for nested structs
	if ft.Kind() == reflect.Struct && ft != timeType {
		if node.Length() == 0 {
			if tag.Required {
				return newFieldError(fieldName, tag.Selector, ft, "required node not found")
			}
			return nil
		}
		return unmarshalStructFields(node, fieldValue)
	}

	raw, found := extractRaw(node, tag)
	if !found {
		if tag.Required {
			return newFieldError(fieldName, tag.Selector, ft, "value not found")
		}
		if !tag.HasDefault {
			return nil
		}
		raw = tag.DefaultRaw
	} else if raw == "" && tag.HasEmpty {
		raw = tag.EmptyRaw
	}

	if err := convertLeaf(raw, fieldValue, tag.ConvLayout); err != nil {
		if tag.Ignore {
			return nil
		}
		return newFieldError(fieldName, tag.Selector, ft, err.Error())
	}
	return nil
}

// resolveNode picks the single node a scalar, pointer, or nested-struct
// field resolves against: the first match by default, or the last/Nth
// match per the tag's last/eq= directive.
func resolveNode(scope *goquery.Selection, tag fieldTag) *goquery.Selection {
	matches := scope.Find(tag.Selector)
	switch {
	case tag.Last:
		return matches.Last()
	case tag.HasEq:
		return matches.Eq(tag.EqIndex)
	default:
		return matches.First()
	}
}

// extractRaw pulls the text or attribute value out of node, per tag.
func extractRaw(node *goquery.Selection, tag fieldTag) (raw string, found bool) {
	if node.Length() == 0 {
		return "", false
	}
	if tag.Attr != "" {
		v, ok := node.Attr(tag.Attr)
		if !ok {
			return "", false
		}
		return v, true
	}
	text := node.Text()
	if !tag.Raw {
		text = strings.TrimSpace(text)
	}
	return text, true
}

func newFieldError(fieldName, selector string, destType reflect.Type, msg string) error {
	return fmt.Errorf("unhtml: field %s (selector %q, type %s): %s", fieldName, selector, destType, msg)
}
