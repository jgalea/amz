package price

import "testing"

func TestRank(t *testing.T) {
	qs := []AccountQuote{
		{Account: "home", Type: "personal", Market: "es", PriceEUR: 100},
		{Account: "work", Type: "business", Market: "es", PriceEUR: 100, ExVATEUR: 82.64},
		{Account: "dead", Type: "personal", Market: "de", Error: "signed out"},
	}
	got := Rank(qs, true)
	if got[0].Account != "work" || got[0].Effective != 82.64 || got[0].Note == "" {
		t.Errorf("reclaiming business should win: %+v", got[0])
	}
	if got[2].Account != "dead" {
		t.Errorf("unpriced quote must sort last: %+v", got)
	}
	got = Rank(qs, false)
	if got[0].Effective != 100 || got[1].Effective != 100 {
		t.Errorf("without reclaim both cost the shelf price: %+v", got[:2])
	}
	for _, q := range got {
		if q.Type == "business" && q.Note == "" {
			t.Error("business quote without reclaim should say so")
		}
	}
}

func TestCountryName(t *testing.T) {
	for cc, want := range map[string]string{"PT": "Portugal", "es": "Spain", "GB": "United Kingdom", "AT": "Austria", "ZZ": "ZZ"} {
		if got := CountryName(cc); got != want {
			t.Errorf("CountryName(%s) = %q, want %q", cc, got, want)
		}
	}
}

func TestRankDropsExVATAbovePrice(t *testing.T) {
	qs := []AccountQuote{
		{Account: "work", Type: "business", Market: "de", PriceEUR: 146.07, ExVAT: 184.99, ExVATEUR: 184.99},
	}
	got := Rank(qs, true)
	if got[0].Effective != 146.07 || got[0].ExVATEUR != 0 || got[0].Note == "" {
		t.Errorf("an ex-VAT figure above the price must be dropped, with a note: %+v", got[0])
	}
}

func TestRankNoBusinessPrice(t *testing.T) {
	qs := []AccountQuote{
		{Account: "work", Type: "business", Market: "de", PriceEUR: 298},
		{Account: "home", Type: "personal", Market: "de", PriceEUR: 298},
		{Account: "dead", Type: "business", Market: "es", Error: "signed out"},
	}
	for _, reclaim := range []bool{true, false} {
		for _, q := range Rank(qs, reclaim) {
			switch q.Account {
			case "work":
				if !q.NoBusinessPrice() || q.Effective != 298 || q.ExVATEUR != 0 || q.Note != "no business price; you pay the shown price" {
					t.Errorf("reclaim=%v: business page with no ex-VAT price: %+v", reclaim, q)
				}
			case "home":
				if q.NoBusinessPrice() || q.Note != "" {
					t.Errorf("reclaim=%v: a personal account has no business price to miss: %+v", reclaim, q)
				}
			case "dead":
				if q.NoBusinessPrice() || q.Note != "" {
					t.Errorf("reclaim=%v: an errored quote says nothing about price: %+v", reclaim, q)
				}
			}
		}
	}
}
