// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored list paging for the MCP tools (printing-press patch
// `list-paging`). PriceBuddy's list endpoints are Laravel-paginated: the
// response envelope carries {"data": [...], "meta": {"current_page",
// "last_page"}, "links": {...}}. The generated products_pagination and
// stores_pagination tools sent a single request with no page/per_page
// params (the CLI's OpenAPI snapshot declared none), so rows past the
// API's default 25 were invisible to agents.
//
// makePaginatedListHandler serves those two tools:
//   - default (no page arg): loop every page and return one bare array,
//     wrapped as {"count", "items"} like the generic GET bare-array path;
//   - page arg set: single request for that page, returning the raw
//     envelope so an agent paging manually can read meta.last_page.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jez500/pricebuddy-cli/internal/cliutil"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// mcpPagingMaxPages bounds the fetch-all loop so a server reporting a
// runaway last_page cannot pin the MCP server forever.
const mcpPagingMaxPages = 1000

type mcpPageEnvelope struct {
	Data []json.RawMessage `json:"data"`
	Meta struct {
		LastPage int `json:"last_page"`
	} `json:"meta"`
}

// makePaginatedListHandler returns an MCP tool handler for a Laravel-paginated
// list endpoint. Args: page (optional, fetch one page), per_page (optional
// page size for either mode).
func makePaginatedListHandler(path string) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		c, err := newMCPClient()
		if err != nil {
			return mcplib.NewToolResultError(err.Error()), nil
		}

		args := req.GetArguments()
		page := mcpIntArg(args, "page")
		perPage := mcpIntArg(args, "per_page")

		if page > 0 {
			params := map[string]string{"page": strconv.Itoa(page)}
			if perPage > 0 {
				params["per_page"] = strconv.Itoa(perPage)
			}
			data, err := c.Get(ctx, path, params)
			if err != nil {
				return mcplib.NewToolResultError(mcpClassifyGetError(err)), nil
			}
			return mcplib.NewToolResultText(string(data)), nil
		}

		all := make([]json.RawMessage, 0, 256)
		for p := 1; p <= mcpPagingMaxPages; p++ {
			params := map[string]string{"page": strconv.Itoa(p)}
			if perPage > 0 {
				params["per_page"] = strconv.Itoa(perPage)
			}
			data, err := c.Get(ctx, path, params)
			if err != nil {
				return mcplib.NewToolResultError(mcpClassifyGetError(err)), nil
			}
			var env mcpPageEnvelope
			if err := json.Unmarshal(data, &env); err != nil {
				if p == 1 {
					// Not the expected envelope (bare array, error body): pass through.
					return mcplib.NewToolResultText(string(data)), nil
				}
				// A garbage body mid-loop would silently truncate the result to the
				// pages already fetched, so refuse it instead.
				return mcplib.NewToolResultError(fmt.Sprintf("page %d of %s was not the expected paginated envelope", p, path)), nil
			}
			if env.Meta.LastPage <= 0 {
				// Without meta.last_page the loop cannot tell one page from many,
				// so returning page 1 alone would silently truncate the list.
				return mcplib.NewToolResultError(fmt.Sprintf("page %d of %s had no meta.last_page, so the full list cannot be fetched", p, path)), nil
			}
			all = append(all, env.Data...)
			if p >= env.Meta.LastPage {
				break
			}
		}

		out, err := json.Marshal(map[string]any{
			"count": len(all),
			"items": all,
		})
		if err != nil {
			return mcplib.NewToolResultError(err.Error()), nil
		}
		return mcplib.NewToolResultText(string(out)), nil
	}
}

// mcpIntArg reads a numeric tool argument; missing or non-positive → 0.
func mcpIntArg(args map[string]any, name string) int {
	if v, ok := args[name].(float64); ok && v > 0 {
		return int(v)
	}
	return 0
}

// mcpClassifyGetError maps a client GET failure to the same agent-facing
// hints makeAPIHandler gives for GET tools (auth hints, not-found,
// rate limit), so list tools fail with advice instead of raw HTTP noise.
func mcpClassifyGetError(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "HTTP 401"):
		return "authentication failed: " + cliutil.SanitizeErrorBody(msg) +
			"\nhint: check your token." +
			"\n      Set it with: export PRICEBUDDY_API_TOKEN=<your-key>" +
			"\n      Run 'pricebuddy doctor' to check auth status."
	case strings.Contains(msg, "HTTP 403"):
		return "permission denied: " + cliutil.SanitizeErrorBody(msg) +
			"\nhint: your credentials are valid but lack access to this resource." +
			"\n      Set it with: export PRICEBUDDY_API_TOKEN=<your-key>" +
			"\n      Run 'pricebuddy doctor' to check auth status."
	case strings.Contains(msg, "HTTP 404"):
		return "not found: " + msg
	case strings.Contains(msg, "HTTP 429"):
		return "rate limited: " + msg
	default:
		return fmt.Sprintf("list fetch failed: %s", msg)
	}
}
