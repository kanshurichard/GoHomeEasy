//go:build !linux

package main

import "runtime"

func kernelMachine() string                 { return runtime.GOARCH }
func spaceFor(dir string, bytes int64) bool { return true }
