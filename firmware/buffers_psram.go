//go:build tinygo && machine.psram

package main

import _ "unsafe" // required for //go:section

// psramBuffers keeps the buffers out of the internal SRAM, which WiFi and
// TLS need for their heap.
//
//go:section .psram
var psramBuffers buffers

func newBuffers() *buffers { return &psramBuffers }
