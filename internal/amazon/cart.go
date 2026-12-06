package amazon

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/chromedp/chromedp"
)

func (s Site) CartURL() string {
	return s.Base() + "/gp/cart/view.html"
}

func (s Site) ProductURL(asin string) string {
	return s.Base() + "/dp/" + asin
}

// CartItem is one line in the active part of the basket (not "saved for
// later").
type CartItem struct {
	ASIN     string `json:"asin"`
	Title    string `json:"title"`
	Quantity int    `json:"quantity"`
	Price    string `json:"price,omitempty"`
}

type Cart struct {
	URL      string     `json:"url"`
	Account  string     `json:"signed_in_as,omitempty"`
	Items    []CartItem `json:"items"`
	Subtotal string     `json:"subtotal,omitempty"`
}

// CartAdd is what AddToCart saw on the product page and whether it
// pressed the button. Added means the button was pressed, not that the
// item is in the basket: read the cart back to know that.
type CartAdd struct {
	ASIN         string `json:"asin"`
	Quantity     int    `json:"quantity"`
	Title        string `json:"title,omitempty"`
	Price        string `json:"price,omitempty"`
	PriceBlock   string `json:"price_block,omitempty"`
	Seller       string `json:"seller,omitempty"`
	Delivery     string `json:"delivery,omitempty"`
	Availability string `json:"availability,omitempty"`
	Added        bool   `json:"added"`
	InCart       bool   `json:"in_cart"`
	Note         string `json:"note,omitempty"`
}

var signInGreeting = regexp.MustCompile(`(?i)\b(sign in|identifícate|identifiez-vous|anmelden|accedi|inicia sesión)\b`)

// SignedInAs reads the nav greeting ("Hello, Jean", plus "Account for
// <company>" on Amazon Business) from a rendered page, or returns
// ErrSignedOut when it is a sign-in prompt. Product and cart pages don't
// redirect to sign-in, so this is the check for them.
func SignedInAs(doc *goquery.Document) (string, error) {
	g := ""
	for _, sel := range []string{"#nav-link-accountList-nav-line-1", "#nav-link-accountList .nav-line-1", "#nav-link-yourAccount .nav-line-1"} {
		if g = Text(doc.Find(sel).First()); g != "" {
			break
		}
	}
	if g == "" || signInGreeting.MatchString(g) {
		return g, fmt.Errorf("%w (nav greeting %q)", ErrSignedOut, g)
	}
	if biz := Text(doc.Find(".abnav-accountfor").First()); biz != "" {
		g += ", " + biz
	}
	return g, nil
}

// AddToCart opens the product page, sets the quantity and presses
// "Add to cart". It never goes near checkout.
func AddToCart(ctx context.Context, site Site, asin string, qty int) (CartAdd, error) {
	r := CartAdd{ASIN: asin, Quantity: qty}
	p, err := Load(ctx, site.ProductURL(asin), 20*time.Second, "#add-to-cart-button", "#productTitle")
	if err != nil {
		return r, err
	}
	if IsSignInPage(p.URL) {
		return r, ErrSignedOut
	}
	doc, err := p.Doc()
	if err != nil {
		return r, err
	}
	if _, err := SignedInAs(doc); err != nil {
		return r, err
	}
	r.Title = Text(doc.Find("#productTitle").First())
	r.Price = Text(doc.Find("#corePriceDisplay_desktop_feature_div .priceToPay .a-offscreen, #corePrice_feature_div .priceToPay .a-offscreen").First())
	if r.Price == "" {
		r.Price = Text(doc.Find("#corePrice_feature_div .a-price:not(.a-text-price) .a-offscreen, #corePriceDisplay_desktop_feature_div .a-price:not(.a-text-price) .a-offscreen").First())
	}
	if r.Price == "" {
		r.Price = Text(doc.Find("#corePrice_feature_div .a-offscreen, #corePriceDisplay_desktop_feature_div .a-offscreen").First())
	}
	r.PriceBlock = truncateText(Text(doc.Find("#corePriceDisplay_desktop_feature_div, #corePrice_feature_div").First()), 200)
	r.Seller = truncateText(Text(doc.Find("#merchantInfoFeature_feature_div, #merchant-info").First()), 120)
	r.Delivery = truncateText(Text(doc.Find("#mir-layout-DELIVERY_BLOCK").First()), 160)
	r.Availability = truncateText(Text(doc.Find("#availability").First()), 100)
	if btn := doc.Find("#add-to-cart-button"); btn.Length() == 0 || btn.Is("[disabled], [aria-disabled=true]") || btn.Closest(".a-button-disabled").Length() > 0 {
		r.Note = "no Add to cart button on the page (unavailable, or only offered by other sellers)"
		return r, nil
	}

	clickJS := `(() => {
  const qty = ` + strconv.Itoa(qty) + `;
  if (qty > 1) {
    const q = document.querySelector('select#quantity, input#quantity, select[name="quantity"]');
    if (!q) return "no quantity field";
    if (q.tagName === 'SELECT' && ![...q.options].some(o => o.value === String(qty))) return "quantity " + qty + " is not offered";
    q.value = String(qty);
    q.dispatchEvent(new Event('change', {bubbles: true}));
  }
  const b = document.querySelector('#add-to-cart-button');
  if (!b) return "no Add to cart button";
  b.click();
  return "";
})()`
	var problem string
	if err := chromedp.Run(ctx, chromedp.Evaluate(clickJS, &problem)); err != nil {
		return r, err
	}
	if problem != "" {
		r.Note = problem
		return r, nil
	}
	r.Added = true
	time.Sleep(3 * time.Second)
	return r, nil
}

