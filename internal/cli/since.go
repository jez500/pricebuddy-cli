// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored transcendence command: cross-product price-move digest.

package cli

import (
	"fmt"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"github.com/jez500/price-buddy-cli/internal/cliutil"
)

type moverRow struct {
	ID        int     `json:"id"`
	Title     string  `json:"title"`
	Then      float64 `json:"price_then"`
	Now       float64 `json:"price_now"`
	Change    float64 `json:"change"`
	ChangePct float64 `json:"change_pct"`
}

type sinceView struct {
	Source      string     `json:"source"`
	Window      string     `json:"window"`
	Since       string     `json:"since"`
	Scanned     int        `json:"scanned_products"`
	Down        int        `json:"down"`
	Up          int        `json:"up"`
	Flat        int        `json:"flat"`
	BiggestDrop *moverRow  `json:"biggest_drop,omitempty"`
	BiggestRise *moverRow  `json:"biggest_rise,omitempty"`
	Movers      []moverRow `json:"movers"`
	Note        string     `json:"note,omitempty"`
}

func newNovelSinceCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "since [duration]",
		Short:       "Digest of price moves across all tracked products since a time window (e.g. 7d, 2w).",
		Long:        "Summarize price moves across every tracked product since a time window (default 7d). Reports counts up/down/flat plus the biggest mover each way. Use 'history' for one product's full curve.",
		Example:     "  pricebuddy since 7d --agent",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			window := "7d"
			if len(args) > 0 {
				window = args[0]
			}
			dur, err := cliutil.ParseDurationLoose(window)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("invalid duration %q: %w", window, err))
			}
			cutoff := time.Now().UTC().Add(-dur).Format("2006-01-02")

			products, source, err := loadProducts(cmd.Context(), flags)
			if err != nil {
				return err
			}

			movers := make([]moverRow, 0)
			view := sinceView{Source: source, Window: window, Since: cutoff, Scanned: len(products)}
			for _, p := range products {
				pts := p.bestDailySeries()
				if len(pts) == 0 {
					continue
				}
				now := pts[len(pts)-1].Price
				if cur, ok := p.current(); ok {
					now = cur
				}
				then, ok := priceOnOrBefore(pts, cutoff)
				if !ok {
					then = pts[0].Price
				}
				if then <= 0 {
					continue
				}
				change := now - then
				switch {
				case change < 0:
					view.Down++
				case change > 0:
					view.Up++
				default:
					view.Flat++
					continue
				}
				movers = append(movers, moverRow{
					ID:        p.ID,
					Title:     p.Title,
					Then:      round2(then),
					Now:       round2(now),
					Change:    round2(change),
					ChangePct: round2(change / then * 100),
				})
			}
			sort.Slice(movers, func(i, j int) bool { return movers[i].ChangePct < movers[j].ChangePct })
			view.Movers = movers
			if len(movers) > 0 {
				low := movers[0]
				high := movers[len(movers)-1]
				if low.Change < 0 {
					view.BiggestDrop = &low
				}
				if high.Change > 0 {
					view.BiggestRise = &high
				}
			} else if len(products) == 0 {
				view.Note = emptyProductsHint(source)
			} else {
				view.Note = fmt.Sprintf("no price moves since %s", cutoff)
			}

			if flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain) {
				return flags.printJSON(cmd, view)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Since %s (%s): %d down, %d up, %d flat\n", cutoff, window, view.Down, view.Up, view.Flat)
			if view.BiggestDrop != nil {
				fmt.Fprintf(out, "  biggest drop: #%d %s %.2f → %.2f (%.1f%%)\n",
					view.BiggestDrop.ID, view.BiggestDrop.Title, view.BiggestDrop.Then, view.BiggestDrop.Now, view.BiggestDrop.ChangePct)
			}
			if view.BiggestRise != nil {
				fmt.Fprintf(out, "  biggest rise: #%d %s %.2f → %.2f (+%.1f%%)\n",
					view.BiggestRise.ID, view.BiggestRise.Title, view.BiggestRise.Then, view.BiggestRise.Now, view.BiggestRise.ChangePct)
			}
			if view.Note != "" {
				fmt.Fprintln(out, view.Note)
			}
			return nil
		},
	}
	return cmd
}
