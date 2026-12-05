//go:build tinygo && !machine.psram

package main

func newBuffers() *buffers { return new(buffers) }
