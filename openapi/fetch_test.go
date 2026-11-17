/*
 * Copyright (c) 2026, Hewlett Packard Enterprise Development LP.
 *
 * Permission is hereby granted, free of charge, to any person obtaining a copy
 * of this software and associated documentation files (the “Software”), to
 * deal in the Software without restriction, including without limitation the
 * rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
 * sell copies of the Software, and to permit persons to whom the Software is
 * furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in
 * all copies or substantial portions of the Software.
 *
 * THE SOFTWARE IS PROVIDED “AS IS”, WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
 * IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
 * FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
 * LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
 * FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */

package openapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testOpenAPIDoc = `{"openapi":"3.0.0","info":{"title":"test","version":"1.0"}}`

// newTestServer creates a TLS test server that serves /server/info and
// /docs/openapi_wsapiv3_en-US.json with the given version.
func newTestServer(t *testing.T, version string) *httptest.Server {
	t.Helper()
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/server/info":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"wsApiVersion":"%s"}`, version)
		case "/docs/openapi_wsapiv3_en-US.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(testOpenAPIDoc))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	return ts
}

func TestFetchForArray_Success(t *testing.T) {
	ts := newTestServer(t, "3.7.0.25")
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cache := NewCache()

	version, err := FetchForArray(cache, host, ts.Client())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if version != "3.7.0.25" {
		t.Errorf("version = %q, want %q", version, "3.7.0.25")
	}

	doc, ok := cache.Get("3.7.0.25")
	if !ok {
		t.Fatal("doc should be cached after successful fetch")
	}
	if string(doc) != testOpenAPIDoc {
		t.Errorf("cached doc = %q, want %q", doc, testOpenAPIDoc)
	}
}

func TestFetchForArray_AlreadyCached(t *testing.T) {
	docRequests := 0
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/server/info":
			_, _ = fmt.Fprint(w, `{"wsApiVersion":"3.7.0.25"}`)
		case "/docs/openapi_wsapiv3_en-US.json":
			docRequests++
			_, _ = w.Write([]byte(testOpenAPIDoc))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cache := NewCache()

	// First fetch — downloads the doc.
	if _, err := FetchForArray(cache, host, ts.Client()); err != nil {
		t.Fatalf("first fetch error: %v", err)
	}
	// Second fetch — should skip the download.
	if _, err := FetchForArray(cache, host, ts.Client()); err != nil {
		t.Fatalf("second fetch error: %v", err)
	}

	if docRequests != 1 {
		t.Errorf("expected exactly 1 doc download, got %d", docRequests)
	}
}

func TestFetchForArray_ServerInfoError(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cache := NewCache()

	_, err := FetchForArray(cache, host, ts.Client())
	if err == nil {
		t.Fatal("expected error for server info failure")
	}
	if !strings.Contains(err.Error(), "wsApiVersion") {
		t.Errorf("expected wsApiVersion in error, got: %v", err)
	}
}

func TestFetchForArray_MissingWSAPIVersion(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/server/info" {
			_, _ = fmt.Fprint(w, `{"someOtherField":"value"}`)
		} else {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cache := NewCache()

	_, err := FetchForArray(cache, host, ts.Client())
	if err == nil {
		t.Fatal("expected error for missing wsApiVersion")
	}
	if !strings.Contains(err.Error(), "wsApiVersion not found") {
		t.Errorf("expected 'wsApiVersion not found' in error, got: %v", err)
	}
}

func TestFetchForArray_DocDownloadError(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/server/info":
			_, _ = fmt.Fprint(w, `{"wsApiVersion":"3.7.0.25"}`)
		case "/docs/openapi_wsapiv3_en-US.json":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cache := NewCache()

	_, err := FetchForArray(cache, host, ts.Client())
	if err == nil {
		t.Fatal("expected error for doc download failure")
	}
	if !strings.Contains(err.Error(), "downloading OpenAPI doc") {
		t.Errorf("expected 'downloading OpenAPI doc' in error, got: %v", err)
	}

	// CancelFetch should have been called; a retry should be allowed.
	if !cache.StartFetch("3.7.0.25") {
		t.Error("expected StartFetch to return true after failed download (CancelFetch should have been called)")
	}
}

func TestFetchForArray_VersionReturnedEvenWhenAlreadyCached(t *testing.T) {
	ts := newTestServer(t, "3.7.0.25")
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cache := NewCache()
	// Pre-populate cache so StartFetch returns false.
	cache.Store("3.7.0.25", []byte(testOpenAPIDoc))

	version, err := FetchForArray(cache, host, ts.Client())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if version != "3.7.0.25" {
		t.Errorf("version = %q, want %q", version, "3.7.0.25")
	}
}

// TestFetchForArray_LargeServerInfoResponse verifies that wsApiVersion is found
// even when the /server/info response is larger than 1 MB.  This is a
// regression test: the old 1 MB read limit caused silent failures on arrays
// whose /server/info envelope (locale strings, country codes, etc.) exceeds
// that size.
func TestFetchForArray_LargeServerInfoResponse(t *testing.T) {
	const version = "2.6.0.1761"
	// Build a JSON object where wsApiVersion appears after >1 MB of padding.
	// We place a large "aaa" key first so it sorts before "wsApiVersion".
	padding := strings.Repeat("x", 1024*1024+1) // just over 1 MB
	serverInfoBody := fmt.Sprintf(`{"aaa":%q,"wsApiVersion":%q}`, padding, version)

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/server/info":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, serverInfoBody)
		case "/docs/openapi_wsapiv3_en-US.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(testOpenAPIDoc))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cache := NewCache()

	got, err := FetchForArray(cache, host, ts.Client())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != version {
		t.Errorf("version = %q, want %q", got, version)
	}
	if _, ok := cache.Get(version); !ok {
		t.Error("doc should be cached after successful fetch")
	}
}

func TestFetchForArray_ConcurrentCallWaitsForInflightFetch(t *testing.T) {
	docStarted := make(chan struct{}, 1)
	releaseDoc := make(chan struct{})
	docRequests := 0
	mu := sync.Mutex{}

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/server/info":
			_, _ = fmt.Fprint(w, `{"wsApiVersion":"3.7.0.25"}`)
		case "/docs/openapi_wsapiv3_en-US.json":
			mu.Lock()
			docRequests++
			mu.Unlock()
			select {
			case docStarted <- struct{}{}:
			default:
			}
			<-releaseDoc
			_, _ = w.Write([]byte(testOpenAPIDoc))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	host := strings.TrimPrefix(ts.URL, "https://")
	cache := NewCache()

	go func() {
		_, _ = FetchForArray(cache, host, ts.Client())
	}()

	select {
	case <-docStarted:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for first doc download to start")
	}

	done := make(chan error, 1)
	go func() {
		_, err := FetchForArray(cache, host, ts.Client())
		done <- err
	}()

	select {
	case err := <-done:
		t.Fatalf("second fetch returned before in-flight fetch completed: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	close(releaseDoc)

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("second fetch returned error: %v", err)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("second fetch did not complete after first finished")
	}

	mu.Lock()
	gotRequests := docRequests
	mu.Unlock()
	if gotRequests != 1 {
		t.Fatalf("expected one doc request, got %d", gotRequests)
	}
	if _, ok := cache.Get("3.7.0.25"); !ok {
		t.Fatal("doc should be cached")
	}
}
