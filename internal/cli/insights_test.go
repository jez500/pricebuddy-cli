// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

const insightsFixture = `{"data":{"id":3,"title":"Grey Goose Vodka","current_price":30,
  "insights":{
    "bestPrice":30,"bestStore":"Dan Murphys","hasEnoughData":true,
    "stats":{"lowest":30,"lowestDate":"2026-06-15","lowestStore":"Dan Murphys","highest":96,"highestDate":"2025-07-01","average":93.51,"current":30,"percentVsAverage":-68},
    "percentile":{"beatFraction":0.9859,"percentCheaperThan":99},
    "dealScore":{"score":9.9,"verdictKey":"great","verdict":"Great time to buy","isAllTimeLow":true,"lowConfidence":false},
    "storeShowdown":[{"storeName":"Dan Murphys","currentPrice":30,"isAvailable":true,"winRate":0.3183,"isCheapestToday":true}],
    "seasonality":{"monthlyAverages":[91.97],"cheapestMonths":[6],"hasEnoughData":true},
    "targetTracker":null
  }}}`

// TestInsights_NumericIdFetchesWithInclude verifies the command requests the
// detail endpoint with ?include=insights and surfaces the deal verdict.
func TestInsights_NumericIdFetchesWithInclude(t *testing.T) {
	var gotInclude, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotInclude = r.URL.Query().Get("include")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(insightsFixture))
	}))
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newInsightsCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"3"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	if gotPath != "/products/3" {
		t.Errorf("requested path %q, want /products/3", gotPath)
	}
	if gotInclude != "insights" {
		t.Errorf("include query = %q, want insights", gotInclude)
	}

	var view map[string]any
	if err := json.Unmarshal(out.Bytes(), &view); err != nil {
		t.Fatalf("output not JSON: %v\n%s", err, out.String())
	}
	ins, _ := view["insights"].(map[string]any)
	if ins == nil {
		t.Fatalf("no insights in output: %s", out.String())
	}
	deal, _ := ins["dealScore"].(map[string]any)
	if deal["verdict"] != "Great time to buy" {
		t.Errorf("dealScore.verdict = %v, want 'Great time to buy'", deal["verdict"])
	}
	prod, _ := view["product"].(map[string]any)
	if prod == nil || prod["id"] != float64(3) {
		t.Errorf("product.id = %v, want 3", prod["id"])
	}
}
