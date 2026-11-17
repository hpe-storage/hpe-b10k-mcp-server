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
	"strings"
	"testing"
)

func TestRedactHost(t *testing.T) {
	got := RedactHost("dial edge.example.com:443 via 10.1.2.3 and [fe80::1]", "edge.example.com")
	for _, bad := range []string{"edge", "10.1.2.3", "fe80"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q leaked in %q", bad, got)
		}
	}
}

func TestRedactHost_DNSWithPortCaseInsensitive(t *testing.T) {
	got := RedactHost("lookup secret.example.com: no such host; tls: SECRET.Example.com", "SECRET.example.com:443")
	if strings.Contains(strings.ToLower(got), "secret") {
		t.Errorf("hostname leaked in %q", got)
	}
}

func TestRedactError_DropsURL(t *testing.T) {
	err := &url.Error{Op: "Post", URL: "https://secret.example.com/api", Err: errors.New("dial tcp 192.168.1.5:443: refused")}
	got := RedactError(err, "secret.example.com")
	if strings.Contains(got, "secret") || strings.Contains(got, "192.168") {
		t.Errorf("leaked host in %q", got)
	}
	if !strings.Contains(got, "refused") {
		t.Errorf("lost error detail: %q", got)
	}
}

func TestRedactError_Nil(t *testing.T) {
	if RedactError(nil) != "" {
		t.Error("expected empty string")
	}
}
