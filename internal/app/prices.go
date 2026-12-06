package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/H4fizWasabie/cave-lms/internal/text"
)

// The products the Admin sells, as the prices table keys them, in the order the Prices page lists them.
const (
	caveTextProProduct = "cavetext-pro"
	labPlanProduct     = "lab-plan"
	proPlanProduct     = "pro-plan"

	teachersMonthProduct = "teachers-month" // a month of Teachers Portal Pro (ADR 0029)
	teachersYearProduct  = "teachers-year"  // and a year of it
)

// learnerProducts are the products CAVELMS's Pricing page offers. The Teachers Portal sells its own two on its own pages.
var learnerProducts = []string{caveTextProProduct, labPlanProduct, proPlanProduct}

var products = append(slices.Clone(learnerProducts), teachersMonthProduct, teachersYearProduct)

// storageAddOns are the Storage add-ons, keyed in the prices table too but kept out of products: they are not sold, so
// no Promo, payment link or webhook may name them and the Admin may leave their price at 0, which means no price set.
var storageAddOns = []string{"storage-3gb", "storage-5gb"}

// price is one product's price, Normal price (0 when none) and payment link (empty when none).
type price struct {
	Product           string
	Sen, NormalSen    int
	PaymentLink       string
	PriceIn, NormalIn string // as the Prices form shows them, in RM without the RM, or as the Admin posted them
}

// maxPriceSen bounds a price, so a typo can't ask a Learner for a fortune.
const maxPriceSen = 9999999

// priceOf reads one product's price.
func (a *App) priceOf(ctx context.Context, product string) (price, error) {
	p := price{Product: product}
	err := a.db.QueryRowContext(ctx, `SELECT price_sen, COALESCE(normal_sen, 0), payment_link FROM prices WHERE product = $1`, product).
		Scan(&p.Sen, &p.NormalSen, &p.PaymentLink)
	if err != nil {
		return p, fmt.Errorf("read the %s price: %w", product, err)
	}
	return p, nil
}

// offer is one product as a Learner page offers it: its price, its Normal price crossed out when set, and Buy,
// which opens its payment link or, with none, asks the Learner to contact us.
type offer struct {
	Product, Price, Normal, PaymentLink string // Price and Normal in RM: RM25; Normal empty when none
	Promo, PromoCode                    string // the lowest running public Promo's price in RM, below Price, and its code; empty when none
	Renew                               bool   // Buy reads Renew: the Learner already has the product
}

// offerBenefits are the catalog keys of what each product includes, listed under its price.
var offerBenefits = map[string][]string{
	caveTextProProduct: {"offers.cavetext-pro.unlimited", "offers.cavetext-pro.user", "offers.cavetext-pro.ready", "offers.cavetext-pro.keep"},
	labPlanProduct:     {"offers.lab-plan.build", "offers.lab-plan.deploy", "offers.lab-plan.hosting"},
	proPlanProduct:     {"offers.pro-plan.cavetext", "offers.pro-plan.lab", "offers.pro-plan.deploy", "offers.pro-plan.storage", "offers.pro-plan.cavehost", "offers.pro-plan.both"},
}

// promoBenefits are listed on the COMBO Pro Plan card, shown beside the Pro Plan's while a Promo runs: the Pro Plan's
// benefits, CaveText Pro's Snippets and characters, and the Ebooks and 1 GB the Pro Plan card leaves out.
var promoBenefits = []string{"offers.pro-plan.cavetext", "offers.cavetext-pro.unlimited", "offers.combo.characters", "offers.pro-plan.lab",
	"offers.pro-plan.ebooks", "offers.pro-plan.deploy", "offers.combo.storage", "offers.pro-plan.cavehost", "offers.pro-plan.both"}

// offerHighlights are the few catalog keys of what each product includes that the home page's price strip lists.
var offerHighlights = map[string][]string{
	caveTextProProduct: {"offers.cavetext-pro.unlimited", "offers.cavetext-pro.ready"},
	labPlanProduct:     {"offers.lab-plan.build", "offers.lab-plan.deploy"},
	proPlanProduct:     {"offers.pro-plan.cavetext", "offers.pro-plan.lab", "home.price.cavehost"},
}

// Best is the offer the home page's price strip marks best value: the Pro Plan, which bundles the rest.
func (o offer) Best() bool { return o.Product == proPlanProduct }

func (o offer) Highlights() []string    { return offerHighlights[o.Product] }
func (o offer) Benefits() []string      { return offerBenefits[o.Product] }
func (o offer) PromoBenefits() []string { return promoBenefits }

// offersOf reads the products' prices as offers, in the order given.
func (a *App) offersOf(ctx context.Context, products ...string) ([]offer, error) {
	var offers []offer
	for _, product := range products {
		p, err := a.priceOf(ctx, product)
		if err != nil {
			return nil, err
		}
		o := offer{Product: product, Price: rm(p.Sen), PaymentLink: p.PaymentLink}
		promoSen, promoCode, err := lowestPublicPromo(ctx, a.db, product)
		if err != nil {
			return nil, err
		}
		if promoSen > 0 && promoSen < p.Sen {
			o.Promo, o.PromoCode = rm(promoSen), promoCode
		}
		if p.NormalSen > 0 {
			o.Normal = rm(p.NormalSen)
		}
		offers = append(offers, o)
	}
	return offers, nil
}

type pricesPage struct {
	pageBase
	Prices []price
	AddOns []price // the Storage add-ons' prices, after the products'
}

