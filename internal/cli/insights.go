// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// PATCH: Hand-written command for the opt-in product insights exposed via
// GET /api/products/{id}?include=insights (detail-only). The endpoint postdates
// this CLI's generated spec. See .printing-press-patches.json
// (id: product-insights-command).

package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type insightsResponse struct {
	Data struct {
		ID       int             `json:"id"`
		Title    string          `json:"title"`
		Insights json.RawMessage `json:"insights"`
	} `json:"data"`
}

type insightsSummary struct {
	HasEnoughData bool    `json:"hasEnoughData"`
	BestPrice     float64 `json:"bestPrice"`
	BestStore     string  `json:"bestStore"`
	Stats         struct {
		Lowest           float64 `json:"lowest"`
		LowestDate       string  `json:"lowestDate"`
		LowestStore      string  `json:"lowestStore"`
		Highest          float64 `json:"highest"`
		Average          float64 `json:"average"`
		Current          float64 `json:"current"`
		PercentVsAverage float64 `json:"percentVsAverage"`
	} `json:"stats"`
	Percentile struct {
		PercentCheaperThan int `json:"percentCheaperThan"`
	} `json:"percentile"`
	DealScore struct {
		Score         float64 `json:"score"`
		Verdict       string  `json:"verdict"`
		IsAllTimeLow  bool    `json:"isAllTimeLow"`
		LowConfidence bool    `json:"lowConfidence"`
	} `json:"dealScore"`
	StoreShowdown []struct {
		StoreName       string  `json:"storeName"`
		CurrentPrice    float64 `json:"currentPrice"`
		IsAvailable     bool    `json:"isAvailable"`
		WinRate         float64 `json:"winRate"`
		IsCheapestToday bool    `json:"isCheapestToday"`
	} `json:"storeShowdown"`
	TargetTracker *struct {
		Target          float64 `json:"target"`
		Current         float64 `json:"current"`
		Gap             float64 `json:"gap"`
		ProgressPercent int     `json:"progressPercent"`
		HitPercent      int     `json:"hitPercent"`
		LastHitDate     *string `json:"lastHitDate"`
	} `json:"targetTracker"`
	Seasonality struct {
		CheapestMonths []int `json:"cheapestMonths"`
		HasEnoughData  bool  `json:"hasEnoughData"`
	} `json:"seasonality"`
}

func newInsightsCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "insights <product>",
		Short: "Show server-computed price insights for a product: a buy/wait verdict, percentile, store showdown, seasonality and target tracking.",
		Long: "Fetch PriceBuddy's product insights (GET /products/{id}?include=insights): the deal-score verdict ('should I buy now?'), " +
			"how the current price ranks against its own history, per-store win rates, cheapest months, and progress toward your notify target. " +
			"Accepts a numeric product id or a title substring.",
		Example:     "  pricebuddy insights 3\n  pricebuddy insights \"grey goose\" --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:method": "GET", "pp:path": "/products/{id}"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return nil
			}

			idStr, title, err := resolveProductID(cmd, flags, args[0])
			if err != nil {
				return err
			}

			c, err := flags.newClient()
			if err != nil {
				return err
			}
			path := replacePathParam("/products/{id}", "id", idStr)
			data, err := c.Get(cmd.Context(), path, map[string]string{"include": "insights"})
			if err != nil {
				return classifyAPIError(err, flags)
			}

			var resp insightsResponse
			if err := json.Unmarshal(data, &resp); err != nil {
				return fmt.Errorf("parsing insights response: %w", err)
			}
			if title == "" {
				title = resp.Data.Title
			}
			id := resp.Data.ID
			if id == 0 {
				id, _ = strconv.Atoi(idStr)
			}

			if len(resp.Data.Insights) == 0 || string(resp.Data.Insights) == "null" {
				return notFoundErr(fmt.Errorf("no insights for product %d (need more price history)", id))
			}

			if flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain) {
				view := map[string]any{
					"product":  map[string]any{"id": id, "title": title},
					"insights": resp.Data.Insights,
				}
				return flags.printJSON(cmd, view)
			}
			return printInsightsHuman(cmd, id, title, resp.Data.Insights)
		},
	}
}

