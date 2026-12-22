// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// PATCH: Hand-authored typed MCP tools for a product's shop links (URLs),
// wrapping POST /products/{id}/urls and PUT/DELETE
// /products/{id}/urls/{urlId} via the generated makeAPIHandler. The CLI's
// OpenAPI snapshot predates these endpoints. The cobra commands this mirrors
// (products add-urls/update-url/delete-url) carry pp:endpoint annotations,
// so the cobratree shell-out walker skips them in favour of these typed
// tools. See .printing-press-patches.json (id: product-url-commands).

package mcp

import (
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// productsAddURLsHandler wraps POST /products/{id}/urls: queues each link
// for scraping, returning the queued and skipped lists.
func productsAddURLsHandler() server.ToolHandlerFunc {
	return makeAPIHandler("POST", "/products/{id}/urls", false, false, nil, []mcpParamBinding{
		{PublicName: "id", WireName: "id", Location: "path"},
		{PublicName: "urls", WireName: "urls", Location: "body"},
		{PublicName: "price_factor", WireName: "price_factor", Location: "body"},
		{PublicName: "variant", WireName: "variant", Location: "body"},
		{PublicName: "ignore_shipping", WireName: "ignore_shipping", Location: "body"},
	}, []string{"id"})
}

// productsUpdateURLHandler wraps PUT /products/{id}/urls/{urlId}: a partial
// body of url and/or price_factor; a changed url is scraped (up to 30 s).
func productsUpdateURLHandler() server.ToolHandlerFunc {
	return makeAPIHandler("PUT", "/products/{id}/urls/{urlId}", false, false, nil, []mcpParamBinding{
		{PublicName: "id", WireName: "id", Location: "path"},
		{PublicName: "urlId", WireName: "urlId", Location: "path"},
		{PublicName: "url", WireName: "url", Location: "body"},
		{PublicName: "price_factor", WireName: "price_factor", Location: "body"},
	}, []string{"id", "urlId"})
}

// productsDeleteURLHandler wraps DELETE /products/{id}/urls/{urlId}: 204,
// the link's recorded prices are deleted too.
func productsDeleteURLHandler() server.ToolHandlerFunc {
	return makeAPIHandler("DELETE", "/products/{id}/urls/{urlId}", false, false, nil, []mcpParamBinding{
		{PublicName: "id", WireName: "id", Location: "path"},
		{PublicName: "urlId", WireName: "urlId", Location: "path"},
	}, []string{"id", "urlId"})
}

// registerProductURLTools registers the typed shop-link tools on s.
func registerProductURLTools(s *server.MCPServer) {
	s.AddTool(
		mcplib.NewTool("products_add_urls",
			mcplib.WithDescription("Add shop links (URLs) to a product; each is queued for scraping. Required: id, urls. Optional: price_factor, variant, ignore_shipping. Returns the queued links and any skipped ones with reasons (invalid, duplicate or existing). Requires the product:update ability (products_urls_manage capability)."),
			mcplib.WithString("id", mcplib.Required(), mcplib.Description("Product id")),
			mcplib.WithArray("urls", mcplib.Required(), mcplib.WithStringItems(mcplib.Description("Shop link URLs to add"))),
			mcplib.WithNumber("price_factor", mcplib.Description("Multiplier applied to the links' scraped prices")),
			mcplib.WithString("variant", mcplib.Description("Variant tracked on the links, e.g. size \"Small\" across stores")),
			mcplib.WithBoolean("ignore_shipping", mcplib.Description("Exclude shipping costs added by the store")),
			mcplib.WithDestructiveHintAnnotation(false),
			mcplib.WithOpenWorldHintAnnotation(true),
		),
		productsAddURLsHandler(),
	)
	s.AddTool(
		mcplib.NewTool("products_update_url",
			mcplib.WithDescription("Update one shop link's address or price factor; send at least one of url or price_factor. A new url is scraped, which can take up to 30 s, and stored prices are recalculated before the response. Required: id, urlId. Requires the product:update ability (products_urls_manage capability)."),
			mcplib.WithString("id", mcplib.Required(), mcplib.Description("Product id")),
			mcplib.WithString("urlId", mcplib.Required(), mcplib.Description("Link id")),
			mcplib.WithString("url", mcplib.Description("New shop link address; the new page is scraped, which can take up to 30 s")),
			mcplib.WithNumber("price_factor", mcplib.Description("Multiplier applied to the link's scraped prices")),
			mcplib.WithDestructiveHintAnnotation(true),
			mcplib.WithOpenWorldHintAnnotation(true),
		),
		productsUpdateURLHandler(),
	)
	s.AddTool(
		mcplib.NewTool("products_delete_url",
			mcplib.WithDescription("Delete one shop link. Its recorded prices are deleted too and the product's price cache is refreshed. Required: id, urlId. Requires the product:update ability (products_urls_manage capability)."),
			mcplib.WithString("id", mcplib.Required(), mcplib.Description("Product id")),
			mcplib.WithString("urlId", mcplib.Required(), mcplib.Description("Link id")),
			mcplib.WithDestructiveHintAnnotation(true),
			mcplib.WithOpenWorldHintAnnotation(true),
		),
		productsDeleteURLHandler(),
	)
}
