// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored list paging (printing-press patch `list-paging`).
// PriceBuddy's list endpoints are Laravel-paginated: each response is an
// envelope {"data": [...], "meta": {"current_page", "last_page"}, "links":
// {...}} whose meta carries the page cursor. The generated list commands
// sent a single request with no page/per_page params (the CLI's OpenAPI
// snapshot declared none), and resolveReadWithStrategy unwraps the envelope
// before the command sees it — so rows past the API's default 25 were
// invisible and the meta cursor was discarded.
//
// per_page is sent only when the caller passes it: the server default (25)
// is kept so the loop does not hard-code a page size the stores endpoint,
// which enforces no cap, would not share with products (capped at 100).
//
// resolveLaravelPagedRead fetches every page and concatenates the data
// arrays, so a list command returns the full set. It mirrors the auto
// strategy of resolveReadWithStrategy: local data source short-circuits to
// the local store (no paging metadata exists locally), a network failure on
// the first page falls back to the local store, and each fetched page is
// written through to the local cache.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"github.com/jez500/pricebuddy-cli/internal/client"
)

// laravelPagingMaxPages bounds the fetch-all loop so a server reporting a
// runaway last_page cannot pin the CLI forever.
const laravelPagingMaxPages = 1000

// laravelPageEnvelope is the slice of the Laravel envelope the loop needs.
type laravelPageEnvelope struct {
	Data []json.RawMessage `json:"data"`
	Meta struct {
		LastPage int `json:"last_page"`
	} `json:"meta"`
}

// resolveLaravelPagedRead fetches every page of a Laravel-paginated list
// endpoint and returns the concatenated data array. When params already
// carries a page (single-page mode), it delegates to the plain read path.
func resolveLaravelPagedRead(ctx context.Context, c *client.Client, flags *rootFlags, resourceType, path string, params map[string]string, hintWriter io.Writer) (json.RawMessage, DataProvenance, error) {
	if _, hasPage := params["page"]; hasPage || flags.dataSource == "local" {
		return resolveReadWithStrategy(ctx, c, flags, "auto", resourceType, false, path, params, nil, hintWriter)
	}

	all := make([]json.RawMessage, 0, 256)
	for page := 1; page <= laravelPagingMaxPages; page++ {
		pageParams := make(map[string]string, len(params)+1)
		for k, v := range params {
			pageParams[k] = v
		}
		pageParams["page"] = strconv.Itoa(page)

		raw, err := c.GetWithHeaders(ctx, path, pageParams, nil)
		if err != nil {
			if page == 1 && isNetworkError(err) {
				// Mirror the auto strategy: fall back to the local store.
				fallbackData, fallbackProv, fallbackErr := resolveLocal(ctx, flags, hintWriter, resourceType, false, path, params, networkFallbackReason)
				if fallbackErr != nil {
					return nil, DataProvenance{}, fmt.Errorf("API unreachable and no local data. Run 'pricebuddy sync' to enable offline access.\n\nOriginal error: %w", err)
				}
				return fallbackData, attachFreshness(fallbackProv, flags), nil
			}
			return nil, DataProvenance{}, err
		}
		writeThroughCache(ctx, resourceType, raw)

		var env laravelPageEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			if page == 1 {
				// Not the expected envelope (bare array, error body): return as-is.
				return raw, attachFreshness(DataProvenance{Source: "live"}, flags), nil
			}
			// A garbage body mid-loop would silently truncate the result to the
			// pages already fetched — the exact invisibility this patch exists to
			// fix — so refuse it instead.
			return nil, DataProvenance{}, fmt.Errorf("page %d of %s was not the expected paginated envelope", page, path)
		}
		if env.Meta.LastPage <= 0 {
			// Without meta.last_page the loop cannot tell one page from many, so
			// returning page 1 alone would silently truncate the list.
			return nil, DataProvenance{}, fmt.Errorf("page %d of %s had no meta.last_page, so the full list cannot be fetched", page, path)
		}
		all = append(all, env.Data...)
		if page >= env.Meta.LastPage {
			break
		}
	}

	merged, err := json.Marshal(all)
	if err != nil {
		return nil, DataProvenance{}, err
	}
	return merged, attachFreshness(DataProvenance{Source: "live"}, flags), nil
}
