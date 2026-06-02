// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored shared helpers for the price-analytics transcendence commands
// (history, deals, drops, watch, lowest, since). These features are only
// possible because the PriceBuddy /products payload embeds a per-store daily
// price history (price_cache[].history) that no single upstream call exposes in
// an analysis-ready shape.

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jez500/price-buddy-cli/internal/store"
)

// flexFloat tolerates a JSON value that may arrive as a number or as a
// numeric string. Laravel commonly serializes decimal casts as strings, so the
// price fields use this to avoid silently dropping the whole numeric feed.
type flexFloat float64

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		return nil
	}
	s = strings.Trim(s, `"`)
	if s == "" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		// Tolerant: leave the zero value rather than failing the whole decode.
		return nil
	}
	*f = flexFloat(v)
	return nil
}

func (f flexFloat) float() float64 { return float64(f) }

// pbPriceCacheEntry is one tracked URL for a product, with its embedded daily
// price history.
type pbPriceCacheEntry struct {
	URL        string               `json:"url"`
	Price      *flexFloat           `json:"price"`
	UnitPrice  *flexFloat           `json:"unit_price"`
	Trend      string               `json:"trend"`
	StoreID    int                  `json:"store_id"`
	StoreName  string               `json:"store_name"`
	Currency   string               `json:"currency"`
	LastScrape string               `json:"last_scrape"`
	History    map[string]flexFloat `json:"history"`
}

// pbProduct is the subset of a PriceBuddy product the analytics commands need.
type pbProduct struct {
	ID            int                 `json:"id"`
	Title         string              `json:"title"`
	Status        string              `json:"status"`
	CurrentPrice  *flexFloat          `json:"current_price"`
	Favourite     bool                `json:"favourite"`
	NotifyPrice   *flexFloat          `json:"notify_price"`
	NotifyPercent *flexFloat          `json:"notify_percent"`
	PriceCache    []pbPriceCacheEntry `json:"price_cache"`
}

// current returns the product's effective current price. It prefers the
// freshest per-store scraped price (price_cache[].price, lowest across stores)
// because the top-level current_price field is unreliable: PriceBuddy reports 0
// when a product is unavailable and a normalized unit price for products with a
// unit_of_measure. Falls back to current_price, then the latest history point.
func (p pbProduct) current() (float64, bool) {
	best := 0.0
	found := false
	for _, pc := range p.PriceCache {
		if pc.Price != nil {
			if v := pc.Price.float(); v > 0 && (!found || v < best) {
				best, found = v, true
			}
		}
	}
	if found {
		return best, true
	}
	if p.CurrentPrice != nil && p.CurrentPrice.float() > 0 {
		return p.CurrentPrice.float(), true
	}
	pts := p.bestDailySeries()
	if len(pts) > 0 && pts[len(pts)-1].Price > 0 {
		return pts[len(pts)-1].Price, true
	}
	return 0, false
}

func (p pbProduct) notifyPrice() (float64, bool) {
	if p.NotifyPrice != nil {
		return p.NotifyPrice.float(), true
	}
	return 0, false
}

func (p pbProduct) notifyPercent() (float64, bool) {
	if p.NotifyPercent != nil {
		return p.NotifyPercent.float(), true
	}
	return 0, false
}

// pricePoint is a single date/price observation in a flattened series.
type pricePoint struct {
	Date  string  `json:"date"`
	Price float64 `json:"price"`
}

// bestDailySeries merges every store's history for a product into a single
// best-price-per-day series (the lowest observed price across all tracked
// stores on each date), sorted ascending by date.
func (p pbProduct) bestDailySeries() []pricePoint {
	merged := map[string]float64{}
	for _, pc := range p.PriceCache {
		for date, v := range pc.History {
			price := v.float()
			if price <= 0 {
				continue
			}
			if cur, ok := merged[date]; !ok || price < cur {
				merged[date] = price
			}
		}
	}
	return sortedPoints(merged)
}

func sortedPoints(m map[string]float64) []pricePoint {
	pts := make([]pricePoint, 0, len(m))
	for d, v := range m {
		pts = append(pts, pricePoint{Date: d, Price: v})
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].Date < pts[j].Date })
	return pts
}

// priceOnOrBefore returns the most recent observed price at or before the given
// date (YYYY-MM-DD) from an ascending series.
func priceOnOrBefore(pts []pricePoint, date string) (float64, bool) {
	var found float64
	var ok bool
	for _, p := range pts {
		if p.Date <= date {
			found = p.Price
			ok = true
		} else {
			break
		}
	}
	return found, ok
}

