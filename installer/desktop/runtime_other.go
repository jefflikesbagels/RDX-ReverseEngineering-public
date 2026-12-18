//go:build !windows

package main

// Linux uses the WebKit runtime supplied by its package or distribution.
func prepareRuntime(interactive bool) (bool, error) { return true, nil }
