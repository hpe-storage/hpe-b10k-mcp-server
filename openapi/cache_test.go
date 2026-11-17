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
	"sync"
	"testing"
	"time"
)

func TestCache_StoreAndGet(t *testing.T) {
	c := NewCache()
	c.Store("3.7.0", []byte(`{"openapi":"3.0"}`))

	doc, ok := c.Get("3.7.0")
	if !ok {
		t.Fatal("expected doc to be cached")
	}
	if string(doc) != `{"openapi":"3.0"}` {
		t.Errorf("unexpected doc: %s", doc)
	}
}

func TestCache_GetMiss(t *testing.T) {
	c := NewCache()
	_, ok := c.Get("nonexistent")
	if ok {
		t.Error("expected cache miss for nonexistent version")
	}
}

func TestCache_StartFetch_AlreadyCached(t *testing.T) {
	c := NewCache()
	c.Store("3.7.0", []byte(`{}`))

	if c.StartFetch("3.7.0") {
		t.Error("StartFetch should return false when version is already cached")
	}
}

func TestCache_StartFetch_Inflight(t *testing.T) {
	c := NewCache()

	first := c.StartFetch("3.7.0")
	second := c.StartFetch("3.7.0")

	if !first {
		t.Error("first StartFetch should return true")
	}
	if second {
		t.Error("second StartFetch should return false while first is inflight")
	}
}

func TestCache_CancelFetch_AllowsRetry(t *testing.T) {
	c := NewCache()

	c.StartFetch("3.7.0")
	c.CancelFetch("3.7.0")

	if !c.StartFetch("3.7.0") {
		t.Error("StartFetch should return true after CancelFetch")
	}
}

func TestCache_StoreEndsInflight(t *testing.T) {
	c := NewCache()
	c.StartFetch("3.7.0")
	c.Store("3.7.0", []byte(`{}`))

	// After Store, a new StartFetch should return false (already cached).
	if c.StartFetch("3.7.0") {
		t.Error("StartFetch should return false after Store")
	}
}

func TestCache_Evict(t *testing.T) {
	c := NewCache()
	c.Store("3.7.0", []byte(`{}`))

	c.Evict("3.7.0")

	if _, ok := c.Get("3.7.0"); ok {
		t.Error("expected doc to be evicted")
	}
	if c.Size() != 0 {
		t.Errorf("expected size 0 after evict, got %d", c.Size())
	}
}

func TestCache_Evict_NonExistent(t *testing.T) {
	c := NewCache()
	// Should not panic
	c.Evict("nonexistent")
}

func TestCache_EvictAllowsRefetch(t *testing.T) {
	c := NewCache()
	c.Store("3.7.0", []byte(`{}`))
	c.Evict("3.7.0")

	if !c.StartFetch("3.7.0") {
		t.Error("StartFetch should return true after Evict")
	}
}

func TestCache_Size(t *testing.T) {
	c := NewCache()
	if c.Size() != 0 {
		t.Errorf("expected size 0, got %d", c.Size())
	}

	c.Store("3.7.0", []byte(`{}`))
	c.Store("3.8.0", []byte(`{}`))
	if c.Size() != 2 {
		t.Errorf("expected size 2, got %d", c.Size())
	}

	c.Evict("3.7.0")
	if c.Size() != 1 {
		t.Errorf("expected size 1 after evict, got %d", c.Size())
	}
}

func TestCache_ConcurrentStartFetch(t *testing.T) {
	c := NewCache()
	const version = "3.7.0"
	const goroutines = 50

	winners := make([]bool, goroutines)
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		i := i
		go func() {
			defer wg.Done()
			winners[i] = c.StartFetch(version)
		}()
	}
	wg.Wait()

	winCount := 0
	for _, w := range winners {
		if w {
			winCount++
		}
	}
	if winCount != 1 {
		t.Errorf("expected exactly 1 goroutine to win StartFetch, got %d", winCount)
	}
}

func TestCache_WaitForFetch_UnblocksOnStore(t *testing.T) {
	c := NewCache()
	const version = "3.7.0"
	if !c.StartFetch(version) {
		t.Fatal("expected StartFetch to succeed")
	}

	done := make(chan struct{})
	go func() {
		c.WaitForFetch(version)
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("WaitForFetch returned before fetch completed")
	case <-time.After(20 * time.Millisecond):
	}

	c.Store(version, []byte(`{}`))

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("WaitForFetch did not unblock after Store")
	}
}
