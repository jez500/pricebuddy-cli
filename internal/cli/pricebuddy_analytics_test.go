// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
)

func TestFlexFloatUnmarshal(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want float64
	}{
		{"number", `12.5`, 12.5},
		{"string number", `"9.99"`, 9.99},
		{"integer", `100`, 100},
		{"null leaves zero", `null`, 0},
		{"garbage leaves zero", `"n/a"`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var f flexFloat
			if err := json.Unmarshal([]byte(tc.in), &f); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if f.float() != tc.want {
				t.Fatalf("got %v want %v", f.float(), tc.want)
			}
		})
	}
}

func mkProduct(t *testing.T, raw string) pbProduct {
	t.Helper()
	var p pbProduct
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("decode product: %v", err)
	}
	return p
}

const sampleProduct = `{
  "id": 1, "title": "iPad", "favourite": true, "current_price": 555,
  "notify_price": 600, "notify_percent": 10,
  "price_cache": [
    {"store_id": 1, "store_name": "Amazon", "price": 555,
     "history": {"2026-03-24": 615, "2026-03-30": 547, "2026-04-28": 555}},
    {"store_id": 2, "store_name": "Other", "price": 560,
     "history": {"2026-03-24": 620, "2026-03-30": 560, "2026-04-28": 560}}
  ]
}`

func TestBestDailySeriesMergesLowestPerDay(t *testing.T) {
	p := mkProduct(t, sampleProduct)
	pts := p.bestDailySeries()
	if len(pts) != 3 {
		t.Fatalf("want 3 merged days, got %d", len(pts))
	}
	// ascending by date
	if pts[0].Date != "2026-03-24" || pts[2].Date != "2026-04-28" {
		t.Fatalf("not sorted ascending: %+v", pts)
	}
	// 2026-03-30 should be the lower of 547 vs 560
	if pts[1].Price != 547 {
		t.Fatalf("want best (lowest) price 547, got %v", pts[1].Price)
	}
}

func TestMinMaxAvg(t *testing.T) {
	pts := []pricePoint{{Price: 10}, {Price: 20}, {Price: 30}}
	min, max, avg := minMaxAvg(pts)
	if min != 10 || max != 30 || avg != 20 {
		t.Fatalf("min/max/avg = %v/%v/%v", min, max, avg)
	}
}

func TestPriceOnOrBefore(t *testing.T) {
	pts := []pricePoint{{Date: "2026-01-01", Price: 100}, {Date: "2026-02-01", Price: 90}, {Date: "2026-03-01", Price: 80}}
	if v, ok := priceOnOrBefore(pts, "2026-02-15"); !ok || v != 90 {
		t.Fatalf("want 90 at 2026-02-15, got %v ok=%v", v, ok)
	}
	if _, ok := priceOnOrBefore(pts, "2025-12-31"); ok {
		t.Fatalf("expected no observation before series start")
	}
}

func TestFindProductByIDAndTitle(t *testing.T) {
	products := []pbProduct{{ID: 1, Title: "Apple iPad"}, {ID: 2, Title: "Coffee Beans"}}
	if p, ok := findProduct(products, "2"); !ok || p.ID != 2 {
		t.Fatalf("id lookup failed: %+v ok=%v", p, ok)
	}
	if p, ok := findProduct(products, "ipad"); !ok || p.ID != 1 {
		t.Fatalf("title substring lookup failed: %+v ok=%v", p, ok)
	}
	if _, ok := findProduct(products, "nonexistent"); ok {
		t.Fatalf("expected no match")
	}
}

func TestSparklineLength(t *testing.T) {
	pts := []pricePoint{{Price: 1}, {Price: 5}, {Price: 3}}
	got := []rune(sparkline(pts))
	if len(got) != 3 {
		t.Fatalf("sparkline rune count = %d, want 3", len(got))
	}
}

func TestNotifyAccessorsNullable(t *testing.T) {
	// Product 9 in the live data has null notify fields.
	p := mkProduct(t, `{"id":9,"title":"x","current_price":50,"notify_price":null,"notify_percent":null}`)
	if _, ok := p.notifyPrice(); ok {
		t.Fatalf("expected notifyPrice absent for null")
	}
	if _, ok := p.notifyPercent(); ok {
		t.Fatalf("expected notifyPercent absent for null")
	}
	if v, ok := p.current(); !ok || v != 50 {
		t.Fatalf("current = %v ok=%v", v, ok)
	}
}
