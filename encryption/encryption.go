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

// Package encryption provides in-memory password protection using AES-GCM.
// Passwords are encrypted with a per-process random key immediately after
// loading, and decrypted only for the duration of a single API call.
//
// Usage:
//
//	sp, err := encryption.NewSealedPassword(plaintext)
//	// ...later, when the password is needed:
//	data, err := sp.GetPlainText()
//	defer sp.ClearPlainText(data)
//	// use *data ...
package encryption

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

var instanceKey []byte

func init() {
	instanceKey = make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, instanceKey); err != nil {
		panic(fmt.Sprintf("encryption: failed to generate instance key: %v", err))
	}
}

// NewSealedPassword encrypts password and returns a SecurePassword.
// The caller's copy of the string cannot be zeroed (Go strings are immutable),
// but the resulting SecurePassword holds only the ciphertext.
func NewSealedPassword(password string) (*SecurePassword, error) {
	sp := &SecurePassword{}
	plaintext := []byte(password)
	err := sp.SetPassword(&plaintext)
	return sp, err
}

// NewSealedPasswordFromArray joins a slice of single characters, encrypts the
// result, and returns a SecurePassword.  This is useful when a password has
// been split to avoid it appearing verbatim in memory.
func NewSealedPasswordFromArray(password []string) (*SecurePassword, error) {
	sp := &SecurePassword{}
	plaintext := make([]byte, 0)
	for p := range password {
		entry := []byte(password[p])
		for e := range entry {
			plaintext = append(plaintext, entry[e])
		}
	}
	err := sp.SetPassword(&plaintext)
	return sp, err
}

// NewBrokenPasswordForTest returns a SecurePassword with invalid ciphertext,
// used to exercise error paths in tests.
func NewBrokenPasswordForTest() *SecurePassword {
	return &SecurePassword{
		ciphertext: []byte("ajdflajskd"),
		nonce:      []byte("123456789012"),
	}
}

// SecurePassword holds an AES-GCM encrypted password.  The plaintext is
// never stored; callers retrieve it via GetPlainText and must call
// ClearPlainText as soon as the value is no longer needed.
type SecurePassword struct {
	ciphertext []byte
	nonce      []byte
	hash       uint64
	lock       sync.Mutex
}

// securePassword is the serialisable mirror of SecurePassword.
type securePassword struct {
	Ciphertext []byte
	Nonce      []byte
	Hash       uint64
}

// Clone returns a copy of s.  The copy has its own mutex; the encrypted bytes
// are shared (read-only after sealing).
func (s *SecurePassword) Clone() *SecurePassword {
	if s == nil {
		return nil
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	return &SecurePassword{
		ciphertext: s.ciphertext,
		nonce:      s.nonce,
		hash:       s.hash,
	}
}

// MarshalToJSON serialises the encrypted password to JSON.
// Note: the result is still encrypted; it cannot be used without the
// per-process instanceKey, so it should not be persisted across restarts.
func (s *SecurePassword) MarshalToJSON() (string, error) {
	if s == nil {
		return "", errors.New("nil SecurePassword")
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	p := securePassword{
		Ciphertext: s.ciphertext,
		Nonce:      s.nonce,
		Hash:       s.hash,
	}
	data, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// GetHash returns a non-cryptographic hash of the original plaintext.
func (s *SecurePassword) GetHash() uint64 {
	if s == nil {
		return 0
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	return s.hash
}

// SetPassword encrypts *plaintext and stores the ciphertext.
// The bytes of *plaintext are zeroed before returning.
func (s *SecurePassword) SetPassword(plaintext *[]byte) error {
	if s == nil {
		return errors.New("nil SecurePassword")
	}

	s.lock.Lock()
	defer s.lock.Unlock()
	s.hash = hashPassword(plaintext)

	block, err := aes.NewCipher(instanceKey)
	if err != nil {
		return err
	}

	s.nonce = make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, s.nonce); err != nil {
		return err
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	s.ciphertext = aesgcm.Seal(nil, s.nonce, *plaintext, nil)
	zeroBytes(*plaintext)
	return nil
}

// GetPlainText decrypts and returns the password.  The caller MUST call
// ClearPlainText on the returned pointer as soon as the password is no
// longer needed.
func (s *SecurePassword) GetPlainText() (*[]byte, error) {
	if s == nil || s.ciphertext == nil {
		empty := []byte{}
		return &empty, nil
	}

	s.lock.Lock()
	defer s.lock.Unlock()

	block, err := aes.NewCipher(instanceKey)
	if err != nil {
		return nil, err
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plaintext, err := aesgcm.Open(nil, s.nonce, s.ciphertext, nil)
	if err != nil {
		return nil, err
	}
	return &plaintext, nil
}

// ClearPlainText zeros the bytes of *data.  Call this immediately after
// finishing with the value returned by GetPlainText.
func (s *SecurePassword) ClearPlainText(data *[]byte) {
	if data != nil {
		zeroBytes(*data)
	}
}

func zeroBytes(data []byte) {
	for i := range data {
		data[i] = 0
	}
}

func hashPassword(plaintext *[]byte) uint64 {
	var hash uint64 = 7
	for _, c := range *plaintext {
		hash += 31 * uint64(c)
	}
	return hash
}
