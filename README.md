# unhtml

[![Go Reference](https://pkg.go.dev/badge/github.com/Ovila98/unhtml.svg)](https://pkg.go.dev/github.com/Ovila98/unhtml)
[![CI](https://github.com/Ovila98/unhtml/actions/workflows/ci.yml/badge.svg)](https://github.com/Ovila98/unhtml/actions/workflows/ci.yml)

> **Note:** this project was largely built through AI-assisted ("vibe
> coding") sessions. Every change was reviewed, tested, and understood by a
> human maintainer before being merged — nothing here is unattended AI
> output. Test coverage stands at 81.2% of statements as of the latest
> review.

Reflection-based HTML unmarshalling for Go, built on
[goquery](https://github.com/PuerkitoBio/goquery). Declare a struct with
`html`/`attr`/`conv`/`opt` tags and extract it from a `*goquery.Selection`
the same way `encoding/json` extracts a struct from JSON.

## Install

```sh
go get github.com/Ovila98/unhtml
```

## Quick example

```go
package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/Ovila98/unhtml"
)

const source = `
<div class="lot">
	<span id="batch-id">B-2024-001</span>
	<h3 class="product">Golden Delicious Apples</h3>
	<a class="details" href="/lots/1001">details</a>
	<span class="owner">Verger de la Colline</span>
</div>
`

type Lot struct {
	ID      string `html:"#batch-id" opt:"required"`
	Product string `html:".product"`
	Link    string `html:"a.details" attr:"href"`
	Owner   string `html:".owner" opt:"default=unknown"`
}

func main() {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(source))
	if err != nil {
		log.Fatal(err)
	}

	var lot Lot
	if err := unhtml.Unmarshal(doc.Find(".lot"), &lot); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%+v\n", lot)
}
```

`unhtml` handles navigation, selection, extraction, conversion, defaults,
and recursion — the consumer only declares what it wants. Scalars,
pointers, nested structs, and slices of any of those are all supported; see
[SPEC.md](SPEC.md) for the complete tag reference.

## Documentation

[SPEC.md](SPEC.md) is the full reference: every `html`/`attr`/`conv`
tag, every `opt` directive (`required`, `default=`, `empty=`, `ignore`,
`raw`, `last`, `eq=`), supported destination types and their conversion
priority, structural resolution rules, and error format.

## License

Apache License 2.0 — see [LICENSE](LICENSE).
