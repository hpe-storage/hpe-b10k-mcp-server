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

package encryption_test

import (
	"strings"
	"testing"

	"github.com/hpe-storage/hpe-b10k-mcp-server/encryption"
)

const testPassword = "testPassword"

var testPasswordAsBytes = []byte(testPassword)
var testPasswordAsStrings = strings.Split(testPassword, "")

func TestPasswordEncryption(t *testing.T) {
	plaintextbytes := make([]byte, len(testPasswordAsBytes))
	plaintext := &plaintextbytes
	copy(*plaintext, testPasswordAsBytes)

	password := encryption.SecurePassword{}
	err := password.SetPassword(plaintext)
	if err != nil {
		t.FailNow()
	}

	// Original slice must now be all zeros.
	if !verifyAllZero(t, plaintext) {
		t.FailNow()
	}

	data, err := password.GetPlainText()
	if err != nil || !verifyPlainText(t, data) {
		t.FailNow()
	}

	// Clear the data and verify it is all zeros.
	password.ClearPlainText(data)
	if !verifyAllZero(t, data) {
		t.FailNow()
	}
}

func TestPasswordHelpers(t *testing.T) {
	password, err := encryption.NewSealedPassword(testPassword)
	if err != nil {
		t.FailNow()
	}
	data, err := password.GetPlainText()
	if err != nil || !verifyPlainText(t, data) {
		t.FailNow()
	}

	password, err = encryption.NewSealedPasswordFromArray(testPasswordAsStrings)
	if err != nil {
		t.FailNow()
	}
	data, err = password.GetPlainText()
	if err != nil || !verifyPlainText(t, data) {
		t.FailNow()
	}

	// UTF-8 multi-byte characters.
	array := []string{"ど", "も", "あ", "り", "が", "と", "う", "　", "ご", "ざ", "い", "ま", "す"}
	password, err = encryption.NewSealedPasswordFromArray(array)
	if err != nil {
		t.FailNow()
	}
	data, err = password.GetPlainText()
	if err != nil {
		t.FailNow()
	}
	if string(*data) != "どもありがとう　ございます" {
		t.Fatalf("unexpected plaintext: %q", string(*data))
	}
}

func TestBrokenPassword(t *testing.T) {
	password := encryption.NewBrokenPasswordForTest()
	_, err := password.GetPlainText()
	if err == nil {
		t.Fatal("expected error decrypting broken password, got nil")
	}
}

func verifyPlainText(t *testing.T, data *[]byte) bool {
	t.Helper()
	if len(*data) != len(testPasswordAsBytes) {
		t.Logf("plaintext is wrong size: expected %d but got %d", len(testPasswordAsBytes), len(*data))
		return false
	}
	for i := range testPasswordAsBytes {
		if (*data)[i] != testPasswordAsBytes[i] {
			t.Logf("mismatch at index %d: expected %d but got %d", i, testPasswordAsBytes[i], (*data)[i])
			return false
		}
	}
	return true
}

func verifyAllZero(t *testing.T, data *[]byte) bool {
	t.Helper()
	for i, b := range *data {
		if b != 0 {
			t.Logf("expected zero at index %d but got %d", i, b)
			return false
		}
	}
	return true
}