func minMaxAvg(pts []pricePoint) (min, max, avg float64) {
	if len(pts) == 0 {
		return 0, 0, 0
	}
	min = pts[0].Price
	max = pts[0].Price
	var sum float64
	for _, p := range pts {
		if p.Price < min {
			min = p.Price
		}
		if p.Price > max {
			max = p.Price
		}
		sum += p.Price
	}
	return min, max, sum / float64(len(pts))
}

const sparkRunes = "▁▂▃▄▅▆▇█"

func sparkline(pts []pricePoint) string {
	if len(pts) == 0 {
		return ""
	}
	min, max, _ := minMaxAvg(pts)
	span := max - min
	var b strings.Builder
	runes := []rune(sparkRunes)
	for _, p := range pts {
		idx := 0
		if span > 0 {
			idx = int((p.Price - min) / span * float64(len(runes)-1))
			if idx < 0 {
				idx = 0
			}
			if idx >= len(runes) {
				idx = len(runes) - 1
			}
		}
		b.WriteRune(runes[idx])
	}
	return b.String()
}

func round2(f float64) float64 {
	return float64(int64(f*100+0.5*sign(f))) / 100
}

func sign(f float64) float64 {
	if f < 0 {
		return -1
	}
	return 1
}

// loadProducts fetches products honoring the framework --data-source flag:
// "local" reads the synced SQLite store; otherwise it fetches live (paging
// through all results) and falls back to the local store on a network error.
func loadProducts(ctx context.Context, flags *rootFlags) ([]pbProduct, string, error) {
	if flags.dataSource == "local" {
		ps, err := loadProductsLocal(ctx)
		return ps, "local", err
	}
	c, err := flags.newClient()
	if err != nil {
		return nil, "", err
	}
	ps, err := fetchProductsLive(ctx, c)
	if err != nil {
		if isNetworkError(err) {
			if local, lerr := loadProductsLocal(ctx); lerr == nil && len(local) > 0 {
				return local, "local", nil
			}
		}
		return nil, "", classifyAPIError(err, flags)
	}
	return ps, "live", nil
}

type productsEnvelope struct {
	Data []pbProduct `json:"data"`
	Meta struct {
		CurrentPage int `json:"current_page"`
		LastPage    int `json:"last_page"`
	} `json:"meta"`
}

func fetchProductsLive(ctx context.Context, c interface {
	Get(context.Context, string, map[string]string) (json.RawMessage, error)
}) ([]pbProduct, error) {
	var all []pbProduct
	for page := 1; page <= 1000; page++ {
		raw, err := c.Get(ctx, "/products", map[string]string{"page": strconv.Itoa(page)})
		if err != nil {
			return nil, err
		}
		var env productsEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			// Tolerate an un-enveloped array (e.g. verify mock servers).
			var bare []pbProduct
			if json.Unmarshal(raw, &bare) == nil {
				return bare, nil
			}
			return nil, fmt.Errorf("parsing products response: %w", err)
		}
		all = append(all, env.Data...)
		if env.Meta.LastPage == 0 || env.Meta.CurrentPage >= env.Meta.LastPage {
			break
		}
	}
	return all, nil
}

func loadProductsLocal(ctx context.Context) ([]pbProduct, error) {
	db, err := store.OpenWithContext(ctx, defaultDBPath("pricebuddy"))
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, qErr := db.DB().QueryContext(ctx, `SELECT data FROM products`)
	if qErr != nil {
		// products typed table absent — fall back to the generic resources table.
		rows, qErr = db.DB().QueryContext(ctx,
			`SELECT data FROM resources WHERE resource_type IN ('products', 'product')`)
		if qErr != nil {
			return nil, qErr
		}
	}
	defer rows.Close()

	var out []pbProduct
	for rows.Next() {
		var data sql.NullString
		if err := rows.Scan(&data); err != nil {
			continue
		}
		var p pbProduct
		if json.Unmarshal([]byte(data.String), &p) == nil {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

// findProduct resolves a product reference that may be a numeric id or a
// case-insensitive title substring.
func findProduct(products []pbProduct, ref string) (pbProduct, bool) {
	if id, err := strconv.Atoi(strings.TrimSpace(ref)); err == nil {
		for _, p := range products {
			if p.ID == id {
				return p, true
			}
		}
	}
	needle := strings.ToLower(strings.TrimSpace(ref))
	for _, p := range products {
		if strings.Contains(strings.ToLower(p.Title), needle) {
			return p, true
		}
	}
	return pbProduct{}, false
}

// emptyProductsMessage is returned to stderr-style notes when no products are
// available, pointing the user at the right next step.
func emptyProductsHint(source string) string {
	if source == "local" {
		return "no products in the local store; run 'pricebuddy sync' first"
	}
	return "no products found"
}
