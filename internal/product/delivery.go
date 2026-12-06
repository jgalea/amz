package product

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var (
	freeRe      = regexp.MustCompile(`(?i)\b(?:free|gratis|gratuit\p{L}*|gr[aá]tis|kostenlos[e]?|kostenfrei)\b`)
	amountRe    = regexp.MustCompile(`(?i)(?:(?:[€£$]|\b(?:EUR|GBP))\s*(\d[\d.,]*\d|\d))|(?:(\d[\d.,]*\d|\d)\s*(?:[€£$]|zł|(?:EUR|GBP|kr)\b))`)
	thresholdRe = regexp.MustCompile(`(?i)(?:^|\s)(?:ab|ab einem|over|above|from|dès|des|a partir de|à partir de|desde|da|sopra|oltre|vanaf|od|powyżej|superiores? a|min\.?|minimum)\s*(?:(?:[€£$]|EUR|GBP)\s*\d|\d[\d.,]*\s*(?:[€£$]|zł|(?:EUR|GBP|kr)\b))`)
)

// ParseDelivery reads the delivery charge out of a delivery message or
// the value of Amazon's data-csa-c-delivery-price attribute. It reports
// free when the message says so, the amount when it names one, and
// neither when it can't tell: unknown is never free, and free text
// that only applies above an order threshold is unknown.
func ParseDelivery(s string) (cost float64, free bool) {
	s = strings.Join(strings.Fields(s), " ")
	fi := freeRe.FindStringIndex(s)
	ai := amountRe.FindStringSubmatchIndex(s)
	if fi != nil && thresholdRe.MatchString(s) {
		return 0, false
	}
	switch {
	case fi != nil && (ai == nil || fi[0] < ai[0]):
		return 0, true
	case ai != nil:
		raw := ""
		if ai[2] >= 0 {
			raw = s[ai[2]:ai[3]]
		} else {
			raw = s[ai[4]:ai[5]]
		}
		if v, ok := Number(raw); ok {
			return v, v == 0
		}
	}
	return 0, false
}

func deliveryCharge(doc *goquery.Document) (float64, bool) {
	slot := doc.Find("#mir-layout-DELIVERY_BLOCK-slot-PRIMARY_DELIVERY_MESSAGE_LARGE")
	if v, ok := slot.Find("[data-csa-c-delivery-price]").First().Attr("data-csa-c-delivery-price"); ok {
		if cost, free := ParseDelivery(v); cost > 0 || free {
			return cost, free
		}
	}
	return ParseDelivery(text(slot))
}
