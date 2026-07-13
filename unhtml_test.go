// Narrow, single-behavior unit tests: one test per tag/directive/structural
// shape (required, default=, ignore, raw, last, eq=, pointer, nested
// struct, slice, escape hatch, ...), each scoped to the smallest fragment
// of testdata/lots.html that exercises it. Ad hoc, minimal structs are used
// per test rather than reusing the full lot type from fixture_test.go, so a
// failure here points at exactly one rule instead of a broad multi-field
// struct. See fixture_test.go for broader, whole-document coverage.
package unhtml

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func TestScalarAndAttr(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Name string `html:".product"`
		Link string `html:"a.details" attr:"href"`
		Qty  int    `html:".qty"`
	}

	var row Row
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if row.Name != "Golden Delicious Apples" {
		t.Errorf("Name = %q, want %q", row.Name, "Golden Delicious Apples")
	}
	if row.Link != "/lots/1001" {
		t.Errorf("Link = %q, want %q", row.Link, "/lots/1001")
	}
	if row.Qty != 480 {
		t.Errorf("Qty = %d, want 480", row.Qty)
	}
}

func TestRequiredMissing(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		ID string `html:".batch-code" opt:"required"` // selector deliberately absent from the fixture
	}

	var row Row
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err == nil {
		t.Fatal("expected error for missing required field, got nil")
	}
}

func TestDefaultFallback(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Owner   string `html:".owner" opt:"default=unknown"`
		Retries int    `html:".retries" opt:"default=3"` // selector deliberately absent from the fixture
	}

	var row Row
	// lot 1002 omits .owner entirely.
	if err := Unmarshal(doc.Find("#lot-1002"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Owner != "unknown" {
		t.Errorf("Owner = %q, want %q", row.Owner, "unknown")
	}
	if row.Retries != 3 {
		t.Errorf("Retries = %d, want 3", row.Retries)
	}
}

func TestOptEmptyFallback(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Remark string `html:".remark" opt:"empty=none"`
	}

	var row Row
	// lot 1002's .remark element is present but has no text.
	if err := Unmarshal(doc.Find("#lot-1002"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Remark != "none" {
		t.Errorf("Remark = %q, want %q", row.Remark, "none")
	}
}

func TestOptEmptyDoesNotOverrideNonEmptyValue(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Owner string `html:".owner" opt:"empty=unknown"`
	}

	var row Row
	// lot 1001's owner is present and non-empty.
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Owner != "Verger de la Colline" {
		t.Errorf("Owner = %q, want the real value untouched", row.Owner)
	}
}

func TestOptEmptyCombinesWithRequired(t *testing.T) {
	// required only checks presence, not emptiness -- a found-but-blank
	// node must satisfy required and still go through the empty= fallback.
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Remark string `html:".remark" opt:"required;empty=none"`
	}

	var row Row
	if err := Unmarshal(doc.Find("#lot-1002"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Remark != "none" {
		t.Errorf("Remark = %q, want %q", row.Remark, "none")
	}
}

func TestOptEmptyFallbackConversionFailureRespectsIgnore(t *testing.T) {
	// The empty= fallback goes through the same conversion step as any
	// other raw value, so a fallback that fails to convert is still
	// subject to ignore, same as default=.
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Remark int `html:".remark" opt:"empty=notanumber;ignore"`
	}

	var row Row
	if err := Unmarshal(doc.Find("#lot-1002"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Remark != 0 {
		t.Errorf("Remark = %d, want 0", row.Remark)
	}
}

func TestIgnoreSuppressesConversionError(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Quantity int `html:".qty" opt:"ignore"`
	}

	var row Row
	// lot 1003's quantity is the deliberately malformed "N/A".
	if err := Unmarshal(doc.Find("#lot-1003"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Quantity != 0 {
		t.Errorf("Quantity = %d, want 0", row.Quantity)
	}
}

func TestOptFirstDirectiveWins(t *testing.T) {
	// required listed first must win over default, even though default is
	// also present, per the "first directive wins" rule.
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Owner string `html:".owner" opt:"required;default=unknown"`
	}

	var row Row
	// lot 1002 omits .owner entirely.
	if err := Unmarshal(doc.Find("#lot-1002"), &row); err == nil {
		t.Fatal("expected error: required should have won over default")
	}
}

func TestOptListIsFullyScanned(t *testing.T) {
	// An unrecognized leading token must not stop the scan before the
	// real "required" directive later in the same ";"-separated list.
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		ID string `html:".batch-code" opt:"unknownFlag;required"` // selector deliberately absent from the fixture
	}

	var row Row
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err == nil {
		t.Fatal("expected error: required (appearing after an unknown token) should still apply")
	}
}

func TestRawSkipsTrim(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Trimmed string `html:".notes"`
		Raw     string `html:".notes" opt:"raw"`
	}

	var row Row
	// lot 1001's notes have deliberate leading/trailing/internal whitespace.
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Trimmed != strings.TrimSpace(row.Trimmed) {
		t.Errorf("Trimmed = %q, should have no leading/trailing whitespace", row.Trimmed)
	}
	if row.Raw == row.Trimmed {
		t.Error("Raw should retain whitespace stripped from Trimmed")
	}
	if strings.TrimSpace(row.Raw) != row.Trimmed {
		t.Errorf("TrimSpace(Raw) = %q, want %q", strings.TrimSpace(row.Raw), row.Trimmed)
	}
}

func TestRawCoexistsWithModeDirective(t *testing.T) {
	// raw is not one of the mutually-exclusive required/default/ignore
	// modes, so it must keep applying even when combined with one of them,
	// regardless of ordering in the ";"-separated list.
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		A string `html:".notes" opt:"raw;required"`
		B string `html:".notes" opt:"required;raw"`
	}

	var row Row
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.A != row.B {
		t.Errorf("A = %q, B = %q, want equal regardless of directive order", row.A, row.B)
	}
	if row.A == strings.TrimSpace(row.A) {
		t.Error("raw should have preserved surrounding whitespace")
	}
}

