package amazon

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

const cartHTML = `<html><body>
<div id="sc-active-cart">
  <div data-asin="B0AAAAAAA1" data-itemid="i1" data-quantity="2" data-price="26.19">
    <div data-asin="B0AAAAAAA1" data-quantity="2"></div>
    <span class="sc-product-title"><span class="a-truncate-full">Filament Purple</span></span>
    <span class="sc-product-price">26,19 €</span>
  </div>
  <div data-asin="B0AAAAAAA2" data-itemid="i2" data-quantity="1" data-price="9.50">
    <span class="sc-product-title">Glue</span>
  </div>
</div>
<div id="sc-saved-cart">
  <div data-asin="B0SAVED0001" data-itemid="s1" data-quantity="1"></div>
</div>
<span id="sc-subtotal-amount-activecart"> 61,88 € </span>
</body></html>`

func TestParseCart(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(cartHTML))
	if err != nil {
		t.Fatal(err)
	}
	items, subtotal := ParseCart(doc)
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2 (saved-for-later and the nested duplicate excluded): %+v", len(items), items)
	}
	if items[0].ASIN != "B0AAAAAAA1" || items[0].Quantity != 2 || items[0].Title != "Filament Purple" || items[0].Price != "26,19 €" {
		t.Errorf("first item wrong: %+v", items[0])
	}
	if items[1].Title != "Glue" || items[1].Price != "9.50" {
		t.Errorf("second item wrong: %+v", items[1])
	}
	if subtotal != "61,88 €" {
		t.Errorf("subtotal %q", subtotal)
	}
}

func TestParseCartArg(t *testing.T) {
	for _, c := range []struct {
		in   string
		asin string
		qty  int
		bad  bool
	}{
		{"b0df7kw54x", "B0DF7KW54X", 1, false},
		{"B0DF7KW54X:3", "B0DF7KW54X", 3, false},
		{"B0DF7KW54X:0", "", 0, true},
		{"short", "", 0, true},
	} {
		asin, qty, err := ParseCartArg(c.in)
		if (err != nil) != c.bad || asin != c.asin || qty != c.qty {
			t.Errorf("%q: got %q %d %v", c.in, asin, qty, err)
		}
	}
}

func TestSignInGreeting(t *testing.T) {
	for _, g := range []string{"Hola, Identifícate", "Hello, sign in", "Hallo, anmelden"} {
		if !signInGreeting.MatchString(g) {
			t.Errorf("%q should read as signed out", g)
		}
	}
	if signInGreeting.MatchString("Hola, Jean") || signInGreeting.MatchString("Hello, Identification Ltd") {
		t.Error("a name read as signed out")
	}
}

func TestSignedInAs(t *testing.T) {
	for _, c := range []struct {
		html, want string
		out        bool
	}{
		{`<a id="nav-link-accountList"><span id="nav-link-accountList-nav-line-1">Hola, Jean</span></a>`, "Hola, Jean", false},
		{`<a id="nav-link-yourAccount"><span class="nav-line-1">Hello, J</span><span class="nav-line-2"><span class="abnav-accountfor">Account for Acme</span></span></a>`, "Hello, J, Account for Acme", false},
		{`<a id="nav-link-accountList"><span id="nav-link-accountList-nav-line-1">Hola, Identifícate</span></a>`, "", true},
		{`<div>no nav at all</div>`, "", true},
	} {
		doc, _ := goquery.NewDocumentFromReader(strings.NewReader(c.html))
		got, err := SignedInAs(doc)
		if (err != nil) != c.out || (!c.out && got != c.want) {
			t.Errorf("%s: got %q %v", c.html, got, err)
		}
	}
}
