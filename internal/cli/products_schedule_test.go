// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// scheduleTestServer returns a server that answers the read-modify-write pair:
// GET /products/{id} yields the current title/image, PUT captures the body.
func scheduleTestServer(t *testing.T, putBody *map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"id":4,"title":"Whiskey","image":"https://x/i.jpg","paused":false,"refresh_interval":null,"notify_in_stock":false}}`))
		case http.MethodPut:
			data, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(data, putBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"id":4,"title":"Whiskey","image":"https://x/i.jpg"}}`))
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	}))
}

func TestProductsPause_ReadsThenPutsPausedTrue(t *testing.T) {
	var put map[string]any
	srv := scheduleTestServer(t, &put)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsPauseCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"4"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if put["paused"] != true {
		t.Errorf("PUT body paused=%v, want true (body=%v)", put["paused"], put)
	}
	if put["title"] != "Whiskey" || put["image"] != "https://x/i.jpg" {
		t.Errorf("PUT must echo required title/image; got title=%v image=%v", put["title"], put["image"])
	}
}

func TestProductsResume_PutsPausedFalse(t *testing.T) {
	var put map[string]any
	srv := scheduleTestServer(t, &put)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsResumeCmd(flags)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{"4"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if put["paused"] != false {
		t.Errorf("PUT body paused=%v, want false", put["paused"])
	}
}

func TestProductsSetInterval_PutsSeconds(t *testing.T) {
	var put map[string]any
	srv := scheduleTestServer(t, &put)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsSetIntervalCmd(flags)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{"4", "3600"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if put["refresh_interval"] != float64(3600) {
		t.Errorf("refresh_interval=%v, want 3600", put["refresh_interval"])
	}
}

func TestProductsSetInterval_ClearSendsNull(t *testing.T) {
	var put map[string]any
	srv := scheduleTestServer(t, &put)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsSetIntervalCmd(flags)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{"4", "--clear"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	v, present := put["refresh_interval"]
	if !present || v != nil {
		t.Errorf("refresh_interval should be explicit null, got present=%v value=%v", present, v)
	}
}

func TestProductsSetInterval_RejectsInvalidValue(t *testing.T) {
	var put map[string]any
	srv := scheduleTestServer(t, &put)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsSetIntervalCmd(flags)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{"4", "42"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected an error for an out-of-range interval, got nil")
	}
	if len(put) != 0 {
		t.Errorf("no PUT should be sent for an invalid interval; got %v", put)
	}
}

func TestProductsNotifyInStock_On(t *testing.T) {
	var put map[string]any
	srv := scheduleTestServer(t, &put)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsNotifyInStockCmd(flags)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{"4", "on"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if put["notify_in_stock"] != true {
		t.Errorf("notify_in_stock=%v, want true", put["notify_in_stock"])
	}
}
