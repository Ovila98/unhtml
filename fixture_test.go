// Broader, whole-document coverage: the shared mustDocFromFile helper, the
// full-coverage lot type (every tag/directive the package supports, on one
// struct), and integration-style tests that unmarshal realistic slices of
// testdata/lots.html in one shot. These catch interactions between
// directives on a real multi-field struct that isolated single-behavior
// tests (see unhtml_test.go) wouldn't surface, and exercise both slice
// dispatch paths: top-level (unmarshalSlice) and struct-field
// (unmarshalSliceField).
package unhtml

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func mustDocFromFile(t *testing.T, path string) *goquery.Document {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return doc
}

// OuiNon mirrors the HTMLUnmarshaler example from SPEC.md.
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

type lotAddress struct {
	Street string `html:".street"`
	City   string `html:".city"`
	Region string `html:".region"`
}

type lotStep struct {
	Name string `html:".step-name"`
	Date string `html:".step-date"`
}

type lot struct {
	Product      string               `html:".product" opt:"required"`
	BatchID      string               `html:".batch-id" opt:"required"`
	Owner        string               `html:".owner" opt:"default=unknown"`
	Remark       string               `html:".remark" opt:"empty=none"`
	Quantity     int                  `html:".qty" opt:"ignore"`
	Price        float64              `html:".price"`
	Organic      bool                 `html:".organic"`
	Verified     OuiNon               `html:".verified"`
	Discount     *int                 `html:".discount"`
	Created      time.Time            `html:".created" conv:"02/01/2006 15:04"`
	Updated      time.Time            `html:".updated"`
	Location     lotAddress           `html:".location"`
	Tags         []string             `html:".tag"`
	History      []lotStep            `html:".step"`
	NotesRaw     string               `html:".notes" opt:"raw"`
	NotesTrimmed string               `html:".notes"`
	Gallery      []*goquery.Selection `html:".gallery img"`
	Certificate  *goquery.Selection   `html:".certificate"`
	DetailsLink  string               `html:"a.details" attr:"href" opt:"required"`
}

