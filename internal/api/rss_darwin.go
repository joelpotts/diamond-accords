package api

// maxRSSBytes: macOS reports ru_maxrss in bytes.
func maxRSSBytes(v int64) int64 { return v }
