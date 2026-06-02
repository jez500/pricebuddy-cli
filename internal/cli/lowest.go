// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored transcendence command: lowest-ever price.

package cli

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

type storeLow struct {
	StoreID   int     `json:"store_id"`
	StoreName string  `json:"store_name"`
	Lowest    float64 `json:"lowest"`
	LowestOn  string  `json:"lowest_on,omitempty"`
	Current   float64 `json:"current,omitempty"`
}

type lowestView struct {
	Product struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
	} `json:"product"`
	Source      string     `json:"source"`
	Current     float64    `json:"current_price"`
	LowestEver  float64    `json:"lowest_ever"`
	AtLowest    bool       `json:"at_lowest_ever"`
	AboveLowest float64    `json:"above_lowest_by"`
	ByStore     []storeLow `json:"by_store"`
}

func newNovelLowestCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "lowest <product>",
		Short:       "Compute the historical minimum per store and flag whether the current price matches the lowest ever seen.",
		Long:        "Show the lowest price ever recorded for a product (overall and per store) and whether the current price is at that low. Accepts a numeric id or a title substring.",
		Example:     "  pricebuddy lowest 1",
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

			var view lowestView
			view.Product.ID = p.ID
			view.Product.Title = p.Title
			view.Source = source
			if cur, has := p.current(); has {
				view.Current = round2(cur)
			}

			lowestEver := 0.0
			haveLow := false
			for _, pc := range p.PriceCache {
				var sl storeLow
				sl.StoreID = pc.StoreID
				sl.StoreName = pc.StoreName
				if pc.Price != nil {
					sl.Current = round2(pc.Price.float())
				}
				low := 0.0
				lowOn := ""
				first := true
				for date, v := range pc.History {
					price := v.float()
					if price <= 0 {
						continue
					}
					if first || price < low {
						low = price
						lowOn = date
						first = false
					}
				}
				if !first {
					sl.Lowest = round2(low)
					sl.LowestOn = lowOn
					if !haveLow || low < lowestEver {
						lowestEver = low
						haveLow = true
					}
				}
				view.ByStore = append(view.ByStore, sl)
			}
			sort.Slice(view.ByStore, func(i, j int) bool { return view.ByStore[i].Lowest < view.ByStore[j].Lowest })

			if haveLow {
				view.LowestEver = round2(lowestEver)
				if view.Current > 0 {
					view.AboveLowest = round2(view.Current - lowestEver)
					view.AtLowest = view.Current <= lowestEver+0.001
				}
			}

			if flags.asJSON || (!isTerminal(cmd.OutOrStdout()) && !flags.csv && !flags.quiet && !flags.plain) {
				return flags.printJSON(cmd, view)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s (#%d)\n", p.Title, p.ID)
			if !haveLow {
				fmt.Fprintln(out, "no price history recorded yet")
				return nil
			}
			fmt.Fprintf(out, "  current %.2f  lowest-ever %.2f", view.Current, view.LowestEver)
			if view.AtLowest {
				fmt.Fprint(out, "  ✓ at its lowest ever")
			} else {
				fmt.Fprintf(out, "  (%.2f above lowest)", view.AboveLowest)
			}
			fmt.Fprintln(out)
			for _, s := range view.ByStore {
				fmt.Fprintf(out, "    %s: lowest %.2f on %s\n", s.StoreName, s.Lowest, s.LowestOn)
			}
			return nil
		},
	}
	return cmd
}
