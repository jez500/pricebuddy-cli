// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored tests for the list-paging hand patch on the MCP side: the
// generated products_pagination and stores_pagination tools sent a single
// request with no page/per_page params, so rows past the API's default 25
// were invisible to agents.

package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

// newMCPPagingTestServer serves a Laravel-shaped paginated list of `total`
// items, `perPage` per page (defaulting to 25 like the API), and records
// every request's query string.
func newMCPPagingTestServer(t *testing.T, total, defaultPerPage int, queries *[]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*queries = append(*queries, r.URL.RawQuery)

		perPage := defaultPerPage
		if v := r.URL.Query().Get("per_page"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				perPage = n
			}
		}
		page := 1
		if v := r.URL.Query().Get("page"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				page = n
			}
		}

		lastPage := (total + perPage - 1) / perPage
		if lastPage < 1 {
			lastPage = 1
		}
		start := (page-1)*perPage + 1
		end := page * perPage
		if end > total {
			end = total
		}

		items := []string{}
		if start <= total {
			for id := start; id <= end; id++ {
				items = append(items, fmt.Sprintf(`{"id":%d,"title":"Item %d"}`, id, id))
			}
		}
		body := fmt.Sprintf(`{"data":[%s],"meta":{"current_page":%d,"last_page":%d,"per_page":%d,"total":%d},"links":{"first":"?page=1","last":"?page=%d"}}`,
			joinComma(items), page, lastPage, perPage, total, lastPage)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
}

func joinComma(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}

// callMCPListTool invokes a paginated list tool handler with args against
// srv. The handler is the one RegisterTools wires for products_pagination and
// stores_pagination; the registration itself is compile-checked glue.
func callMCPListTool(t *testing.T, srv *httptest.Server, path string, args map[string]any) (*mcplib.CallToolResult, error) {
	t.Helper()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir()) // isolate the mcp client config path

	return makePaginatedListHandler(path)(t.Context(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name:      "list",
		Arguments: args,
	}})
}

func TestMCPPaginationTool_LoopsAllPagesByDefault(t *testing.T) {
	var queries []string
	srv := newMCPPagingTestServer(t, 27, 25, &queries)
	defer srv.Close()

	res, err := callMCPListTool(t, srv, "/products", map[string]any{})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %s", resText(res))
	}

	var out struct {
		Items []map[string]any `json:"items"`
		Count int              `json:"count"`
	}
	if err := json.Unmarshal([]byte(resText(res)), &out); err != nil {
		t.Fatalf("decoding result %q: %v", resText(res), err)
	}
	if len(out.Items) != 27 || out.Count != 27 {
		t.Errorf("got count=%d items=%d, want all 27", out.Count, len(out.Items))
	}
	if len(queries) != 2 {
		t.Errorf("expected one request per page (2 pages), saw queries %v", queries)
	}
}

func TestMCPPaginationTool_PageArgFetchesOnePage(t *testing.T) {
	var queries []string
	srv := newMCPPagingTestServer(t, 27, 25, &queries)
	defer srv.Close()

	res, err := callMCPListTool(t, srv, "/stores", map[string]any{"page": float64(2), "per_page": float64(10)})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %s", resText(res))
	}
	if len(queries) != 1 || queries[0] != "page=2&per_page=10" {
		t.Errorf("expected exactly one request page=2&per_page=10, saw %v", queries)
	}

	var out struct {
		Data []map[string]any `json:"data"`
		Meta struct {
			LastPage int `json:"last_page"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(resText(res)), &out); err != nil {
		t.Fatalf("decoding result %q: %v", resText(res), err)
	}
	if len(out.Data) != 10 {
		t.Errorf("got %d items, want the 10 items of page 2", len(out.Data))
	}
	if out.Meta.LastPage != 3 {
		t.Errorf("meta.last_page = %d, want 3 (manual paging needs the cursor)", out.Meta.LastPage)
	}
}

func resText(res *mcplib.CallToolResult) string {
	if len(res.Content) == 0 {
		return ""
	}
	if tc, ok := res.Content[0].(mcplib.TextContent); ok {
		return tc.Text
	}
	return ""
}

func TestMCPPaginationTool_GarbageMidLoopPageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Query().Get("page") == "2" {
			_, _ = w.Write([]byte("<html>502 Bad Gateway</html>"))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":1,"title":"a"}],"meta":{"current_page":1,"last_page":2},"links":{}}`))
	}))
	defer srv.Close()

	res, err := callMCPListTool(t, srv, "/products", map[string]any{})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if !res.IsError {
		t.Fatal("a garbage page mid-loop must surface a tool error, not silent partial results")
	}
	if !strings.Contains(resText(res), "page 2") {
		t.Errorf("error should name the offending page, got: %s", resText(res))
	}
}

func TestMCPPaginationTool_MissingLastPageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":1,"title":"a"}],"links":{}}`))
	}))
	defer srv.Close()

	res, err := callMCPListTool(t, srv, "/products", map[string]any{})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if !res.IsError {
		t.Fatal("an envelope without meta.last_page must surface a tool error, not one silent page")
	}
	if !strings.Contains(resText(res), "last_page") {
		t.Errorf("error should name meta.last_page, got: %s", resText(res))
	}
}
