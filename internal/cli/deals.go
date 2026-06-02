// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored transcendence command: products currently on sale.

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

type dealRow struct {
	ID            int      `json:"id"`
	Title         string   `json:"title"`
	Current       float64  `json:"current_price"`
	NotifyPrice   float64  `json:"notify_price,omitempty"`
	NotifyPercent float64  `json:"notify_percent,omitempty"`
	HistoryHigh   float64  `json:"history_high,omitempty"`
	PctOffHigh    float64  `json:"pct_off_high,omitempty"`
	BelowTargetBy float64  `json:"below_target_by,omitempty"`
	Reasons       []string `json:"reasons"`
}

type dealsView struct {
	Source string    `json:"source"`
	Count  int       `json:"count"`
	Deals  []dealRow `json:"deals"`
	Note   string    `json:"note,omitempty"`
}

func newNovelDealsCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "deals",
		Short:       "Surface tracked products whose current price is at or below their notify_price / notify_percent threshold.",
		Long:        "List tracked products that are on sale right now: the current price is at or below your notify_price target, or it is at least notify_percent below its own historical high. Use 'drops' for time-windowed falls instead of threshold buy-signals.",
		Example:     "  pricebuddy deals --agent",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			products, source, err := loadProducts(cmd.Context(), flags)
			if err != nil {
				return err
			}

			deals := make([]dealRow, 0)
			for _, p := range products {
				cur, hasCur := p.current()
				if !hasCur {
					continue
				}
				var reasons []string
				row := dealRow{ID: p.ID, Title: p.Title, Current: round2(cur)}

				if np, ok := p.notifyPrice(); ok {
					row.NotifyPrice = round2(np)
					if cur <= np {
						row.BelowTargetBy = round2(np - cur)
						reasons = append(reasons, "at or below notify_price target")
					}
				}
				if npct, ok := p.notifyPercent(); ok {
					row.NotifyPercent = round2(npct)
					_, high, _ := minMaxAvg(p.bestDailySeries())
					if high > 0 {
						pctOff := (high - cur) / high * 100
						row.HistoryHigh = round2(high)
						row.PctOffHigh = round2(pctOff)
						if pctOff >= npct {
							reasons = append(reasons, fmt.Sprintf("%.0f%% off its historical high (>= %.0f%% target)", pctOff, npct))
						}
					}
				}
				if len(reasons) > 0 {
					row.Reasons = reasons
					deals = append(deals, row)
				}
			}
			sort.Slice(deals, func(i, j int) bool {
				if deals[i].PctOffHigh != deals[j].PctOffHigh {
					return deals[i].PctOffHigh > deals[j].PctOffHigh
				}
				return deals[i].BelowTargetBy > deals[j].BelowTargetBy
			})

			view := dealsView{Source: source, Count: len(deals), Deals: deals}
			if len(deals) == 0 {
				if len(products) == 0 {
					view.Note = emptyProductsHint(source)
				} else {
					view.Note = "nothing is on sale right now"
				}
			}

			if flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain) {
				return flags.printJSON(cmd, view)
			}
			out := cmd.OutOrStdout()
			if len(deals) == 0 {
				fmt.Fprintln(out, view.Note)
				return nil
			}
			fmt.Fprintf(out, "%d on sale:\n", len(deals))
			for _, d := range deals {
				fmt.Fprintf(out, "  #%d %s — %.2f", d.ID, d.Title, d.Current)
				if d.BelowTargetBy > 0 {
					fmt.Fprintf(out, " (%.2f below target)", d.BelowTargetBy)
				} else if d.PctOffHigh > 0 {
					fmt.Fprintf(out, " (%.0f%% off high)", d.PctOffHigh)
				}
				fmt.Fprintln(out)
			}
			return nil
		},
	}
	return cmd
}
