// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored test for the list-paging hand patch: the generated list
// commands sent a single request with no page/per_page params, so anything
// past the API's default 25 rows was invisible. These tests pin the patched
// behavior against a fake Laravel-shaped paginated API.

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// pagingRequestLog records the query of every request the fake API saw.
type pagingRequestLog struct {
	queries []string
}

func (l *pagingRequestLog) add(r *http.Request) {
	l.queries = append(l.queries, r.URL.RawQuery)
}

func (l *pagingRequestLog) countWith(page, perPage string) int {
	n := 0
	for _, q := range l.queries {
		want := ""
		switch {
		case page != "" && perPage != "":
			want = "page=" + page + "&per_page=" + perPage
		case page != "":
			want = "page=" + page
		case perPage != "":
			want = "per_page=" + perPage
		}
		if q == want {
			n++
		}
	}
	return n
}

// newPagingTestServer serves a Laravel-shaped paginated list of `total`
// items, `perPage` per page (defaulting to 25 like the API), and records
// every request's query string.
func newPagingTestServer(t *testing.T, total, defaultPerPage int, log *pagingRequestLog) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)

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
			joinStrings(items, ","), page, lastPage, perPage, total, lastPage)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
}

func joinStrings(items []string, sep string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += sep
		}
		out += s
	}
	return out
}

func TestProductsPagination_LoopsAllPagesByDefault(t *testing.T) {
	log := &pagingRequestLog{}
	srv := newPagingTestServer(t, 27, 25, log)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir()) // isolate the local sqlite store

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsPaginationCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs(nil)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var envelope struct {
		Results []map[string]any `json:"results"`
		Meta    struct {
			Source string `json:"source"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decoding output %q: %v", out.String(), err)
	}
	if len(envelope.Results) != 27 {
		t.Errorf("got %d results, want all 27 (single-request CLI sees only the first 25)", len(envelope.Results))
	}
	if envelope.Meta.Source != "live" {
		t.Errorf("meta.source = %q, want live", envelope.Meta.Source)
	}
	if n := log.countWith("1", ""); n != 1 || log.countWith("2", "") != 1 {
		t.Errorf("expected exactly one request for page 1 and one for page 2, saw queries %v", log.queries)
	}
}

func TestStoresPagination_LoopsAllPagesByDefault(t *testing.T) {
	log := &pagingRequestLog{}
	srv := newPagingTestServer(t, 30, 25, log)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir()) // isolate the local sqlite store

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newStoresPaginationCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs(nil)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var envelope struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decoding output %q: %v", out.String(), err)
	}
	if len(envelope.Results) != 30 {
		t.Errorf("got %d results, want all 30 (single-request CLI sees only the first 25)", len(envelope.Results))
	}
	if log.countWith("1", "") != 1 || log.countWith("2", "") != 1 {
		t.Errorf("expected exactly one request for page 1 and one for page 2, saw queries %v", log.queries)
	}
}

func TestProductsPagination_PageFlagFetchesOnePage(t *testing.T) {
	log := &pagingRequestLog{}
	srv := newPagingTestServer(t, 27, 25, log)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir()) // isolate the local sqlite store

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsPaginationCmd(flags)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--page", "2", "--per-page", "10"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var envelope struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decoding output %q: %v", out.String(), err)
	}
	if len(envelope.Results) != 10 {
		t.Errorf("got %d results, want the 10 items of page 2", len(envelope.Results))
	}
	if len(log.queries) != 1 {
		t.Fatalf("expected exactly one request, saw %v", log.queries)
	}
	if log.queries[0] != "page=2&per_page=10" {
		t.Errorf("query = %q, want page=2&per_page=10", log.queries[0])
	}
}

func TestStoresPagination_PageFlagFetchesOnePage(t *testing.T) {
	log := &pagingRequestLog{}
	srv := newPagingTestServer(t, 30, 25, log)
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir()) // isolate the local sqlite store

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newStoresPaginationCmd(flags)
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{"--page", "3", "--per-page", "10"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(log.queries) != 1 || log.queries[0] != "page=3&per_page=10" {
		t.Errorf("expected exactly one request page=3&per_page=10, saw %v", log.queries)
	}
}

func TestProductsPagination_GarbageMidLoopPageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Query().Get("page") == "2" {
			_, _ = w.Write([]byte("<html>502 Bad Gateway</html>"))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":1,"title":"a"}],"meta":{"current_page":1,"last_page":2},"links":{}}`))
	}))
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir()) // isolate the local sqlite store

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsPaginationCmd(flags)
	cmd.SetOut(new(bytes.Buffer))
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs(nil)
	err := cmd.Execute()
	if err == nil {
		t.Fatal("a garbage page mid-loop must error, not silently return partial results")
	}
	if !strings.Contains(err.Error(), "page 2") {
		t.Errorf("error should name the offending page, got: %v", err)
	}
}

func TestProductsPagination_MissingLastPageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":1,"title":"a"}],"links":{}}`))
	}))
	defer srv.Close()
	t.Setenv("PRICEBUDDY_BASE_URL", srv.URL)
	t.Setenv("PRICEBUDDY_API_TOKEN", "test-token")
	t.Setenv("HOME", t.TempDir()) // isolate the local sqlite store

	flags := &rootFlags{agent: true, asJSON: true}
	cmd := newProductsPaginationCmd(flags)
	cmd.SetOut(new(bytes.Buffer))
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs(nil)
	err := cmd.Execute()
	if err == nil {
		t.Fatal("an envelope without meta.last_page must error, not silently return one page")
	}
	if !strings.Contains(err.Error(), "last_page") {
		t.Errorf("error should name meta.last_page, got: %v", err)
	}
}
