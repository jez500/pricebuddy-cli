// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// PATCH: Hand-written commands for a product's shop links (URLs): adding
// (wraps the existing POST /products/{id}/urls), and updating and deleting
// individual links through the PUT/DELETE /products/{id}/urls/{urlId}
// endpoints. The CLI's generated tree predates all three operations. See
// .printing-press-patches.json (id: product-url-commands).

package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// errAtLeastOneURL is checked before any request is sent, so a bare
// invocation fails fast with a usage error instead of a 422 round-trip.
var errAtLeastOneURL = usageErr(errors.New("at least one --url is required"))

func newProductsAddURLsCmd(flags *rootFlags) *cobra.Command {
	var urls []string
	var priceFactor float64
	var variant string
	var ignoreShipping bool

	cmd := &cobra.Command{
		Use:   "add-urls <id>",
		Short: "Add shop links (URLs) to a product; each is queued for scraping.",
		Example: "  pricebuddy products add-urls 7 --url https://store.example/widget\n" +
			"  pricebuddy products add-urls 7 --url https://a.example/w --url https://b.example/w --price-factor 0.8",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"pp:endpoint": "products.add-urls", "pp:method": "POST", "pp:path": "/products/{id}/urls"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(urls) == 0 {
				return errAtLeastOneURL
			}
			if dryRunOK(flags) {
				return nil
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			path := replacePathParam("/products/{id}/urls", "id", args[0])
			body := map[string]any{"urls": urls}
			if cmd.Flags().Changed("price-factor") {
				body["price_factor"] = priceFactor
			}
			if cmd.Flags().Changed("variant") {
				body["variant"] = variant
			}
			if cmd.Flags().Changed("ignore-shipping") {
				body["ignore_shipping"] = ignoreShipping
			}
			data, status, err := c.PostWithParams(cmd.Context(), path, map[string]string{}, body)
			if err != nil {
				return classifyAPIError(err, flags)
			}
			return emitMutationEnvelope(cmd, flags, "add-urls", "products", path, status, data)
		},
	}

	cmd.Flags().StringSliceVar(&urls, "url", nil, "Shop link to add (repeat the flag for several)")
	cmd.Flags().Float64Var(&priceFactor, "price-factor", 1, "Multiplier applied to this link's scraped prices")
	cmd.Flags().StringVar(&variant, "variant", "", "Variant tracked on the link, e.g. size \"Small\" across stores")
	cmd.Flags().BoolVar(&ignoreShipping, "ignore-shipping", false, "Exclude shipping costs added by the store")

	return cmd
}

// errNothingToUpdate guards update-url against an empty body: the API's
// request requires at least one of url or price_factor, so fail fast
// client-side instead of a 422 round-trip.
var errNothingToUpdate = usageErr(errors.New("nothing to update: pass --url, --price-factor, or both"))

func newProductsUpdateURLCmd(flags *rootFlags) *cobra.Command {
	var url string
	var priceFactor float64

	cmd := &cobra.Command{
		Use:   "update-url <id> <urlId>",
		Short: "Update one shop link's address or price factor; a new address is scraped (up to 30 s) and prices are recalculated.",
		Example: "  pricebuddy products update-url 7 12 --url https://store.example/widget-v2\n" +
			"  pricebuddy products update-url 7 12 --price-factor 0.8",
		Args:        cobra.ExactArgs(2),
		Annotations: map[string]string{"pp:endpoint": "products.update-url", "pp:method": "PUT", "pp:path": "/products/{id}/urls/{urlId}"},
		RunE: func(cmd *cobra.Command, args []string) error {
			hasURL := cmd.Flags().Changed("url")
			hasFactor := cmd.Flags().Changed("price-factor")
			if !hasURL && !hasFactor {
				return errNothingToUpdate
			}
			if dryRunOK(flags) {
				return nil
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			path := replacePathParam("/products/{id}/urls/{urlId}", "id", args[0])
			path = replacePathParam(path, "urlId", args[1])
			body := map[string]any{}
			if hasURL {
				body["url"] = url
			}
			if hasFactor {
				body["price_factor"] = priceFactor
			}
			data, status, err := c.PutWithParams(cmd.Context(), path, map[string]string{}, body)
			if err != nil {
				return classifyAPIError(err, flags)
			}
			return emitMutationEnvelope(cmd, flags, "update-url", "products", path, status, data)
		},
	}

	cmd.Flags().StringVar(&url, "url", "", "New shop link address; the new page is scraped, which can take up to 30 s")
	cmd.Flags().Float64Var(&priceFactor, "price-factor", 1, "Multiplier applied to this link's scraped prices")

	return cmd
}

func newProductsDeleteURLCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "delete-url <id> <urlId>",
		Short:       "Delete one shop link; its recorded prices are deleted too and the product's price cache is refreshed.",
		Example:     "  pricebuddy products delete-url 7 12",
		Args:        cobra.ExactArgs(2),
		Annotations: map[string]string{"pp:endpoint": "products.delete-url", "pp:method": "DELETE", "pp:path": "/products/{id}/urls/{urlId}"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			path := replacePathParam("/products/{id}/urls/{urlId}", "id", args[0])
			path = replacePathParam(path, "urlId", args[1])
			data, status, err := c.DeleteWithParams(cmd.Context(), path, map[string]string{})
			if err != nil {
				return classifyDeleteError(err, flags)
			}
			return emitMutationEnvelope(cmd, flags, "delete-url", "products", path, status, data)
		},
	}

	return cmd
}
