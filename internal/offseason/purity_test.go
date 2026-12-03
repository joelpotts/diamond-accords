package offseason

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// forbidden lists what the offseason must not import: it is a pure
// function of league state, season results and seeds, so no I/O, no clock,
// no global randomness and nothing that talks to the database or the
// server. io/fs is allowed: the loaders take an fs.FS and callers pass
// os.DirFS.
var forbidden = []string{
	"os", "os/exec", "io", "io/ioutil", "net", "syscall", "path/filepath",
	"database/sql", "log", "log/slog", "time", "math/rand", "crypto/rand",
	"baseball-sim/internal/store", "baseball-sim/internal/runner",
	"baseball-sim/internal/realtime", "baseball-sim/internal/api",
}

func TestPackageIsPure(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			for _, bad := range forbidden {
				if p == bad || strings.HasPrefix(p, bad+"/") && strings.HasPrefix(bad, "baseball-sim/") {
					t.Errorf("%s imports %q", path, p)
				}
			}
		}
	}
	if checked < 5 {
		t.Fatalf("only %d files checked; is the glob broken?", checked)
	}
}
