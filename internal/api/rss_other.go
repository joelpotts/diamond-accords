//go:build !darwin

package api

// maxRSSBytes: Linux (and the other Unixes) report ru_maxrss in kilobytes.
func maxRSSBytes(v int64) int64 { return v * 1024 }
