package unhtml

import (
	"reflect"
	"strconv"
	"strings"
	"sync"
)

// fieldTag holds the parsed html/attr/conv/opt struct tags for one field.
type fieldTag struct {
	Selector   string // html: where to find the node(s)
	Attr       string // attr: attribute to read instead of text; "" means text
	ConvLayout string // conv: conversion metadata (e.g. a time.Parse layout)

	Required   bool // opt: required
	HasDefault bool // opt: default=...
	DefaultRaw string
	Ignore     bool // opt: ignore
	Raw        bool // opt: raw -- skip whitespace-trimming of extracted text

	HasEmpty bool // opt: empty=... -- fallback when found but the extracted value is ""
	EmptyRaw string

	Last    bool // opt: last -- resolve against the last matched node instead of the first
	HasEq   bool // opt: eq=N -- resolve against the Nth matched node
	EqIndex int
}

// parseFieldTag parses the tags on sf. ok is false when the field has no
// "html" tag, meaning it is not part of the unmarshal target.
func parseFieldTag(sf reflect.StructField) (tag fieldTag, ok bool) {
	sel, present := sf.Tag.Lookup("html")
	if !present {
		return fieldTag{}, false
	}

	tag.Selector = sel
	tag.Attr = sf.Tag.Get("attr")
	tag.ConvLayout = sf.Tag.Get("conv")

	// opt is a ";"-separated list of directives, and the full list is always
	// scanned. Most directives (like raw and empty=) are independent and can
	// freely coexist. Two groups of directives are internally mutually
	// exclusive modes: required/default=/ignore (absence/error handling)
	// and last/eq= (which matched node is picked). Within a group,
	// whichever directive appears first wins and later occurrences of any
	// directive from that same group are no-ops. The two groups are
	// independent of each other and of every other directive. empty=
	// answers a different question than default= -- "found but blank"
	// rather than "not found" -- so it is not part of either group and
	// combines freely with required/default=/ignore.
	modeSet := false
	posModeSet := false
	emptySet := false
	for _, part := range strings.Split(sf.Tag.Get("opt"), ";") {
		part = strings.TrimSpace(part)
		switch {
		case part == "":
			continue
		case part == "raw":
			tag.Raw = true
		case part == "required":
			if !modeSet {
				tag.Required = true
				modeSet = true
			}
		case part == "ignore":
			if !modeSet {
				tag.Ignore = true
				modeSet = true
			}
		case strings.HasPrefix(part, "default="):
			if !modeSet {
				tag.HasDefault = true
				tag.DefaultRaw = strings.TrimPrefix(part, "default=")
				modeSet = true
			}
		case strings.HasPrefix(part, "empty="):
			if !emptySet {
				tag.HasEmpty = true
				tag.EmptyRaw = strings.TrimPrefix(part, "empty=")
				emptySet = true
			}
		case part == "last":
			if !posModeSet {
				tag.Last = true
				posModeSet = true
			}
		case strings.HasPrefix(part, "eq="):
			if !posModeSet {
				if n, err := strconv.Atoi(strings.TrimPrefix(part, "eq=")); err == nil {
					tag.HasEq = true
					tag.EqIndex = n
					posModeSet = true
				}
			}
		}
	}

	return tag, true
}

// fieldPlan is a resolved, cached (index, tag) pair for one struct field.
type fieldPlan struct {
	Index int
	Name  string
	Tag   fieldTag
}

type structSchema = []fieldPlan

// schemaCache memoizes the field plan for a struct type so repeated
// Unmarshal calls (e.g. over hundreds of table rows) don't re-parse struct
// tags every time.
var schemaCache sync.Map // reflect.Type -> structSchema

func getSchema(t reflect.Type) structSchema {
	if cached, ok := schemaCache.Load(t); ok {
		return cached.(structSchema)
	}

	schema := make(structSchema, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		tag, ok := parseFieldTag(sf)
		if !ok {
			continue
		}
		schema = append(schema, fieldPlan{Index: i, Name: sf.Name, Tag: tag})
	}

	// Concurrent callers may compute this redundantly once; LoadOrStore keeps
	// only the first result, which is fine since all computations agree.
	actual, _ := schemaCache.LoadOrStore(t, schema)
	return actual.(structSchema)
}
