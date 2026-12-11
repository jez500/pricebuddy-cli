// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored tests for the product-url-commands hand patch: the CLI's
// generated tree predates the product-URL link endpoints, so adding, updating
// and deleting a product's shop links had no commands. See
// .printing-press-patches.json (id: product-url-commands).

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// urlsRequestCapture records the last request the fake API saw.
type urlsRequestCapture struct {
	mu     sync.Mutex
	method string
	path   string
	body   map[string]any
	raw    []byte
}

func (c *urlsRequestCapture) record(r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.method = r.Method
	c.path = r.URL.Path
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(r.Body)
	c.raw = buf.Bytes()
	_ = json.Unmarshal(c.raw, &c.body)
}

func (c *urlsRequestCapture) snapshot() (method, path string, body map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.method, c.path, c.body
}

// newURLsTestServer answers every request with the given status and JSON
// body, recording the request in capture.
func newURLsTestServer(t *testing.T, capture *urlsRequestCapture, status int, responseBody string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capture.record(r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, responseBody)
	}))
}

func TestProductsAddURLs_PostsURLList(t *testing.T) {
	capture := &urlsRequestCapture{}
	srv := newURLsTestServer(t, capture, 202,
		`{"data":{"queued":[{"url":"https://store.example/widget"}],"skipped":[]},"message":"1 URLs queued"}`)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir()) // isolate the local sqlite store

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsAddURLsCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"7", "--url", "https://store.example/widget"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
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
		t.Errorf("body urls = %v, want [https://store.example/widget]", body["urls"])
	}
	if len(body) != 1 {
		t.Errorf("body = %v, want only the urls key when no optional flags are set", body)
	}

	var envelope struct {
		Action  string `json:"action"`
		Status  int    `json:"status"`
		Success bool   `json:"success"`
		Data    struct {
			Data struct {
				Queued []map[string]any `json:"queued"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decoding output %q: %v", out.String(), err)
	}
	if envelope.Action != "add-urls" || envelope.Status != 202 || !envelope.Success {
		t.Errorf("envelope = %+v, want action add-urls, status 202, success true", envelope)
	}
	if len(envelope.Data.Data.Queued) != 1 {
		t.Errorf("envelope data.data.queued = %v, want the queued link back", envelope.Data.Data.Queued)
	}
}

func TestProductsAddURLs_SendsOptionalFields(t *testing.T) {
	capture := &urlsRequestCapture{}
	srv := newURLsTestServer(t, capture, 202, `{"data":{"queued":[],"skipped":[]},"message":"0 URLs queued"}`)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir())

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsAddURLsCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"7",
		"--url", "https://a.example/widget", "--url", "https://b.example/widget",
		"--price-factor", "0.8", "--variant", "Small", "--ignore-shipping",
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	_, _, body := capture.snapshot()
	urls, _ := body["urls"].([]any)
	if len(urls) != 2 || urls[0] != "https://a.example/widget" || urls[1] != "https://b.example/widget" {
		t.Errorf("body urls = %v, want both links", body["urls"])
	}
	if body["price_factor"] != 0.8 {
		t.Errorf("body price_factor = %v, want 0.8", body["price_factor"])
	}
	if body["variant"] != "Small" {
		t.Errorf("body variant = %v, want Small", body["variant"])
	}
	if body["ignore_shipping"] != true {
		t.Errorf("body ignore_shipping = %v, want true", body["ignore_shipping"])
	}
}

func TestProductsAddURLs_RequiresAtLeastOneURL(t *testing.T) {
	capture := &urlsRequestCapture{}
	srv := newURLsTestServer(t, capture, 202, `{}`)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir())

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsAddURLsCmd(flags)
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{"7"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected a usage error when no --url is given, got success")
	}
	method, path, _ := capture.snapshot()
	if method != "" || path != "" {
		t.Errorf("no request should be sent, saw %s %s", method, path)
	}
}

func TestProductsUpdateURL_PutsPartialBody(t *testing.T) {
	capture := &urlsRequestCapture{}
	srv := newURLsTestServer(t, capture, 200,
		`{"data":{"id":12,"url":"https://store.example/widget","price_factor":0.8},"message":"URL updated"}`)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir())

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsUpdateURLCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"7", "12", "--price-factor", "0.8"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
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
		t.Errorf("body = %v, want no url key when --url was not set", body)
	}

	var envelope struct {
		Action  string `json:"action"`
		Status  int    `json:"status"`
		Success bool   `json:"success"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decoding output %q: %v", out.String(), err)
	}
	if envelope.Action != "update-url" || envelope.Status != 200 || !envelope.Success {
		t.Errorf("envelope = %+v, want action update-url, status 200, success true", envelope)
	}
}

func TestProductsUpdateURL_RequiresAField(t *testing.T) {
	capture := &urlsRequestCapture{}
	srv := newURLsTestServer(t, capture, 200, `{}`)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir())

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsUpdateURLCmd(flags)
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{"7", "12"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected a usage error when neither --url nor --price-factor is set, got success")
	}
	method, path, _ := capture.snapshot()
	if method != "" || path != "" {
		t.Errorf("no request should be sent, saw %s %s", method, path)
	}
}