func TestOptLastPicksLastMatch(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Tag string `html:".tag" opt:"last"`
	}

	var row Row
	// lot 1005 tags: bio, heritage, stone-ground.
	if err := Unmarshal(doc.Find("#lot-1005"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Tag != "stone-ground" {
		t.Errorf("Tag = %q, want %q", row.Tag, "stone-ground")
	}
}

func TestOptEqPicksNthMatch(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Default string `html:".tag"`
		Second  string `html:".tag" opt:"eq=1"`
		FromEnd string `html:".tag" opt:"eq=-1"`
	}

	var row Row
	// lot 1005 tags: bio, heritage, stone-ground.
	if err := Unmarshal(doc.Find("#lot-1005"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Default != "bio" {
		t.Errorf("Default = %q, want %q", row.Default, "bio")
	}
	if row.Second != "heritage" {
		t.Errorf("Second = %q, want %q", row.Second, "heritage")
	}
	if row.FromEnd != "stone-ground" {
		t.Errorf("FromEnd = %q, want %q (eq=-1 should mirror last)", row.FromEnd, "stone-ground")
	}
}

func TestOptPositionModeFirstOccurrenceWins(t *testing.T) {
	// last listed first must win over eq=0, even though eq=0 is also
	// present, per the "first directive in the group wins" rule.
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Tag string `html:".tag" opt:"last;eq=0"`
	}

	var row Row
	// lot 1002 tags: maincrop, washed.
	if err := Unmarshal(doc.Find("#lot-1002"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Tag != "washed" {
		t.Errorf("Tag = %q, want %q (last should have won over eq=0)", row.Tag, "washed")
	}
}

func TestOptEqUnparsableIsIgnored(t *testing.T) {
	// An eq= value that isn't an integer is treated like any other
	// unrecognized directive: ignored, falling back to the first match.
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Tag string `html:".tag" opt:"eq=notanumber"`
	}

	var row Row
	// lot 1002 tags: maincrop, washed.
	if err := Unmarshal(doc.Find("#lot-1002"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Tag != "maincrop" {
		t.Errorf("Tag = %q, want %q (unparsable eq= should fall back to first match)", row.Tag, "maincrop")
	}
}

func TestOptLastEqRejectedOnSliceField(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Tags []string `html:".tag" opt:"last"`
	}

	var row Row
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err == nil {
		t.Fatal("expected error: last/eq= is not applicable to slice fields")
	}
}

func TestPointerField(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Discount *int `html:".discount"`
		Missing  *int `html:".no-such-field"` // selector deliberately absent from the fixture
	}

	var row Row
	// lot 1001 has a discount of 15.
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Discount == nil || *row.Discount != 15 {
		t.Errorf("Discount = %v, want pointer to 15", row.Discount)
	}
	if row.Missing != nil {
		t.Errorf("Missing = %v, want nil", row.Missing)
	}
}

func TestNestedStruct(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Address struct {
		Street string `html:".street"`
		City   string `html:".city"`
	}
	type Item struct {
		Name    string  `html:".product"`
		Address Address `html:".location"`
	}

	var item Item
	if err := Unmarshal(doc.Find("#lot-1001"), &item); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if item.Name != "Golden Delicious Apples" {
		t.Errorf("Name = %q, want %q", item.Name, "Golden Delicious Apples")
	}
	if item.Address.Street != "Route de la Vallée 12" || item.Address.City != "Annecy" {
		t.Errorf("Address = %+v, unexpected", item.Address)
	}
}

func TestSliceOfStructTopLevel(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Step struct {
		Name string `html:".step-name"`
	}

	var steps []Step
	// lot 1005's history: Picked, Dried, Milled, Listed.
	if err := Unmarshal(doc.Find("#lot-1005 .step"), &steps); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(steps) != 4 {
		t.Fatalf("len(steps) = %d, want 4", len(steps))
	}
	want := []string{"Picked", "Dried", "Milled", "Listed"}
	for i, w := range want {
		if steps[i].Name != w {
			t.Errorf("steps[%d].Name = %q, want %q", i, steps[i].Name, w)
		}
	}
}

func TestSliceOfStructPointersTopLevel(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Step struct {
		Name string `html:".step-name"`
	}

	var steps []*Step
	// lot 1002's history: Picked, Listed.
	if err := Unmarshal(doc.Find("#lot-1002 .step"), &steps); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(steps) != 2 || steps[0] == nil || steps[0].Name != "Picked" {
		t.Fatalf("unexpected steps: %+v", steps)
	}
}

func TestSliceFieldOfScalars(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Tags []string `html:".tag"`
	}

	var row Row
	// lot 1001 tags: bio, local, AOP.
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []string{"bio", "local", "AOP"}
	if len(row.Tags) != len(want) {
		t.Fatalf("Tags = %v, want %v", row.Tags, want)
	}
	for i, w := range want {
		if row.Tags[i] != w {
			t.Errorf("Tags[%d] = %q, want %q", i, row.Tags[i], w)
		}
	}
}

func TestSelectionEscapeHatch(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Node *goquery.Selection `html:".certificate"`
	}

	var row Row
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Node == nil {
		t.Fatal("Node = nil, want matched selection")
	}
	if got := strings.TrimSpace(row.Node.Text()); got != "organic-eu-2024" {
		t.Errorf("Node.Text() = %q, want %q", got, "organic-eu-2024")
	}
}

