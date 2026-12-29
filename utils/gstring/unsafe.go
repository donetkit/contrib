//go:build !appengine
// +build !appengine

package gstring

// String and Bytes return independent values that callers can safely retain.
func String(b []byte) string { return string(b) }
func Bytes(s string) []byte  { return []byte(s) }
