// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored transcendence command: favourited watch list.

package cli

import (
	"fmt"
	"math"
	"sort"

	"github.com/spf13/cobra"
)

type watchRow struct {
	ID            int     `json:"id"`
	Title         string  `json:"title"`
	Current       float64 `json:"current_price"`
	NotifyPrice   float64 `json:"notify_price,omitempty"`
	DistanceToHit float64 `json:"distance_to_target,omitempty"`
	PctToHit      float64 `json:"pct_to_target,omitempty"`
	TargetMet     bool    `json:"target_met"`
}

type watchView struct {
	Source string     `json:"source"`
	Count  int        `json:"count"`
	Items  []watchRow `json:"items"`
	Note   string     `json:"note,omitempty"`
}

func newNovelWatchCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "watch",
		Short:       "Review favourited products with current price and distance to each notify target, sorted by closeness to trigger.",
		Long:        "List your favourited products with the current price and how far each is from its notify_price target, sorted so the closest-to-firing (and already-met) items come first.",
		Example:     "  pricebuddy watch --json",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			products, source, err := loadProducts(cmd.Context(), flags)
			if err != nil {
				return err
			}

			items := make([]watchRow, 0)
			for _, p := range products {
				if !p.Favourite {
					continue
				}
				cur, hasCur := p.current()
				row := watchRow{ID: p.ID, Title: p.Title}
				if hasCur {
					row.Current = round2(cur)
				}
				if np, ok := p.notifyPrice(); ok {
					row.NotifyPrice = round2(np)
					if hasCur {
						row.DistanceToHit = round2(cur - np)
						if np > 0 {
							row.PctToHit = round2((cur - np) / np * 100)
						}
						row.TargetMet = cur <= np
					}
				}
				items = append(items, row)
			}
			// Closest-to-trigger first: target met, then smallest positive distance.
			sort.Slice(items, func(i, j int) bool {
				di := items[i].DistanceToHit
				dj := items[j].DistanceToHit
				// Items with no target (NotifyPrice == 0) sink to the bottom.
				if (items[i].NotifyPrice == 0) != (items[j].NotifyPrice == 0) {
					return items[j].NotifyPrice == 0
				}
				return math.Abs(di) < math.Abs(dj) && !(di > 0 && dj <= 0)
			})

			view := watchView{Source: source, Count: len(items), Items: items}
			if len(items) == 0 {
				if len(products) == 0 {
					view.Note = emptyProductsHint(source)
				} else {
					view.Note = "no favourited products; star products in PriceBuddy to build a watch list"
				}
			}

			if flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain) {
				return flags.printJSON(cmd, view)
			}
			out := cmd.OutOrStdout()
			if len(items) == 0 {
				fmt.Fprintln(out, view.Note)
				return nil
			}
			fmt.Fprintf(out, "%d on your watch list:\n", len(items))
			for _, w := range items {
				status := ""
				if w.NotifyPrice > 0 {
					if w.TargetMet {
						status = fmt.Sprintf(" ✓ at/below target %.2f", w.NotifyPrice)
					} else {
						status = fmt.Sprintf(" — %.2f to target %.2f", w.DistanceToHit, w.NotifyPrice)
					}
				}
				fmt.Fprintf(out, "  #%d %s — %.2f%s\n", w.ID, w.Title, w.Current, status)
			}
			return nil
		},
	}
	return cmd
}