func TestSelectionEscapeHatchSlice(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Items []*goquery.Selection `html:".gallery img"`
	}

	var row Row
	// lot 1004 has three gallery images.
	if err := Unmarshal(doc.Find("#lot-1004"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(row.Items) != 3 {
		t.Fatalf("len(Items) = %d, want 3", len(row.Items))
	}
	if src, _ := row.Items[0].Attr("src"); src != "/img/1004-a.jpg" {
		t.Errorf("Items[0] src = %q, want %q", src, "/img/1004-a.jpg")
	}
}

type pillState int

const (
	pillUnknown pillState = iota
	pillAvailable
	pillReserved
	pillSold
)

func (p *pillState) UnmarshalHTML(raw string) error {
	switch raw {
	case "Available":
		*p = pillAvailable
	case "Reserved":
		*p = pillReserved
	case "Sold":
		*p = pillSold
	default:
		return fmt.Errorf("unknown status %q", raw)
	}
	return nil
}

func TestHTMLUnmarshaler(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Status pillState `html:".status-pill"`
	}

	var row Row
	// lot 1004 is sold.
	if err := Unmarshal(doc.Find("#lot-1004"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Status != pillSold {
		t.Errorf("Status = %v, want %v", row.Status, pillSold)
	}
}

type upperString string

func (u *upperString) UnmarshalText(data []byte) error {
	*u = upperString(strings.ToUpper(string(data)))
	return nil
}

func TestTextUnmarshaler(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Name upperString `html:".product"`
	}

	var row Row
	// lot 1003 is "Muscat Grapes".
	if err := Unmarshal(doc.Find("#lot-1003"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Name != "MUSCAT GRAPES" {
		t.Errorf("Name = %q, want %q", row.Name, "MUSCAT GRAPES")
	}
}

func TestTimeConversion(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Created time.Time `html:".created" conv:"02/01/2006 15:04"`
		Stamp   time.Time `html:".updated"`
	}

	var row Row
	// lot 1003: created "01/09/2024 09:00", updated "2024-09-11T08:20:00Z".
	if err := Unmarshal(doc.Find("#lot-1003"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Created.Format("2006-01-02") != "2024-09-01" {
		t.Errorf("Created = %v, want 2024-09-01", row.Created)
	}
	if row.Stamp.IsZero() {
		t.Error("Stamp should not be zero")
	}
}

func TestBoolConversion(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Catalog struct {
		Organic []bool `html:".organic"`
	}

	var catalog Catalog
	// #active-lots' organic tokens, in document order: yes, n, 1, off, On.
	if err := Unmarshal(doc.Find("#active-lots"), &catalog); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []bool{true, false, true, false, true}
	if len(catalog.Organic) != len(want) {
		t.Fatalf("Organic = %v, want %v", catalog.Organic, want)
	}
	for i, w := range want {
		if catalog.Organic[i] != w {
			t.Errorf("Organic[%d] = %v, want %v", i, catalog.Organic[i], w)
		}
	}
}

func TestUnexportedAndUntaggedFieldsSkipped(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type Row struct {
		Name       string `html:".product"`
		NoTag      string
		unexported string
	}

	var row Row
	if err := Unmarshal(doc.Find("#lot-1001"), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row.Name != "Golden Delicious Apples" || row.NoTag != "" || row.unexported != "" {
		t.Errorf("row = %+v, unexpected", row)
	}
}
