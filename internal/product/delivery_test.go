package product

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestParseDelivery(t *testing.T) {
	cases := []struct {
		in   string
		cost float64
		free bool
	}{
		{"€10.93", 10.93, false},
		{"€10.93 delivery Tuesday, 1 December", 10.93, false},
		{"10,96 € de envío", 10.96, false},
		{"EUR 14,36 Lieferung", 14.36, false},
		{"FREE", 0, true},
		{"FREE delivery Tuesday, 1 December", 0, true},
		{"Envío GRATIS el martes", 0, true},
		{"Kostenlose Lieferung Dienstag", 0, true},
		{"Livraison GRATUITE mardi", 0, true},
		{"Spedizione GRATUITA martedì", 0, true},
		{"Entrega GRÁTIS terça-feira", 0, true},
		{"FREE delivery on orders over €25", 0, false},
		{"Gratis ab 29 €", 0, false},
		{"FREE delivery from 2 December", 0, true},
		{"Consegna GRATUITA da 3 dicembre", 0, true},
		{"fastest", 0, false},
		{"", 0, false},
		{"Delivery Tuesday, 1 December", 0, false},
	}
	for _, c := range cases {
		cost, free := ParseDelivery(c.in)
		if cost != c.cost || free != c.free {
			t.Errorf("ParseDelivery(%q) = %v, %v; want %v, %v", c.in, cost, free, c.cost, c.free)
		}
	}
}

func deliveryDoc(t *testing.T, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// The delivery block as amazon.de renders it for a signed-in account
// with a Portuguese address.
const paidDelivery = `<div id="deliveryBlockMessage"><div id="mir-layout-DELIVERY_BLOCK"><div class="a-spacing-base" id="mir-layout-DELIVERY_BLOCK-slot-PRIMARY_DELIVERY_MESSAGE_LARGE"><span data-csa-c-type="element" data-csa-c-delivery-price="€10.93" data-csa-c-delivery-type="delivery" data-csa-c-delivery-benefit-program-id="paid_shipping"> €10.93 delivery <span class="a-text-bold">Tuesday, 1 December</span> </span></div><div class="a-spacing-base" id="mir-layout-DELIVERY_BLOCK-slot-SECONDARY_DELIVERY_MESSAGE_LARGE"><span data-csa-c-delivery-price="fastest"> Or fastest delivery <span class="a-text-bold">Monday, 30 November</span>. Order within 6 hrs</span></div></div></div>`

const freeDelivery = `<div id="deliveryBlockMessage"><div id="mir-layout-DELIVERY_BLOCK"><div id="mir-layout-DELIVERY_BLOCK-slot-PRIMARY_DELIVERY_MESSAGE_LARGE"><span data-csa-c-delivery-price="FREE" data-csa-c-delivery-type="delivery"> FREE delivery <span class="a-text-bold">Tuesday, 1 December</span> </span></div></div></div>`

func TestDeliveryChargeFromBlock(t *testing.T) {
	if cost, free := deliveryCharge(deliveryDoc(t, paidDelivery)); cost != 10.93 || free {
		t.Errorf("paid block = %v, %v; want 10.93, not free", cost, free)
	}
	if cost, free := deliveryCharge(deliveryDoc(t, freeDelivery)); cost != 0 || !free {
		t.Errorf("free block = %v, %v; want free", cost, free)
	}
}

func TestDeliveryChargeFallsBackToText(t *testing.T) {
	doc := deliveryDoc(t, `<div id="mir-layout-DELIVERY_BLOCK-slot-PRIMARY_DELIVERY_MESSAGE_LARGE"><span>Kostenlose Lieferung <b>Dienstag</b></span></div>`)
	if cost, free := deliveryCharge(doc); cost != 0 || !free {
		t.Errorf("text fallback = %v, %v; want free", cost, free)
	}
}

func TestDeliveryChargeUnknownIsNotFree(t *testing.T) {
	for name, html := range map[string]string{
		"no block":      `<div id="dp"></div>`,
		"unreadable":    `<div id="mir-layout-DELIVERY_BLOCK-slot-PRIMARY_DELIVERY_MESSAGE_LARGE"><span data-csa-c-delivery-price="fastest">Delivery Tuesday</span></div>`,
		"empty primary": `<div id="mir-layout-DELIVERY_BLOCK-slot-PRIMARY_DELIVERY_MESSAGE_LARGE"></div>`,
	} {
		if cost, free := deliveryCharge(deliveryDoc(t, html)); cost != 0 || free {
			t.Errorf("%s = %v, %v; unknown must not read as free", name, cost, free)
		}
	}
}

func TestParseDeliveryEdgeCases(t *testing.T) {
	cases := []struct {
		in   string
		cost float64
		free bool
	}{
		{"Gratis ab 29 €", 0, false},
		{"Livraison GRATUITE dès 35 €", 0, false},
		{"Envío gratis a partir de 29 €", 0, false},
		{"Spedizione gratuita sopra 29 €", 0, false},
		{"Entrega grátis desde 40 €", 0, false},
		{"Kostenlose Lieferung ab EUR 29", 0, false},
		{"€0.00", 0, true},
		{"0,00 € de envío", 0, true},
		{"Livraison GRATUITE", 0, true},
		{"Frais de port gratuits", 0, true},
		{"Livraisons gratuites mardi", 0, true},
		{"EUR 14,36 Lieferung", 14.36, false},
		{"eur 14,36 Lieferung", 14.36, false},
		{"14,36 EUR Lieferung", 14.36, false},
		{"14,36 eur Lieferung", 14.36, false},
		{"Europe 5 days", 0, false},
		{"5 eurozone days", 0, false},
	}
	for _, c := range cases {
		cost, free := ParseDelivery(c.in)
		if cost != c.cost || free != c.free {
			t.Errorf("ParseDelivery(%q) = %v, %v; want %v, %v", c.in, cost, free, c.cost, c.free)
		}
	}
}

func TestDeliveryJSONDistinguishesStates(t *testing.T) {
	zero, paid := 0.0, 10.93
	cases := map[string]struct {
		p    Product
		want string
	}{
		"unknown": {Product{}, `"delivery_cost":null,"delivery_free":false`},
		"free":    {Product{DeliveryCost: &zero, DeliveryFree: true}, `"delivery_cost":0,"delivery_free":true`},
		"paid":    {Product{DeliveryCost: &paid}, `"delivery_cost":10.93,"delivery_free":false`},
	}
	for name, c := range cases {
		b, err := json.Marshal(c.p)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), c.want) {
			t.Errorf("%s: %s lacks %s", name, b, c.want)
		}
	}
}