func (a *App) adminPrices(w http.ResponseWriter, r *http.Request) {
	p := &pricesPage{}
	for _, product := range products {
		pr, err := a.priceOf(r.Context(), product)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		pr.PriceIn = strings.TrimPrefix(rm(pr.Sen), "RM")
		if pr.NormalSen > 0 {
			pr.NormalIn = strings.TrimPrefix(rm(pr.NormalSen), "RM")
		}
		p.Prices = append(p.Prices, pr)
	}
	for _, product := range storageAddOns {
		pr, err := a.priceOf(r.Context(), product)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if pr.Sen > 0 {
			pr.PriceIn = strings.TrimPrefix(rm(pr.Sen), "RM")
		}
		p.AddOns = append(p.AddOns, pr)
	}
	if r.URL.Query().Has("saved") {
		lang, err := a.language(r)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		p.Message = text.T(lang, "admin.common.saved")
	}
	a.render(w, r, http.StatusOK, "admin_prices", p)
}

// savePrices saves every product's and Storage add-on's price at once, or none when any is refused.
func (a *App) savePrices(w http.ResponseWriter, r *http.Request) {
	lang, err := a.language(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	p := &pricesPage{}
	links := map[string]bool{} // the BCL webhook gives the first product whose link matches, so no two may share one
	for _, product := range products {
		pr := price{Product: product,
			PriceIn:     strings.TrimSpace(r.PostFormValue(product + "_price")),
			NormalIn:    strings.TrimSpace(r.PostFormValue(product + "_normal")),
			PaymentLink: strings.TrimSpace(r.PostFormValue(product + "_link"))}
		var ok, normalOK bool
		pr.Sen, ok = parseRM(pr.PriceIn)
		pr.NormalSen, normalOK = parseRM(pr.NormalIn)
		msg := ""
		switch {
		case !ok || pr.Sen > maxPriceSen:
			msg = "prices.err.price"
		case pr.Sen == 0:
			msg = "prices.err.zero"
		case pr.NormalIn != "" && (!normalOK || pr.NormalSen > maxPriceSen):
			msg = "prices.err.normal"
		case pr.NormalIn != "" && pr.NormalSen <= pr.Sen:
			msg = "prices.err.normal-low"
		case pr.PaymentLink != "" && !isWebLink(pr.PaymentLink):
			msg = "prices.err.link"
		case pr.PaymentLink != "" && links[formKey(pr.PaymentLink)]:
			msg = "prices.err.link-shared"
		}
		links[formKey(pr.PaymentLink)] = true
		if msg != "" && p.Error == "" {
			p.Error = text.T(lang, "prices."+product) + ": " + text.T(lang, msg)
		}
		p.Prices = append(p.Prices, pr)
	}
	for _, product := range storageAddOns { // optional: blank saves as 0, no price set
		pr := price{Product: product, PriceIn: strings.TrimSpace(r.PostFormValue(product + "_price"))}
		if pr.PriceIn != "" {
			var ok bool
			if pr.Sen, ok = parseRM(pr.PriceIn); !ok || pr.Sen > maxPriceSen {
				if p.Error == "" {
					p.Error = text.T(lang, "prices."+product) + ": " + text.T(lang, "prices.err.price")
				}
			}
		}
		p.AddOns = append(p.AddOns, pr)
	}
	if p.Error != "" {
		a.render(w, r, http.StatusUnprocessableEntity, "admin_prices", p)
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err == nil {
		defer tx.Rollback()
		for _, pr := range p.Prices {
			if _, err = tx.ExecContext(r.Context(), `UPDATE prices SET price_sen = $2, normal_sen = NULLIF($3, 0), payment_link = $4 WHERE product = $1`,
				pr.Product, pr.Sen, pr.NormalSen, pr.PaymentLink); err != nil {
				break
			}
		}
		for i := 0; err == nil && i < len(p.AddOns); i++ {
			_, err = tx.ExecContext(r.Context(), `UPDATE prices SET price_sen = $2 WHERE product = $1`, p.AddOns[i].Product, p.AddOns[i].Sen)
		}
		if err == nil {
			err = tx.Commit()
		}
	}
	if err != nil {
		a.serverError(w, r, fmt.Errorf("save prices: %w", err))
		return
	}
	http.Redirect(w, r, "/admin/prices?saved", http.StatusSeeOther)
}

// storageAddOn is one Storage add-on as the Pricing page shows it: Price in RM, empty while the Admin has set none.
type storageAddOn struct{ Product, Price string }

// pricing is the public Pricing page: the three products the Admin sells, as offers, and the Storage add-ons.
func (a *App) pricing(w http.ResponseWriter, r *http.Request) {
	offers, err := a.offersOf(r.Context(), learnerProducts...)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var addOns []storageAddOn
	for _, product := range storageAddOns {
		p, err := a.priceOf(r.Context(), product)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		add := storageAddOn{Product: product}
		if p.Sen > 0 {
			add.Price = rm(p.Sen)
		}
		addOns = append(addOns, add)
	}
	learner, err := a.currentLearner(r)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if learner != nil { // CaveText Pro running: its Buy reads Renew, as on /cavetext
		var pro bool
		if err := a.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM cavetext_pro_periods pp
			WHERE pp.learner_id = $1 AND `+activePeriodSQL+`)`, learner.ID).Scan(&pro); err != nil {
			a.serverError(w, r, err)
			return
		}
		for i := range offers {
			offers[i].Renew = pro && offers[i].Product == caveTextProProduct
		}
	}
	a.render(w, r, http.StatusOK, "pricing", &struct {
		pageBase
		Offers []offer
		AddOns []storageAddOn
		Pro    offer // the comparison's CAVELMS column
	}{pageBase: pageBase{Learner: learner}, Offers: offers, AddOns: addOns, Pro: offers[slices.Index(learnerProducts, proPlanProduct)]})
}
