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

package toolconfig

import (
	"log"
	"path/filepath"
	"sync"

	"github.com/fsnotify/fsnotify"
)

// WatchedConfig holds a Config that automatically reloads when the tool
// configuration file on disk changes, notifying a subscriber on every load
// (including the initial one). It is safe for concurrent use.
type WatchedConfig struct {
	mu       sync.RWMutex
	cfg      Config
	dir      string
	onChange func(Config)
}

// NewWatchedConfig loads the tool configuration file from dir, starts a
// background watcher that reloads it whenever it changes, and invokes
// onChange with the freshly loaded Config both immediately and after every
// subsequent reload. onChange may be nil.
//
// The server always starts successfully even if the file is missing or
// invalid; a missing file is treated as an empty Config (every tool enabled).
// An invalid file is logged and the previous (or empty) Config is retained.
func NewWatchedConfig(dir string, onChange func(Config)) *WatchedConfig {
	wc := &WatchedConfig{dir: dir, onChange: onChange}
	wc.tryLoad()
	go wc.watch()
	return wc
}

// Current returns a deep copy of the most recently loaded Config. A copy is
// returned (rather than the internal Config directly) because Config
// contains map fields; returning the internal maps directly would let
// callers mutate WatchedConfig's internal state and race with the watcher
// goroutine.
func (wc *WatchedConfig) Current() Config {
	wc.mu.RLock()
	defer wc.mu.RUnlock()
	return wc.cfg.Clone()
}

// IsEnabled reports whether the tool named name (belonging to tag) is
// currently enabled per the loaded configuration.
func (wc *WatchedConfig) IsEnabled(name, tag string) bool {
	return wc.Current().IsEnabled(name, tag)
}

// tryLoad attempts to read the tool configuration file and updates the
// in-memory Config. It is called at startup and after every relevant file
// event. Load errors (other than "file does not exist") are logged but never
// fatal — the previously loaded Config is kept.
func (wc *WatchedConfig) tryLoad() {
	cfg, err := LoadFromDir(wc.dir)
	if err != nil {
		log.Printf("tools-config: %v", err)
		return
	}

	wc.mu.Lock()
	wc.cfg = cfg
	wc.mu.Unlock()

	if wc.onChange != nil {
		// Pass a fresh snapshot rather than the internal cfg directly, so the
		// callback cannot mutate (or retain a reference to) the same map
		// instances stored inside WatchedConfig.
		wc.onChange(wc.Current())
	}
}

// watch watches the tool configuration file's parent directory for changes
// and calls tryLoad whenever the file is written, replaced, or created.
//
// Watching the directory rather than the file itself ensures that
// atomic rename-based writes (as used by SaveToDir) are detected correctly,
// and that file creation is detected when the server starts without a tool
// configuration file present.
func (wc *WatchedConfig) watch() {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("tools-config: could not create file watcher, hot-reload disabled: %v", err)
		return
	}
	defer func() { _ = watcher.Close() }()

	if err := watcher.Add(wc.dir); err != nil {
		log.Printf("tools-config: could not watch %s, hot-reload disabled: %v", wc.dir, err)
		return
	}

	log.Printf("tools-config: watching %s for changes", filepath.Join(wc.dir, ConfigFileName))

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if filepath.Base(event.Name) == ConfigFileName {
				if event.Has(fsnotify.Write) || event.Has(fsnotify.Create) ||
					event.Has(fsnotify.Rename) || event.Has(fsnotify.Remove) {
					wc.tryLoad()
				}
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			log.Printf("tools-config: watcher error: %v", err)
		}
	}
}
