package main

import (
	"io/fs"
	"os"

	"baseball-sim/web"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

// spaFS is the web app to serve at /, and where it came from: SPA_DIR when
// it is set, else the one embedded in the binary (a build with -tags
// embedspa), else none (the API alone, for development behind Vite).
func spaFS(dir string) (fsys fs.FS, source string) {
	if dir != "" {
		return os.DirFS(dir), "dir " + dir
	}
	if web.Embedded {
		if sub, err := fs.Sub(web.Dist, "dist"); err == nil {
			if _, err := fs.Stat(sub, "index.html"); err == nil {
				return sub, "embedded"
			}
		}
	}
	return nil, "none"
}
