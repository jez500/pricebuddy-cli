// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored transcendence command: price history time series.

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

type historyView struct {
	Product struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
	} `json:"product"`
	Source  string       `json:"source"`
	Points  []pricePoint `json:"points"`
	Summary struct {
		Count     int     `json:"count"`
		Current   float64 `json:"current"`
		First     float64 `json:"first"`
		Min       float64 `json:"min"`
		Max       float64 `json:"max"`
		Avg       float64 `json:"avg"`
		PctChange float64 `json:"pct_change"`
		Trend     string  `json:"trend"`
		Sparkline string  `json:"sparkline"`
	} `json:"summary"`
}

func newNovelHistoryCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "history <product>",
		Short:       "View a product's full daily price history as a time series with min/max/avg, current, and trend.",
		Long:        "View a product's price over time. Accepts a numeric product id or a title substring. Use this for one product's full curve; use 'since' for a recent cross-product digest.",
		Example:     "  pricebuddy history 1 --agent --select points.date,points.price",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return nil
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a product id or title is required"))
			}
			products, source, err := loadProducts(cmd.Context(), flags)
			if err != nil {
				return err
			}
			p, ok := findProduct(products, args[0])
			if !ok {
				return notFoundErr(fmt.Errorf("no product matched %q", args[0]))
			}

			pts := p.bestDailySeries()
			var view historyView
			view.Product.ID = p.ID
			view.Product.Title = p.Title
			view.Source = source
			view.Points = pts
			view.Summary.Count = len(pts)
			if cur, has := p.current(); has {
				view.Summary.Current = round2(cur)
			}
			if len(pts) > 0 {
				min, max, avg := minMaxAvg(pts)
				view.Summary.First = round2(pts[0].Price)
				view.Summary.Min = round2(min)
				view.Summary.Max = round2(max)
				view.Summary.Avg = round2(avg)
				view.Summary.Sparkline = sparkline(pts)
				last := pts[len(pts)-1].Price
				if view.Summary.Current == 0 {
					view.Summary.Current = round2(last)
				}
				if pts[0].Price > 0 {
					view.Summary.PctChange = round2((last - pts[0].Price) / pts[0].Price * 100)
				}
				switch {
				case last < pts[0].Price:
					view.Summary.Trend = "down"
				case last > pts[0].Price:
					view.Summary.Trend = "up"
				default:
					view.Summary.Trend = "flat"
				}
			}

			if flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain) {
				return flags.printJSON(cmd, view)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s (#%d)\n", p.Title, p.ID)
			if len(pts) == 0 {
				fmt.Fprintln(out, "no price history recorded yet")
				return nil
			}
			fmt.Fprintf(out, "  %s\n", view.Summary.Sparkline)
			fmt.Fprintf(out, "  current %.2f  min %.2f  max %.2f  avg %.2f  (%+.1f%% over %d days, %s)\n",
				view.Summary.Current, view.Summary.Min, view.Summary.Max, view.Summary.Avg,
				view.Summary.PctChange, view.Summary.Count, view.Summary.Trend)
			return nil
		},
	}
	return cmd
}
