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
	"encoding/json"
	"fmt"
	"net"
	"strings"
)

// FormatResponse formats a map as indented JSON
func FormatResponse(data map[string]interface{}) string {
	formatted, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Sprintf("Error formatting response: %v", err)
	}
	return string(formatted)
}

// FormatHostForURL returns the host (or host:port) formatted correctly for use in
// a URL. Bare IPv6 addresses (e.g. "2001:db8::1") are wrapped in square brackets
// so they produce valid URLs (e.g. "https://[2001:db8::1]/path"). Already-bracketed
// addresses, IPv4 addresses, DNS names, and host:port combinations are returned
// unchanged.
func FormatHostForURL(host string) string {
	// Already bracketed (IPv6 with or without port)
	if strings.HasPrefix(host, "[") {
		return host
	}

	// Host:port — re-join via net.JoinHostPort which brackets IPv6 hosts correctly
	if h, port, err := net.SplitHostPort(host); err == nil {
		return net.JoinHostPort(h, port)
	}

	// Bare IPv6 literal (no port) — needs brackets
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return "[" + host + "]"
	}

	return host
}

// IsValidArrayIdentifier validates that the array parameter is a valid IPv4, IPv6, or DNS name
func IsValidArrayIdentifier(array string) bool {
	if array == "" {
		return false
	}

	// Check for IPv4
	if ip := net.ParseIP(array); ip != nil && ip.To4() != nil {
		return true
	}

	// Check for IPv6
	if ip := net.ParseIP(array); ip != nil && ip.To16() != nil {
		return true
	}

	// Check for IPv6 with brackets [::1]
	if strings.HasPrefix(array, "[") && strings.HasSuffix(array, "]") {
		stripped := array[1 : len(array)-1]
		if ip := net.ParseIP(stripped); ip != nil && ip.To16() != nil {
			return true
		}
	}

	// Check for IPv4:port or hostname:port
	if host, _, err := net.SplitHostPort(array); err == nil {
		return IsValidArrayIdentifier(host)
	}

	// Check for valid DNS name (RFC 1123)
	// Each label must be 1-63 chars, alphanumeric and hyphens, not starting/ending with hyphen
	// Total length up to 253 chars
	if len(array) > 253 {
		return false
	}

	labels := strings.Split(array, ".")
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
				return false
			}
		}
	}
	return true
}
