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
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/hpe-storage/hpe-b10k-mcp-server/utils"
)

const maxDocSize = 50 * 1024 * 1024 // 50 MB

// maxServerInfoSize caps how many bytes are read from /server/info.
// The response is a large envelope (locale strings, country codes, etc.);
// on some firmware builds it exceeds 1 MB.  10 MB gives ample headroom
// while still guarding against runaway responses.
const maxServerInfoSize = 10 * 1024 * 1024 // 10 MB

// FetchForArray fetches and caches the OpenAPI document for the given array.
// It calls GET /server/info to determine the wsApiVersion, then downloads the
// OpenAPI JSON if that version is not already cached.  The wsApiVersion string
// is returned so the caller can associate it with the active session.
func FetchForArray(cache *Cache, array string, client *http.Client) (string, error) {
	host := utils.FormatHostForURL(array)

	version, err := fetchWSAPIVersion(host, client)
	if err != nil {
		return "", fmt.Errorf("fetching wsApiVersion for %s: %w", array, err)
	}

	for !cache.StartFetch(version) {
		// Already cached, or another goroutine is fetching this version.
		if _, ok := cache.Get(version); ok {
			return version, nil
		}
		cache.WaitForFetch(version)
		if _, ok := cache.Get(version); ok {
			return version, nil
		}
		// Previous fetch attempt failed and was canceled; retry and attempt
		// to become the active fetcher.
	}

	doc, err := fetchOpenAPIDoc(host, client)
	if err != nil {
		cache.CancelFetch(version)
		return "", fmt.Errorf("downloading OpenAPI doc for %s (version %s): %w", array, version, err)
	}

	cache.Store(version, doc)
	return version, nil
}

func fetchWSAPIVersion(host string, client *http.Client) (string, error) {
	url := fmt.Sprintf("https://%s/server/info", host)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "hpe-mcp-server")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET /server/info returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxServerInfoSize))
	if err != nil {
		return "", err
	}

	var info struct {
		WsAPIVersion string `json:"wsApiVersion"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return "", fmt.Errorf("parsing server info: %w", err)
	}
	if info.WsAPIVersion == "" {
		return "", fmt.Errorf("wsApiVersion not found in /server/info response")
	}
	return info.WsAPIVersion, nil
}

func fetchOpenAPIDoc(host string, client *http.Client) ([]byte, error) {
	url := fmt.Sprintf("https://%s/docs/openapi_wsapiv3_en-US.json", host)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "hpe-mcp-server")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /docs/openapi_wsapiv3_en-US.json returned status %d", resp.StatusCode)
	}

	doc, err := io.ReadAll(io.LimitReader(resp.Body, maxDocSize))
	if err != nil {
		return nil, err
	}
	return doc, nil
}
