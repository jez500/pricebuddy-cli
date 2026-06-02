// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored transcendence command: recent price drops.

package cli

import (
	"fmt"
	"sort"
	"time"

	"github.com/spf13/cobra"
)

type dropRow struct {
	ID       int     `json:"id"`
	Title    string  `json:"title"`
	Then     float64 `json:"price_then"`
	Now      float64 `json:"price_now"`
	Drop     float64 `json:"drop"`
	DropPct  float64 `json:"drop_pct"`
	ThenDate string  `json:"compared_against"`
}

type dropsView struct {
	Source  string    `json:"source"`
	Days    int       `json:"days"`
	Scanned int       `json:"scanned_products"`
	Count   int       `json:"count"`
	Drops   []dropRow `json:"drops"`
	Note    string    `json:"note,omitempty"`
}

func newNovelDropsCmd(flags *rootFlags) *cobra.Command {
	var days int
	cmd := &cobra.Command{
		Use:         "drops",
		Short:       "Find products whose price fell over the last N days, using embedded history across the whole watch list at once.",
		Long:        "Report tracked products whose best price fell over the last N days, computed from embedded history with no per-product API calls. Use 'deals' for threshold buy-signals instead of time-windowed falls.",
		Example:     "  pricebuddy drops --days 7 --agent",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			if days <= 0 {
				days = 7
			}
			products, source, err := loadProducts(cmd.Context(), flags)
			if err != nil {
				return err
			}
			cutoff := time.Now().UTC().AddDate(0, 0, -days).Format("2006-01-02")

			drops := make([]dropRow, 0)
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
					// No observation before the cutoff — fall back to the first point.
					then = pts[0].Price
				}
				if then <= 0 || now >= then {
					continue
				}
				drop := then - now
				row := dropRow{
					ID:       p.ID,
					Title:    p.Title,
					Then:     round2(then),
					Now:      round2(now),
					Drop:     round2(drop),
					DropPct:  round2(drop / then * 100),
					ThenDate: cutoff,
				}
				drops = append(drops, row)
			}
			sort.Slice(drops, func(i, j int) bool { return drops[i].DropPct > drops[j].DropPct })

			view := dropsView{Source: source, Days: days, Scanned: len(products), Count: len(drops), Drops: drops}
			if len(drops) == 0 {
				if len(products) == 0 {
					view.Note = emptyProductsHint(source)
				} else {
					view.Note = fmt.Sprintf("no price drops in the last %d days", days)
				}
			}

			if flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain) {
				return flags.printJSON(cmd, view)
			}
			out := cmd.OutOrStdout()
			if len(drops) == 0 {
				fmt.Fprintln(out, view.Note)
				return nil
			}
			fmt.Fprintf(out, "%d dropped in the last %d days:\n", len(drops), days)
			for _, d := range drops {
				fmt.Fprintf(out, "  #%d %s — %.2f → %.2f (-%.1f%%)\n", d.ID, d.Title, d.Then, d.Now, d.DropPct)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 7, "Look back this many days when computing the drop")
	return cmd
}