func TestFixtureLots(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	var lots []lot
	if err := Unmarshal(doc.Find("#active-lots .lot"), &lots); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(lots) != 5 {
		t.Fatalf("len(lots) = %d, want 5", len(lots))
	}

	apples := lots[0]
	if apples.Product != "Golden Delicious Apples" || apples.BatchID != "B-2024-1001" {
		t.Errorf("lots[0] identity = %+v", apples)
	}
	if apples.Owner != "Verger de la Colline" {
		t.Errorf("lots[0].Owner = %q", apples.Owner)
	}
	if apples.Quantity != 480 {
		t.Errorf("lots[0].Quantity = %d, want 480", apples.Quantity)
	}
	if apples.Price != 2.35 {
		t.Errorf("lots[0].Price = %v, want 2.35", apples.Price)
	}
	if !apples.Organic {
		t.Error("lots[0].Organic = false, want true")
	}
	if !bool(apples.Verified) {
		t.Error("lots[0].Verified = false, want true")
	}
	if apples.Discount == nil || *apples.Discount != 15 {
		t.Errorf("lots[0].Discount = %v, want pointer to 15", apples.Discount)
	}
	if apples.Created.Format("2006-01-02 15:04") != "2024-09-12 08:30" {
		t.Errorf("lots[0].Created = %v", apples.Created)
	}
	if apples.Updated.IsZero() {
		t.Error("lots[0].Updated is zero")
	}
	if apples.Location != (lotAddress{"Route de la Vallée 12", "Annecy", "Haute-Savoie"}) {
		t.Errorf("lots[0].Location = %+v", apples.Location)
	}
	if len(apples.Tags) != 3 || apples.Tags[2] != "AOP" {
		t.Errorf("lots[0].Tags = %v", apples.Tags)
	}
	if len(apples.History) != 3 || apples.History[0].Name != "Picked" || apples.History[2].Name != "Listed" {
		t.Errorf("lots[0].History = %+v", apples.History)
	}
	if apples.NotesRaw == apples.NotesTrimmed {
		t.Error("lots[0]: raw notes should differ from trimmed notes")
	}
	if strings.TrimSpace(apples.NotesRaw) != apples.NotesTrimmed {
		t.Errorf("lots[0]: TrimSpace(raw) = %q, want trimmed %q", strings.TrimSpace(apples.NotesRaw), apples.NotesTrimmed)
	}
	if len(apples.Gallery) != 2 {
		t.Errorf("lots[0].Gallery length = %d, want 2", len(apples.Gallery))
	}
	if apples.Certificate == nil || strings.TrimSpace(apples.Certificate.Text()) != "organic-eu-2024" {
		t.Errorf("lots[0].Certificate = %v", apples.Certificate)
	}
	if apples.DetailsLink != "/lots/1001" {
		t.Errorf("lots[0].DetailsLink = %q", apples.DetailsLink)
	}

	potatoes := lots[1]
	if potatoes.Owner != "unknown" {
		t.Errorf("lots[1].Owner = %q, want default %q", potatoes.Owner, "unknown")
	}
	if potatoes.Remark != "none" {
		t.Errorf("lots[1].Remark = %q, want empty= fallback %q", potatoes.Remark, "none")
	}
	if potatoes.Discount != nil {
		t.Errorf("lots[1].Discount = %v, want nil", potatoes.Discount)
	}
	if potatoes.Organic {
		t.Error("lots[1].Organic = true, want false")
	}
	if bool(potatoes.Verified) {
		t.Error("lots[1].Verified = true, want false")
	}

	grapes := lots[2]
	if grapes.Quantity != 0 {
		t.Errorf("lots[2].Quantity = %d, want 0 (malformed value ignored)", grapes.Quantity)
	}
	if len(grapes.Gallery) != 0 {
		t.Errorf("lots[2].Gallery length = %d, want 0", len(grapes.Gallery))
	}
	if strings.TrimSpace(grapes.NotesRaw) != grapes.NotesTrimmed {
		t.Error("lots[2]: TrimSpace(raw notes) should equal trimmed notes")
	}
	if !strings.Contains(grapes.NotesRaw, "\n") {
		t.Error("lots[2].NotesRaw should retain its embedded newline")
	}

	tomatoes := lots[3]
	if tomatoes.Discount != nil {
		t.Errorf("lots[3].Discount = %v, want nil", tomatoes.Discount)
	}
	if len(tomatoes.Tags) != 0 {
		t.Errorf("lots[3].Tags = %v, want empty", tomatoes.Tags)
	}
	if len(tomatoes.Gallery) != 3 {
		t.Errorf("lots[3].Gallery length = %d, want 3", len(tomatoes.Gallery))
	}
	if len(tomatoes.History) != 4 {
		t.Errorf("lots[3].History length = %d, want 4", len(tomatoes.History))
	}

	wheat := lots[4]
	if !wheat.Organic {
		t.Error(`lots[4].Organic = false, want true (from "on")`)
	}
	if wheat.Discount == nil || *wheat.Discount != 8 {
		t.Errorf("lots[4].Discount = %v, want pointer to 8", wheat.Discount)
	}
	if len(wheat.Tags) != 3 || len(wheat.History) != 4 {
		t.Errorf("lots[4] Tags/History = %v / %+v", wheat.Tags, wheat.History)
	}
}

func TestFixtureCatalogNestedSliceField(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type catalog struct {
		Active   []lot `html:"#active-lots .lot" opt:"required"`
		Archived []lot `html:"#archived-lots .lot"`
	}

	var c catalog
	if err := Unmarshal(doc.Selection, &c); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(c.Active) != 5 {
		t.Errorf("len(Active) = %d, want 5", len(c.Active))
	}
	if len(c.Archived) != 0 {
		t.Errorf("len(Archived) = %d, want 0", len(c.Archived))
	}
}

func TestFixtureRequiredSliceZeroMatchErrors(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type catalog struct {
		Archived []lot `html:"#archived-lots .lot" opt:"required"`
	}

	var c catalog
	if err := Unmarshal(doc.Selection, &c); err == nil {
		t.Fatal("expected error for required slice field with zero matches")
	}
}

func TestFixtureOptLastEqOnHistorySteps(t *testing.T) {
	doc := mustDocFromFile(t, "testdata/lots.html")

	type row struct {
		FirstStep  string `html:".step-name"`
		SecondStep string `html:".step-name" opt:"eq=1"`
		LastStep   string `html:".step-name" opt:"last"`
	}

	var r row
	if err := Unmarshal(doc.Find("#lot-1001"), &r); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if r.FirstStep != "Picked" || r.SecondStep != "Graded" || r.LastStep != "Listed" {
		t.Errorf("row = %+v, want {Picked Graded Listed}", r)
	}
}
