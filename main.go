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

package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	mcpserver "github.com/hpe-storage/hpe-b10k-mcp-server/mcp-server"
)

func main() {
	if runCLI(os.Args[1:]) {
		return
	}

	credFunc, listFunc, settingsFunc := mcpserver.NewCredentialFunc()

	s := mcpserver.NewMCPServer(credFunc, listFunc, settingsFunc)

	// Catch SIGINT/SIGTERM so we can logout from all active array sessions
	// before exiting.  The signal handler runs in a goroutine; when
	// triggered it logs out every session and then terminates the process.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		log.Printf("Received %v, logging out active sessions…", sig)
		s.LogoutAllSessions()
		os.Exit(0)
	}()
	if err := s.Run(); err != nil {
		log.Fatal(err)
	}
	s.LogoutAllSessions()
}
