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

package credentials

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/fsnotify/fsnotify"
)

// WatchedStore holds a credentials Store that automatically reloads when the
// credentials file on disk changes.  It is safe for concurrent use.
//
// Passwords are encrypted in memory immediately after loading; the plaintext
// Store (with bare password strings) is discarded after sealing.
//
// The server always starts even if the credentials file is absent or invalid;
// the load error is surfaced when Credential is called.
type WatchedStore struct {
	mu       sync.RWMutex
	sealed   map[string]SealedArrayCredential
	settings ServerSettings
	loadErr  error
	dir      string
}

// NamedCredential is a sanitised view of an array credential (no password)
// together with its alias (the key used in the credentials file).
type NamedCredential struct {
	Name             string
	Array            string
	Username         string
	SSLConfiguration SSLConfiguration
}

// Settings returns the current server-wide settings from the configuration
// file.  Returns zero-value settings if the file has not loaded successfully.
func (ws *WatchedStore) Settings() ServerSettings {
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	return ws.settings
}

// ListArrays returns all configured arrays without their passwords.  It
// returns an empty slice if the credentials file does not exist, and an error
// if the file exists but could not be loaded.
func (ws *WatchedStore) ListArrays() ([]NamedCredential, error) {
	ws.mu.RLock()
	defer ws.mu.RUnlock()

	if ws.loadErr != nil {
		if errors.Is(ws.loadErr, os.ErrNotExist) {
			return nil, nil
		}
		return nil, ws.loadErr
	}

	result := make([]NamedCredential, 0, len(ws.sealed))
	for name, cred := range ws.sealed {
		result = append(result, NamedCredential{
			Name:             AliasBase(name),
			Array:            cred.Array,
			Username:         cred.Username,
			SSLConfiguration: cred.SSLConfiguration,
		})
	}
	return result, nil
}

// goroutine that reloads the credentials file whenever it is created or
// modified.  It never returns an error; if the file is missing or invalid the
// error is held internally and returned by Credential.
func NewWatchedStore(dir string) *WatchedStore {
	ws := &WatchedStore{dir: dir}
	ws.tryLoad()
	go ws.watch()
	return ws
}

// Credential returns the sealed credential for the given array and optional
// username.  If username is empty and multiple credentials exist for the array,
// an error is returned listing the available usernames.
func (ws *WatchedStore) Credential(array, username string) (SealedArrayCredential, error) {
	ws.mu.RLock()
	defer ws.mu.RUnlock()

	if ws.loadErr != nil {
		if errors.Is(ws.loadErr, os.ErrNotExist) {
			return SealedArrayCredential{}, fmt.Errorf(
				"no arrays configured — add one with:\n  hpe-b10k-mcp-server add <name> <array-hostname> <username>",
			)
		}
		return SealedArrayCredential{}, fmt.Errorf(
			"%v\n(fix the issue and the server will reload automatically)",
			ws.loadErr,
		)
	}

	norm := normalizeArrayID(array)
	uLower := strings.ToLower(username)

	// Pass 1: match by canonical hostname.
	var matches []SealedArrayCredential
	for _, cred := range ws.sealed {
		if normalizeArrayID(cred.Array) == norm {
			if username == "" || strings.ToLower(cred.Username) == uLower {
				matches = append(matches, cred)
			}
		}
	}

	// Pass 2: match by alias (map key or alias base).
	if len(matches) == 0 {
		for alias, cred := range ws.sealed {
			aliasNorm := normalizeArrayID(AliasBase(alias))
			if aliasNorm == norm || normalizeArrayID(alias) == norm {
				if username == "" || strings.ToLower(cred.Username) == uLower {
					matches = append(matches, cred)
				}
			}
		}
	}

	switch len(matches) {
	case 0:
		if username != "" {
			return SealedArrayCredential{}, fmt.Errorf(
				"no credentials for user %q on array %q — add them with:\n  hpe-b10k-mcp-server add <name> %s %s",
				username, array, array, username,
			)
		}
		return SealedArrayCredential{}, fmt.Errorf(
			"array %q is not listed in %s — add it with:\n  hpe-b10k-mcp-server add <name> %s <username>\nor use one of the configured aliases (run: hpe-b10k-mcp-server list)",
			array, ConfigFileName, array,
		)
	case 1:
		return matches[0], nil
	default:
		seen := make(map[string]bool)
		var usernames []string
		for _, m := range matches {
			if !seen[strings.ToLower(m.Username)] {
				seen[strings.ToLower(m.Username)] = true
				usernames = append(usernames, m.Username)
			}
		}
		return SealedArrayCredential{}, fmt.Errorf(
			"multiple users configured for %q: %s — specify a username (e.g. connect to %s as %s)",
			array, strings.Join(usernames, ", "), array, usernames[0],
		)
	}
}

// tryLoad attempts to read the credentials file, seals the passwords, and
// updates the sealed store and loadErr fields.  It is called at startup and
// after every relevant file event.
func (ws *WatchedStore) tryLoad() {
	cfg, err := LoadFromDir(ws.dir)

	var sealed map[string]SealedArrayCredential
	if err == nil {
		sealed, err = SealStore(cfg.Arrays)
	}

	ws.mu.Lock()
	defer ws.mu.Unlock()

	ws.loadErr = err
	ws.sealed = sealed
	if err == nil {
		ws.settings = cfg.Settings
	}

	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("credentials: %v", err)
		}
	} else {
		log.Printf("credentials: loaded %s (%d arrays)", filepath.Join(ws.dir, ConfigFileName), len(sealed))
	}
}

// watch watches the credentials file's parent directory for changes and calls
// tryLoad whenever the credentials file is written, replaced, or created.
//
// Watching the directory rather than the file itself ensures that atomic
// rename-based writes (as used by SaveToDir) are detected correctly, and that
// file creation is also detected when the server starts without a credentials
// file present.
func (ws *WatchedStore) watch() {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("credentials: could not create file watcher, hot-reload disabled: %v", err)
		return
	}
	defer func() { _ = watcher.Close() }()

	if err := watcher.Add(ws.dir); err != nil {
		log.Printf("credentials: could not watch %s, hot-reload disabled: %v", ws.dir, err)
		return
	}

	log.Printf("credentials: watching %s for changes", filepath.Join(ws.dir, ConfigFileName))

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if filepath.Base(event.Name) == ConfigFileName {
				if event.Has(fsnotify.Write) || event.Has(fsnotify.Create) || event.Has(fsnotify.Rename) {
					ws.tryLoad()
				}
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			log.Printf("credentials: watcher error: %v", err)
		}
	}
}