// resolveProductID turns a numeric id or title substring into a product id.
// Numeric refs skip the local/remote product load entirely.
func resolveProductID(cmd *cobra.Command, flags *rootFlags, ref string) (string, string, error) {
	if n, err := strconv.Atoi(strings.TrimSpace(ref)); err == nil {
		return strconv.Itoa(n), "", nil
	}
	products, _, err := loadProducts(cmd.Context(), flags)
	if err != nil {
		return "", "", err
	}
	p, ok := findProduct(products, ref)
	if !ok {
		return "", "", notFoundErr(fmt.Errorf("no product matched %q", ref))
	}
	return strconv.Itoa(p.ID), p.Title, nil
}

func printInsightsHuman(cmd *cobra.Command, id int, title string, raw json.RawMessage) error {
	var s insightsSummary
	if err := json.Unmarshal(raw, &s); err != nil {
		return printOutputWithFlags(cmd.OutOrStdout(), raw, &rootFlags{})
	}
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%s (#%d)\n", strings.TrimSpace(title), id)
	if !s.HasEnoughData {
		fmt.Fprintln(w, "Not enough price history yet for insights.")
		return nil
	}

	verdict := s.DealScore.Verdict
	extra := []string{fmt.Sprintf("score %.1f/10", s.DealScore.Score)}
	if s.DealScore.IsAllTimeLow {
		extra = append(extra, "all-time low")
	}
	if s.DealScore.LowConfidence {
		extra = append(extra, "low confidence")
	}
	fmt.Fprintf(w, "Verdict: %s  (%s)\n", verdict, strings.Join(extra, ", "))

	fmt.Fprintf(w, "Current: %s  vs avg %s (%+.0f%%), lowest %s",
		money(s.Stats.Current), money(s.Stats.Average), s.Stats.PercentVsAverage, money(s.Stats.Lowest))
	if s.Stats.LowestDate != "" {
		fmt.Fprintf(w, " on %s", s.Stats.LowestDate)
	}
	if s.Stats.LowestStore != "" {
		fmt.Fprintf(w, " (%s)", s.Stats.LowestStore)
	}
	fmt.Fprintf(w, ", highest %s\n", money(s.Stats.Highest))

	fmt.Fprintf(w, "Cheaper than %d%% of its recorded history\n", s.Percentile.PercentCheaperThan)

	if len(s.StoreShowdown) > 0 {
		fmt.Fprintln(w, "Stores:")
		for _, st := range s.StoreShowdown {
			marks := ""
			if st.IsCheapestToday {
				marks += " cheapest-today"
			}
			if !st.IsAvailable {
				marks += " out-of-stock"
			}
			fmt.Fprintf(w, "  %-22s %s  win %.0f%%%s\n", st.StoreName, money(st.CurrentPrice), st.WinRate*100, marks)
		}
	}

	if s.TargetTracker != nil {
		t := s.TargetTracker
		fmt.Fprintf(w, "Target %s: %d%% there (gap %s, hit %d%% of the time", money(t.Target), t.ProgressPercent, money(t.Gap), t.HitPercent)
		if t.LastHitDate != nil && *t.LastHitDate != "" {
			fmt.Fprintf(w, ", last %s", *t.LastHitDate)
		}
		fmt.Fprintln(w, ")")
	}

	if s.Seasonality.HasEnoughData && len(s.Seasonality.CheapestMonths) > 0 {
		names := make([]string, 0, len(s.Seasonality.CheapestMonths))
		for _, m := range s.Seasonality.CheapestMonths {
			if m >= 1 && m <= 12 {
				names = append(names, time.Month(m).String()[:3])
			}
		}
		if len(names) > 0 {
			fmt.Fprintf(w, "Cheapest months: %s\n", strings.Join(names, ", "))
		}
	}
	return nil
}

// money formats a price with up to two decimals, trimming a trailing .00.
func money(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimSuffix(s, ".00")
	return "$" + s
}
