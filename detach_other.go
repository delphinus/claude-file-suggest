//go:build !unix

package main

import (
	"context"

	"github.com/delphinus/claude-file-suggest/suggest"
)

// refreshDetached rebuilds the cache in place on the systems where detaching
// a process is not supported.
func refreshDetached(cwd string) { _ = suggest.Refresh(context.Background(), cwd) }
