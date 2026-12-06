package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jgalea/amz/internal/price"
)

func TestDeliveryCell(t *testing.T) {
	paid := 10.93
	cases := []struct {
		name string
		q    price.AccountQuote
		cell string
		json string
	}{
		{"unknown", price.AccountQuote{}, "unknown", `"delivery_eur":null,"delivery_free":false`},
		{"free", price.AccountQuote{DeliveryFree: true}, "free", `"delivery_free":true`},
		{"paid", price.AccountQuote{DeliveryEUR: &paid}, "10.93", `"delivery_eur":10.93,"delivery_free":false`},
	}
	for _, c := range cases {
		if got := deliveryCell(c.q); got != c.cell {
			t.Errorf("%s cell = %q; want %q", c.name, got, c.cell)
		}
		b, err := json.Marshal(c.q)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), c.json) {
			t.Errorf("%s: %s lacks %s", c.name, b, c.json)
		}
	}
}
