# unhtml — Specification (v1, as implemented)

## Overview

`unhtml` is a reflection-based HTML unmarshalling package built on top of
[goquery](https://github.com/PuerkitoBio/goquery). It aims for an experience
similar to `json.Unmarshal` / `xml.Unmarshal`, but operating on HTML DOM
selections instead of JSON/XML documents.

Goals:

- Eliminate repetitive, hand-written per-field extraction code.
- Let consumers declare their own projection structs and extract only the
  fields they need.
- Support automatic conversion to common Go types.
- Stay small, idiomatic, and predictable — no hidden magic beyond what the
  struct tags say.

This document describes what is actually implemented. Anything not listed
here is out of scope for v1 (see [Not Yet Implemented](#not-yet-implemented)).

## Public API

```go
func Unmarshal(sel *goquery.Selection, dest any) error
```

`dest` must be a non-nil pointer. Behavior depends on what it points to:

- **Pointer to struct** — `sel` is treated as the single node to resolve the
  struct's fields against.

  ```go
  var lot Lot
  err := unhtml.Unmarshal(row, &lot)
  ```

- **Pointer to a slice of structs, or of struct pointers** — one element is
  produced per node contained in `sel` (via goquery's `Each`), not one
  element from `sel` as a whole.

  ```go
  var lots []Lot     // or []*Lot
  err := unhtml.Unmarshal(rows, &lots)
  ```

Any other destination kind (map, scalar, slice of non-struct, ...) at the
top level returns an error.

## Tag Philosophy

Every tag answers exactly one question:

| Question | Tag |
| --- | --- |
| Where is the data? | `html` |
| What should be extracted? | `attr` |
| How should it be converted? | `conv` |
| Any other extraction option | `opt` |

A field with no `html` tag is not part of the unmarshal target and is left
untouched — this includes unexported fields, which are always skipped
regardless of tags (Go reflection cannot set them anyway).

## Tag Reference

### `html` — where

Defines the selector used to locate the node(s), relative to the current
scope (the top-level `sel`, or the enclosing matched node for nested
structs/slices).

```go
type Lot struct {
    ID      string `html:".batch-id"`
    Product string `html:".product"`
}
```

The selector must be compatible with goquery/cascadia.

### `attr` — what

Defines the attribute to extract instead of the node's text.

```go
type Lot struct {
    Link string `html:"a.details" attr:"href"`
}
```

Without `attr`, the node's text content is extracted and whitespace-trimmed
(`strings.TrimSpace`) unless `opt:"raw"` is set.

### `conv` — how to convert

Currently used for one thing: the `time.Parse` layout for `time.Time`
fields.

```go
type Lot struct {
    Created time.Time `html:".created" conv:"2006-01-02"`
}
```

If `conv` is omitted on a `time.Time` field, `time.RFC3339` is used.

### `opt` — everything else

A general-purpose bucket for options that don't fit `html`/`attr`/`conv`:
error handling, absence behavior, node selection, formatting quirks, and
whatever else comes up. It's a `;`-separated list of directives, e.g.
`opt:"required;default=unknown"`. The full list is always scanned, so
independent directives can freely combine — a later, unrecognized token does
not stop parsing of directives after it.

Two groups of directives are internally mutually exclusive **modes**:

- `required`, `default=`, and `ignore` — absence/error handling.
- `last` and `eq=` — which matched node is picked (see below).

Within a group, whichever directive appears **first** in the list wins, and
any later occurrence of a directive from that same group is a no-op. The two
groups are independent of each other and of every other directive (like
`raw` and `empty=`), so they combine freely regardless of ordering.
`empty=` in particular answers a different question than `default=` — "found
but blank" rather than "not found" — so it is not part of the
absence/error-handling group and combines freely with `required`,
`default=`, and `ignore` alike.

- **`required`** — the field's node (or attribute) must be found. Missing
  data is a hard error.

  ```go
  ID string `html:".id" opt:"required"`
  ```

- **`default=value`** — provides a fallback raw string, run through the same
  conversion as a found value, when the selector/attribute doesn't resolve.

  ```go
  Owner   string `html:".owner" opt:"default=unknown"`
  Retries int    `html:".retries" opt:"default=3"`
  ```

  Not applied to slice fields (see [Not Yet Implemented](#not-yet-implemented)).

- **`empty=value`** — provides a fallback raw string, run through the same
  conversion as a found value, when the selector/attribute *does* resolve
  but the extracted value is the empty string `""` (e.g. a rendered-but-blank
  element, or an attribute present with an empty value). Distinct from
  `default=`, which only fires when nothing is found at all — the two can be
  set together to cover both cases independently:

  ```go
  Remark string `html:".remark" opt:"empty=none"`
  Owner  string `html:".owner" opt:"default=unknown;empty=unspecified"`
  ```

  Unlike `default=`, this **is** applied per matched node on slice fields —
  each element whose extracted value is `""` gets the fallback individually,
  since "found but blank" is a per-element condition rather than a
  collection-level one.

- **`ignore`** — suppresses conversion errors. Behavior differs slightly by
  field shape (see [Required / Default / Empty / Ignore Semantics](#required--default--empty--ignore-semantics)
  below for the exact rules per shape).

  ```go
  Quantity int `html:".qty" opt:"ignore"`
  ```

- **`raw`** — skip whitespace-trimming of extracted text (only meaningful
  without `attr`; attribute values are never trimmed). Independent of the
  required/default/ignore mode, so it combines with any of them:

  ```go
  Preformatted string `html:".pre" opt:"raw"`
  Label        string `html:".label" opt:"raw;required"`
  ```

- **`last`** — among the nodes matched by the selector, resolve against the
  last one instead of the first. Only meaningful for single-node resolution
  (scalar, pointer, or nested struct field); using it on a slice field is an
  error, since slice fields already take every match.

  ```go
  LastNote string `html:".note" opt:"last"`
  ```

- **`eq=N`** — among the nodes matched by the selector, resolve against the
  one at index `N` (0-based). Negative indices count backward from the end,
  matching goquery's own `Eq` semantics (`eq=-1` is equivalent to `last`).
  An out-of-range index behaves like no match at all. Same restriction as
  `last`: an error on slice fields. An `N` that fails to parse as an integer
  is treated like any other unrecognized directive (silently ignored,
  falling back to the first match).

  ```go
  SecondNote string `html:".note" opt:"eq=1"`
  ```

  More options will be added here over time as needed.

## Structural Resolution

Before any value conversion happens, a field's Go type shape is resolved
first — this is a distinct pass from leaf value conversion:

1. **Slice** — `scope.Find(selector)` (all matches, not just one).
   One element is produced per matched node. See
   [Matching Rules](#matching-rules).
2. **Pointer** — the single matched node per [Matching Rules](#matching-rules)
   (first by default, or per `last`/`eq=`). If found, a new value is
   allocated and resolved into (recursing through this same list); the field
   is set to point at it. If not found, the field is left `nil` unless
   `default=` applies.
3. **`*goquery.Selection` / `[]*goquery.Selection`** (escape hatch) — the
   matched node(s) are assigned directly, no conversion, no recursion. The
   single-node form is subject to `last`/`eq=` like any other single-node
   resolution; the slice form is not (it takes every match).
4. **Nested struct** (anything but `time.Time`) — the single matched node
   per [Matching Rules](#matching-rules), then recursively resolved via the
   same field-by-field process, scoped to that matched node.
5. **Leaf scalar** — a single matched node's text or attribute value is
   extracted and converted. See [Leaf Conversion Priority](#leaf-conversion-priority).

## Matching Rules

**Scalar fields** (including pointer targets and nested structs) use the
first matching node by default:

```go
Name string `html:".name"`
// equivalent to: selection.Find(".name").First()
```

This can be overridden per field with the `last` or `eq=N` opt directives
(see [`opt` — everything else](#opt--everything-else)):

```go
LastName  string `html:".name" opt:"last"`
// equivalent to: selection.Find(".name").Last()

SecondName string `html:".name" opt:"eq=1"`
// equivalent to: selection.Find(".name").Eq(1)
```

**Slice fields** use every matching node, and are not affected by
`last`/`eq=` (using either on a slice field is an error):

```go
Tags []string `html:".tag"`
```

```html
<div class="tag">A</div>
<div class="tag">B</div>
<div class="tag">C</div>
```

```go
[]string{"A", "B", "C"}
```

## Leaf Conversion Priority

Once a single node has been resolved for a leaf field, conversion is
attempted in this order:

1. **`HTMLUnmarshaler`** (checked via the field's pointer, i.e.
   `(*T).UnmarshalHTML` — see below)
2. **`time.Time`** — special-cased ahead of `TextUnmarshaler` (see note)
3. **`encoding.TextUnmarshaler`** (checked via the field's pointer)
4. **`string`**
5. **signed integers** (`int`, `int8`, `int16`, `int32`, `int64`)
6. **unsigned integers** (`uint`, `uint8`, `uint16`, `uint32`, `uint64`)
7. **floats** (`float32`, `float64`)
8. **`bool`**

> **Why `time.Time` is special-cased ahead of `TextUnmarshaler`:**
> `time.Time` itself implements `encoding.TextUnmarshaler` with a hardcoded
> RFC3339 parser. If the generic `TextUnmarshaler` check ran first, it would
> silently defeat the `conv` tag's custom-layout support on every
> `time.Time` field. Elevating `time.Time` above that check preserves both
> the RFC3339 default and custom layouts, and loses nothing — a `time.Time`
> field being handled by its own `TextUnmarshaler` implementation would
> never have behaved differently from the dedicated branch anyway.

### `HTMLUnmarshaler`

```go
type HTMLUnmarshaler interface {
    UnmarshalHTML(raw string) error
}
```

Highest priority. Implement this on your own type when you need conversion
`unhtml` doesn't provide out of the box — e.g. locale-specific booleans:

```go
type OuiNon bool

func (o *OuiNon) UnmarshalHTML(raw string) error {
    switch raw {
    case "oui":
        *o = true
    case "non":
        *o = false
    default:
        return fmt.Errorf("unknown value %q", raw)
    }
    return nil
}
```

### `encoding.TextUnmarshaler`

Supported automatically, checked after `HTMLUnmarshaler` (and after the
dedicated `time.Time` handling — see above).

### `bool`

Parsing is intentionally permissive and case-insensitive:

| Truthy | Falsy |
| --- | --- |
| `true`, `t`, `1`, `yes`, `y`, `on` | `false`, `f`, `0`, `no`, `n`, `off` |

Anything outside this set is a conversion error. For other tokens (e.g.
`"oui"`/`"non"`), implement `HTMLUnmarshaler` on the field's type — it takes
priority over this conversion entirely.

### `time.Time`

RFC3339 by default; a custom layout via `conv`:

```go
Created time.Time `html:".created" conv:"2006-01-02"`
```

## Escape Hatches

Direct goquery node injection, no extraction or conversion:

```go
type Lot struct {
    Node  *goquery.Selection   `html:".product"`  // single matched node
    Items []*goquery.Selection `html:".item"`     // all matched nodes
}
```

## Nested Struct / Slice-of-Struct Support

```go
type Address struct {
    Street string `html:".street"`
    City   string `html:".city"`
}

type User struct {
    Name    string  `html:"h1"`
    Address Address `html:".address"`
}
```

```go
type Step struct {
    Name string `html:".name"`
}

type Lot struct {
    Steps []Step `html:".step"`
}
```

Each matched node under `.step` becomes one `Step`.

## Required / Default / Empty / Ignore Semantics

The exact behavior per field shape, since it isn't uniform:

- **Leaf scalar, not found:** `required` → error. Else if `default=` set →
  the default raw value is converted as if it had been found. Else the field
  is left at its zero value, no error.
- **Leaf scalar, found but extracted value is `""`:** if `empty=` set → the
  empty-fallback raw value is substituted and proceeds to conversion exactly
  like a found value (see the next bullet for what happens if *that*
  conversion fails). Else → the empty string itself proceeds to conversion
  (a no-op for `string` fields; a conversion error for every other type,
  subject to `ignore` below). `required` is satisfied by presence alone —
  a found-but-blank node does **not** trigger its error.
- **Leaf scalar, found but conversion fails:** `ignore` → field left at its
  zero value, no error. Else → error. This applies uniformly whether the
  converted raw value came from the node itself or from an `empty=`
  fallback.
- **Pointer, not found:** `required` → error. Else if `default=` set → a new
  value is allocated, the default raw value converted into it (conversion
  failure here is itself subject to `ignore`); the pointer is set
  (non-nil) regardless of whether that conversion succeeded, unless it
  returned an error and `ignore` was not set. Else (`required` false and no
  `default`, or default conversion failed but `ignore` was set) → pointer
  left `nil`, no error — except: if `default=` set and conversion failed
  under `ignore`, the pointer ends up **non-nil, pointing at the pointee's
  zero value** (it was allocated, the failed conversion just never wrote to
  it).
- **Pointer, found but extracted value is `""`:** same `empty=` handling as
  the leaf scalar case above — pointer resolution delegates to the same
  leaf conversion once a node is found.
- **Pointer, found but conversion fails:** `ignore` → pointer left `nil`
  (the allocated value is discarded). Else → error.
- **Slice, zero matches:** `required` → error (this only checks *presence of
  at least one match*, not that every element will convert successfully).
  Else → field left `nil`/empty, no error. `default=` is not applied to
  slices.
- **Slice, one element's extracted value is `""`:** unlike `default=`,
  `empty=` **is** applied per element — that element's fallback is
  substituted before conversion, independently of the other matched
  elements.
- **Slice, one element's conversion fails:** `ignore` → that element is
  skipped (the resulting slice is shorter than the match count). Else →
  error, and the whole `Unmarshal` call fails.
- **Nested struct / `goquery.Selection` escape hatch, not found:** `required`
  → error. Else → left at zero value / `nil`, no error. (`default=`,
  `empty=`, and `ignore` don't apply — there's no scalar conversion to
  default, fall back, or ignore.)

## Error Reporting

Errors are built with `fmt.Errorf` and follow a consistent shape:

```text
unhtml: field <FieldName> (selector "<selector>", type <go type>): <reason>
```

Example:

```text
unhtml: field Quantity (selector ".qty", type int): strconv.ParseInt: parsing "abc": invalid syntax
```

```text
unhtml: field Link (selector "a.details", type string): value not found
```

> This is currently the package's one external dependency beyond goquery —
> see [HANDOFF.md](HANDOFF.md) for the open question on whether it stays.

## Performance

Struct tag parsing is memoized per `reflect.Type` in a package-level cache
(`sync.Map`), built once per distinct struct type on first use. Calling
`Unmarshal` repeatedly for many rows against the same struct type does not
re-parse tags each time.

## Example

```go
type Lot struct {
    ID       string    `html:".id" opt:"required"`
    Product  string    `html:".product"`
    Link     string    `html:"a.details" attr:"href" opt:"required"`
    Owner    string    `html:".owner" opt:"default=unknown"`
    Quantity int       `html:".qty" opt:"ignore"`
    Created  time.Time `html:".created" conv:"2006-01-02"`
    Node     *goquery.Selection `html:".raw"`
}
```

## Core Principle

The consumer declares what they want:

```go
type SimpleLot struct {
    BatchID string `html:".batch-id"`
    Product string `html:".product"`
}
```

`unhtml` handles navigation, selection, extraction, conversion, defaults,
validation, and recursion.

## Not Yet Implemented

- **`innerhtml` / `outerhtml` extraction.** Deferred — placement (a new
  dedicated tag vs. an `opt` value vs. an `attr` sentinel) is undecided.
- **`default=` on slice fields.** Not applied; only `required` is checked
  for slices (presence of at least one match).
