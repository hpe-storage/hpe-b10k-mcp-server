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

import "sync"

// Cache stores OpenAPI documents keyed by wsApiVersion.
// Multiple arrays running the same firmware version share a single cached doc.
type Cache struct {
	mu       sync.Mutex
	docs     map[string][]byte // wsApiVersion -> raw JSON
	inflight map[string]chan struct{}
}

// NewCache creates a new empty Cache.
func NewCache() *Cache {
	return &Cache{
		docs:     make(map[string][]byte),
		inflight: make(map[string]chan struct{}),
	}
}

// StartFetch reports whether the caller should perform the download for the
// given version.  Returns true (and marks the version inflight) if neither a
// cached doc nor an in-progress fetch exists.  Returns false if the doc is
// already present or another goroutine is already fetching it.
func (c *Cache) StartFetch(version string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.docs[version]; ok {
		return false
	}
	if _, ok := c.inflight[version]; ok {
		return false
	}
	c.inflight[version] = make(chan struct{})
	return true
}

// Store saves doc under version and clears the inflight marker.
func (c *Cache) Store(version string, doc []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.docs[version] = doc
	if ch, ok := c.inflight[version]; ok {
		close(ch)
	}
	delete(c.inflight, version)
}

// CancelFetch clears the inflight marker without storing a doc, allowing
// future fetch attempts.
func (c *Cache) CancelFetch(version string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch, ok := c.inflight[version]; ok {
		close(ch)
	}
	delete(c.inflight, version)
}

// WaitForFetch blocks until the in-flight fetch for version finishes
// (via Store or CancelFetch). If no fetch is in progress, it returns immediately.
func (c *Cache) WaitForFetch(version string) {
	c.mu.Lock()
	ch, ok := c.inflight[version]
	c.mu.Unlock()
	if !ok {
		return
	}
	<-ch
}

// Get returns the cached document for the given version.
func (c *Cache) Get(version string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	doc, ok := c.docs[version]
	return doc, ok
}

// Evict removes the document for the given version from the cache.
func (c *Cache) Evict(version string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.docs, version)
}

// Size returns the number of cached documents.
func (c *Cache) Size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.docs)
}
