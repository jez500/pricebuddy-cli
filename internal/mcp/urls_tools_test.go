// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored tests for the product-url-commands MCP tools: the generated
// tree predates the product-URL link endpoints, so the typed handlers here
// wrap POST /products/{id}/urls and PUT/DELETE /products/{id}/urls/{urlId}
// via makeAPIHandler. See .printing-press-patches.json (id: product-url-commands).

package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	mcpsrv "github.com/mark3labs/mcp-go/server"
)

// mcpURLsCapture records the last request the fake API saw.
type mcpURLsCapture struct {
	mu     sync.Mutex
	method string
	path   string
	body   map[string]any
}

func (c *mcpURLsCapture) record(r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.method = r.Method
	c.path = r.URL.Path
	buf, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(buf, &c.body)
}

func (c *mcpURLsCapture) snapshot() (method, path string, body map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.method, c.path, c.body
}

// newMCPURLsTestServer answers every request with status and responseBody.
func newMCPURLsTestServer(t *testing.T, capture *mcpURLsCapture, status int, responseBody string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capture.record(r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, responseBody)
	}))
}

// callMCPURLsTool invokes a product-url tool handler with args against srv.
func callMCPURLsTool(t *testing.T, srv *httptest.Server, handler mcpsrv.ToolHandlerFunc, args map[string]any) (*mcplib.CallToolResult, error) {
	t.Helper()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir()) // isolate the mcp client config path

	return handler(t.Context(), mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name:      "product-url",
		Arguments: args,
	}})
}

func TestMCPProductsAddURLsTool_PostsURLList(t *testing.T) {
	capture := &mcpURLsCapture{}
	srv := newMCPURLsTestServer(t, capture, 202,
		`{"data":{"queued":[{"url":"https://store.example/widget"}],"skipped":[]},"message":"1 URLs queued"}`)
	defer srv.Close()

	res, err := callMCPURLsTool(t, srv, productsAddURLsHandler(), map[string]any{
		"id":   "7",
		"urls": []any{"https://store.example/widget"},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}

	method, path, body := capture.snapshot()
	if method != "POST" {
		t.Errorf("method = %q, want POST", method)
	}
	if path != "/products/7/urls" {
		t.Errorf("path = %q, want /products/7/urls", path)
	}
	urls, _ := body["urls"].([]any)
	if len(urls) != 1 || urls[0] != "https://store.example/widget" {
		t.Errorf("body urls = %v, want the one link", body["urls"])
	}
	if res.IsError {
		t.Errorf("tool result errored: %v", res.Content)
	}
}

func TestMCPProductsUpdateURLTool_PutsPartialBody(t *testing.T) {
	capture := &mcpURLsCapture{}
	srv := newMCPURLsTestServer(t, capture, 200,
		`{"data":{"id":12,"url":"https://store.example/widget","price_factor":0.8}}`)
	defer srv.Close()

	res, err := callMCPURLsTool(t, srv, productsUpdateURLHandler(), map[string]any{
		"id":           "7",
		"urlId":        "12",
		"price_factor": 0.8,
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}

	method, path, body := capture.snapshot()
	if method != "PUT" {
		t.Errorf("method = %q, want PUT", method)
	}
	if path != "/products/7/urls/12" {
		t.Errorf("path = %q, want /products/7/urls/12", path)
	}
	if body["price_factor"] != 0.8 {
		t.Errorf("body price_factor = %v, want 0.8", body["price_factor"])
	}
	if _, has := body["url"]; has {
		t.Errorf("body = %v, want no url key when it was not supplied", body)
	}
	if res.IsError {
		t.Errorf("tool result errored: %v", res.Content)
	}
}

func TestMCPProductsDeleteURLTool_Delete(t *testing.T) {
	capture := &mcpURLsCapture{}
	srv := newMCPURLsTestServer(t, capture, 204, ``)
	defer srv.Close()

	res, err := callMCPURLsTool(t, srv, productsDeleteURLHandler(), map[string]any{
		"id":    "7",
		"urlId": "12",
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}

	method, path, _ := capture.snapshot()
	if method != "DELETE" {
		t.Errorf("method = %q, want DELETE", method)
	}
	if path != "/products/7/urls/12" {
		t.Errorf("path = %q, want /products/7/urls/12", path)
	}
	if res.IsError {
		t.Errorf("tool result errored: %v", res.Content)
	}
}