func TestProductsUpdateURL_SurfacesScrapeFailure(t *testing.T) {
	capture := &urlsRequestCapture{}
	srv := newURLsTestServer(t, capture, 422,
		`{"message":"Unable to resolve a store or price for this URL","errors":{"url":["Unable to resolve a store or price for this URL"]}}`)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir())

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsUpdateURLCmd(flags)
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{"7", "12", "--url", "https://store.example/sold-out"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected the 422 scrape failure to fail the command, got success")
	}
	if !strings.Contains(err.Error(), "422") {
		t.Errorf("error = %q, want it to carry the 422 status", err.Error())
	}
}

func TestProductsDeleteURL_ReturnsSuccess(t *testing.T) {
	capture := &urlsRequestCapture{}
	srv := newURLsTestServer(t, capture, 204, ``)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir())

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsDeleteURLCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"7", "12"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	method, path, body := capture.snapshot()
	if method != "DELETE" {
		t.Errorf("method = %q, want DELETE", method)
	}
	if path != "/products/7/urls/12" {
		t.Errorf("path = %q, want /products/7/urls/12", path)
	}
	if len(body) != 0 {
		t.Errorf("body = %v, want none", body)
	}

	var envelope struct {
		Action  string `json:"action"`
		Status  int    `json:"status"`
		Success bool   `json:"success"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decoding output %q: %v", out.String(), err)
	}
	if envelope.Action != "delete-url" || envelope.Status != 204 || !envelope.Success {
		t.Errorf("envelope = %+v, want action delete-url, status 204, success true", envelope)
	}
}

func TestProductsDeleteURL_SurfacesNotFound(t *testing.T) {
	capture := &urlsRequestCapture{}
	srv := newURLsTestServer(t, capture, 404, `{}`)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir())

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsDeleteURLCmd(flags)
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{"7", "999"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected the 404 to fail the command, got success")
	}
	if !strings.Contains(err.Error(), "404") {
		t.Errorf("error = %q, want it to carry the 404 status", err.Error())
	}
}

func TestProductURLCommands_AreLeavesUnderProducts(t *testing.T) {
	parent := newProductsCmd(&rootFlags{})

	for _, name := range []string{"add-urls", "update-url", "delete-url"} {
		cmd, _, err := parent.Find([]string{name})
		if err != nil {
			t.Fatalf("finding products %s: %v", name, err)
		}
		if cmd == nil || cmd.Name() != name {
			t.Fatalf("products %s is not registered under products", name)
		}
		if !cmd.Runnable() {
			t.Errorf("products %s must be a runnable leaf, not a parent", name)
		}
		if cmd.Hidden {
			t.Errorf("products %s must be visible in help (leaf commands are not group parents)", name)
		}
		if cmd.Annotations["pp:endpoint"] == "" {
			t.Errorf("products %s must carry a pp:endpoint annotation so the MCP shell-out mirror skips it in favour of the typed tool", name)
		}
	}
}