// RemoveFromCart deletes every active basket line for asin and reports
// how many lines it pressed Delete on. Read the cart back to confirm.
func RemoveFromCart(ctx context.Context, site Site, asin string) (int, error) {
	p, err := Load(ctx, site.CartURL(), 20*time.Second, "#sc-active-cart", "#sc-subtotal-amount-activecart")
	if err != nil {
		return 0, err
	}
	if IsSignInPage(p.URL) {
		return 0, ErrSignedOut
	}
	doc, err := p.Doc()
	if err != nil {
		return 0, err
	}
	if _, err := SignedInAs(doc); err != nil {
		return 0, err
	}
	// One pass: Amazon swaps a deleted line for a "was removed" notice that
	// keeps the data-asin, so a second look would find a line with no
	// Delete control. The caller reads the cart back to confirm.
	js := `(() => {
  const rows = [...document.querySelectorAll('#sc-active-cart [data-asin="` + asin + `"][data-quantity]')]
    .filter(r => !r.parentElement.closest('[data-asin][data-quantity]'));
  const sel = 'input[name^="submit.delete"], [data-feature-id="delete"] input, [data-action="delete"] input, ' +
    'input[data-action="delete-active"], button[data-action="delete"], ' +
    'button[aria-label*="Delete" i], button[aria-label*="Eliminar" i], button[aria-label*="Löschen" i], ' +
    'input[aria-label*="Delete" i], input[aria-label*="Eliminar" i], input[aria-label*="Löschen" i]';
  let n = 0;
  for (const r of rows) { const b = r.querySelector(sel); if (b) { b.click(); n++; } }
  return rows.length ? (n ? String(n) : "no delete control") : "0";
})()`
	var res string
	if err := chromedp.Run(ctx, chromedp.Evaluate(js, &res)); err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(res)
	if err != nil {
		return 0, fmt.Errorf("%s: %s", asin, res)
	}
	if n > 0 {
		time.Sleep(3 * time.Second)
	}
	return n, nil
}

// ReadCart loads the basket and parses its active items.
func ReadCart(ctx context.Context, site Site) (Cart, error) {
	c := Cart{URL: site.CartURL()}
	p, err := Load(ctx, c.URL, 20*time.Second, "#sc-active-cart", "#sc-subtotal-amount-activecart")
	if err != nil {
		return c, err
	}
	if IsSignInPage(p.URL) {
		return c, ErrSignedOut
	}
	doc, err := p.Doc()
	if err != nil {
		return c, err
	}
	who, err := SignedInAs(doc)
	if err != nil {
		return c, err
	}
	c.Account = who
	c.Items, c.Subtotal = ParseCart(doc)
	return c, nil
}

// ParseCart reads the active basket lines and subtotal from a rendered
// cart page.
func ParseCart(doc *goquery.Document) ([]CartItem, string) {
	items := []CartItem{}
	seen := map[string]bool{}
	doc.Find(`#sc-active-cart [data-asin][data-quantity]`).Each(func(_ int, s *goquery.Selection) {
		asin, _ := s.Attr("data-asin")
		if asin == "" || s.ParentsFiltered("[data-asin][data-quantity]").Length() > 0 {
			return
		}
		key := asin
		if id, ok := s.Attr("data-itemid"); ok && id != "" {
			key = id
		}
		if seen[key] {
			return
		}
		seen[key] = true
		it := CartItem{ASIN: asin}
		if q, _ := s.Attr("data-quantity"); q != "" {
			it.Quantity, _ = strconv.Atoi(q)
		}
		it.Title = Text(s.Find(".sc-product-title .a-truncate-full").First())
		if it.Title == "" {
			it.Title = Text(s.Find(".sc-product-title").First())
		}
		it.Price = Text(s.Find(".sc-product-price, .sc-badge-price-to-pay .a-offscreen").First())
		if it.Price == "" {
			if v, ok := s.Attr("data-price"); ok {
				it.Price = v
			}
		}
		items = append(items, it)
	})
	subtotal := Text(doc.Find("#sc-subtotal-amount-activecart").First())
	return items, subtotal
}

func truncateText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// ParseCartArg reads "ASIN" or "ASIN:QTY".
func ParseCartArg(a string) (string, int, error) {
	asin, q, found := strings.Cut(strings.TrimSpace(a), ":")
	asin = strings.ToUpper(asin)
	if !regexp.MustCompile(`^[A-Z0-9]{10}$`).MatchString(asin) {
		return "", 0, fmt.Errorf("%q is not an ASIN", a)
	}
	if !found {
		return asin, 1, nil
	}
	n, err := strconv.Atoi(q)
	if err != nil || n < 1 {
		return "", 0, fmt.Errorf("%q: quantity must be a positive number", a)
	}
	return asin, n, nil
}
