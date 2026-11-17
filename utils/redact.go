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

package utils

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// RedactedHost is the placeholder substituted for array hostnames and IPs.
const RedactedHost = "<array>"

var (
	ipv4Pattern = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	// Matches IPv6 literals, optionally bracketed, with at least two colons.
	ipv6Pattern = regexp.MustCompile(`\[?(?:[0-9A-Fa-f]{0,4}:){2,7}[0-9A-Fa-f]{0,4}\]?`)
)

// RedactHost removes the array hostname/IP from text that will be shown to
// the AI agent.  Any occurrence of host is replaced, and any remaining IP
// literal (e.g. from a dial error) is masked.
func RedactHost(s string, hosts ...string) string {
	for _, h := range hosts {
		for _, v := range hostVariants(h) {
			s = replaceFold(s, v)
		}
	}
	s = ipv4Pattern.ReplaceAllString(s, RedactedHost)
	return ipv6Pattern.ReplaceAllString(s, RedactedHost)
}

// hostVariants returns the configured endpoint plus its bare hostname (no
// port or IPv6 brackets), longest first, so that "host:443" and "host" are
// both masked.
func hostVariants(h string) []string {
	h = strings.TrimSpace(h)
	if h == "" {
		return nil
	}
	variants := []string{h}
	bare := h
	if u, err := url.Parse("//" + h); err == nil && u.Hostname() != "" {
		bare = u.Hostname()
	}
	if bare != h {
		variants = append(variants, bare)
	}
	return variants
}

// replaceFold replaces every case-insensitive occurrence of old in s.
func replaceFold(s, old string) string {
	return regexp.MustCompile(`(?i)`+regexp.QuoteMeta(old)).ReplaceAllLiteralString(s, RedactedHost)
}

// RedactError returns a description of err that is safe to show to the AI
// agent: the request URL held by *url.Error is dropped and the host/IP is
// redacted from the remaining text.
func RedactError(err error, hosts ...string) string {
	if err == nil {
		return ""
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		err = ue.Err
	}
	return RedactHost(err.Error(), hosts...)
}
