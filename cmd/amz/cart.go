package main

import (
	"errors"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/jgalea/amz/internal/amazon"
	"github.com/jgalea/amz/internal/pull"
)

func init() {
	register("cart", "cart add ASIN[:QTY]... | cart list: put items in the basket and read it back (never checks out)", cartCmd)
}

func cartCmd(args []string) error {
	c := flags("cart", "add ASIN[:QTY]... | list")
	if err := c.parse(args); err != nil {
		return err
	}
	if len(c.args) == 0 || (c.args[0] != "add" && c.args[0] != "list") {
		return fmt.Errorf("usage: amz cart add ASIN[:QTY]... | amz cart list")
	}
	type want struct {
		asin string
		qty  int
	}
	var wants []want
	if c.args[0] == "add" {
		if len(c.args) < 2 {
			return fmt.Errorf("cart add needs at least one ASIN")
		}
		for _, a := range c.args[1:] {
			asin, qty, err := amazon.ParseCartArg(a)
			if err != nil {
				return err
			}
			wants = append(wants, want{asin, qty})
		}
	}
	acct, err := c.one()
	if err != nil {
		return err
	}
	sfs, err := c.storefronts(acct)
	if err != nil {
		return err
	}
	if len(sfs) != 1 {
		return fmt.Errorf("cart works on one storefront; name it with --market")
	}
	site := amazon.Site{TLD: sfs[0].Code}
	s, err := pull.Session(acct, !c.show, 10*time.Minute)
	if err != nil {
		return err
	}
	defer s.Close()

	var adds []amazon.CartAdd
	for i, w := range wants {
		if i > 0 {
			time.Sleep(amazon.Delay)
		}
		r, err := amazon.AddToCart(s.Ctx, site, w.asin, w.qty)
		if err != nil {
			r.Note = err.Error()
			if errors.Is(err, amazon.ErrSignedOut) {
				adds = append(adds, r)
				return reportCart(c.asJSON, adds, amazon.Cart{}, fmt.Errorf("%s on %s is signed out: run `amz login --account %s --market %s`", acct.Name, site.TLD, acct.Name, site.TLD))
			}
		}
		adds = append(adds, r)
	}

	cart, err := amazon.ReadCart(s.Ctx, site)
	if err != nil {
		return reportCart(c.asJSON, adds, cart, err)
	}
	have := map[string]bool{}
	for _, it := range cart.Items {
		have[it.ASIN] = true
	}
	missing := 0
	for i := range adds {
		adds[i].InCart = have[adds[i].ASIN]
		if !adds[i].InCart {
			missing++
		}
	}
	if missing > 0 {
		err = fmt.Errorf("%d of %d items are not in the basket", missing, len(adds))
	}
	return reportCart(c.asJSON, adds, cart, err)
}

func reportCart(asJSON bool, adds []amazon.CartAdd, cart amazon.Cart, err error) error {
	if asJSON {
		out := map[string]any{"cart": cart}
		if adds != nil {
			out["added"] = adds
		}
		if err != nil {
			out["error"] = err.Error()
		}
		emitJSON(out)
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	if len(adds) > 0 {
		fmt.Fprintln(w, "ASIN\tQTY\tPRICE\tIN BASKET\tTITLE\tSELLER\tNOTE")
		for _, a := range adds {
			fmt.Fprintf(w, "%s\t%d\t%s\t%v\t%s\t%s\t%s\n", a.ASIN, a.Quantity, a.Price, a.InCart, truncate(a.Title, 50), truncate(a.Seller, 40), a.Note)
		}
		fmt.Fprintln(w)
	}
	if cart.URL != "" {
		fmt.Fprintf(w, "Basket (%s, %s):\n", cart.URL, cart.Account)
		for _, it := range cart.Items {
			fmt.Fprintf(w, "%s\t%d\t%s\t%s\n", it.ASIN, it.Quantity, it.Price, truncate(it.Title, 70))
		}
		fmt.Fprintf(w, "Subtotal\t\t%s\n", cart.Subtotal)
	}
	w.Flush()
	return err
}
