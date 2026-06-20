// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestMetaExtract_PostsURLAndReturnsData verifies the command POSTs the URL
// to /meta-extraction and surfaces the extracted fields in the agent envelope.
func TestMetaExtract_PostsURLAndReturnsData(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"title":"Widget","price":35,"image":"https://x/i.jpg","description":null,"availability":"in_stock","store":{}}}`))
	}))
	defer srv.Close()

	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newMetaExtractCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"https://example.com/p"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	if gotMethod != http.MethodPost || gotPath != "/meta-extraction" {
		t.Errorf("server got %s %s, want POST /meta-extraction", gotMethod, gotPath)
	}
	if gotBody["url"] != "https://example.com/p" {
		t.Errorf("server got url=%v, want the supplied URL", gotBody["url"])
	}

	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	if env["success"] != true {
		t.Errorf("envelope success=%v, want true; got %s", env["success"], out.String())
	}
	data, _ := env["data"].(map[string]any)
	inner, _ := data["data"].(map[string]any)
	if inner["title"] != "Widget" {
		t.Errorf("data.title=%v, want Widget; got %s", inner["title"], out.String())
	}
}

// TestMetaExtract_StoreFileMerged verifies a --store-file JSON is sent as the
// `store` override alongside the URL.
func TestMetaExtract_StoreFileMerged(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &gotBody)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"title":"T","price":1,"image":null,"description":null,"availability":null,"store":{}}}`))
	}))
	defer srv.Close()

	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")

	dir := t.TempDir()
	storeFile := dir + "/store.json"
	if err := os.WriteFile(storeFile, []byte(`{"settings":{"scraper_service":"http"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newMetaExtractCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"https://example.com/p", "--store-file", storeFile})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	store, ok := gotBody["store"].(map[string]any)
	if !ok {
		t.Fatalf("body has no store object: %v", gotBody)
	}
	settings, _ := store["settings"].(map[string]any)
	if settings["scraper_service"] != "http" {
		t.Errorf("store.settings.scraper_service=%v, want http", settings["scraper_service"])
	}
}

// TestMetaExtract_NoArgsPrintsHelp verifies a bare invocation prints help
// instead of attempting a request.
func TestMetaExtract_NoArgsPrintsHelp(t *testing.T) {
	flags := &rootFlags{}
	cmd := newMetaExtractCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.String(), "meta-extract") {
		t.Errorf("expected help output mentioning the command, got: %s", out.String())
	}
}
