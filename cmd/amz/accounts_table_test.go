package main

import (
	"testing"

	"github.com/jgalea/amz/internal/price"
)

func TestAccountTableCells(t *testing.T) {
	delivery := 14.36
	pack := price.AccountQuote{Account: "business", Type: "business", Market: "de", PriceEUR: 298, DeliveryEUR: &delivery}
	pack = price.Rank([]price.AccountQuote{pack}, true)[0]
	single := price.AccountQuote{Account: "business", Type: "business", Market: "es", PriceEUR: 161.62, ExVATEUR: 131.40, DeliveryFree: true}
	single = price.Rank([]price.AccountQuote{single}, true)[0]
	unread := price.AccountQuote{Account: "home", Type: "personal", Market: "es", PriceEUR: 50}

	for _, c := range []struct {
		name, got, want string
	}{
		{"pack ex-VAT", exVATCell(pack), "none"},
		{"pack delivery", deliveryCell(pack), "14.36"},
		{"pack note", accountNote(pack), "no business price; you pay the shown price"},
		{"single ex-VAT", exVATCell(single), "131.40"},
		{"single delivery", deliveryCell(single), "free"},
		{"unparsed delivery", deliveryCell(unread), "unknown"},
		{"personal ex-VAT", exVATCell(unread), "-"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
	if pack.Effective != 298 {
		t.Errorf("pack effective = %v, want the shown 298", pack.Effective)
	}
}
