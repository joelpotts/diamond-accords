package engine

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// forbidden lists imports the engine must never use: anything that does
// I/O, reads a clock or uses global randomness would break determinism
// (same seed and setup => same game) or purity (the runner, not the engine,
// talks to the outside world). E0.3's lint will enforce the same rules.
var forbidden = []string{
	"os", "os/exec", "io", "io/fs", "io/ioutil", "net", "syscall", "path/filepath",
	"database/sql", "log", "log/slog", "time", "math/rand", "crypto/rand",
	"baseball-sim/internal/store", "baseball-sim/internal/config",
	"baseball-sim/internal/runner", "baseball-sim/internal/realtime",
}

// tools are directories under internal/engine that are build-time
// generators, not part of the engine, and may do I/O.
var tools = []string{"events/gen", "trajectory/gen"}

// isForbidden matches standard-library entries exactly ("math/rand" bans
// v1 but not "math/rand/v2", which the engine must use) and this module's
// packages by prefix (internal/config bans internal/config/simcfg too).
func isForbidden(path string) bool {
	for _, f := range forbidden {
		if path == f || (strings.HasPrefix(f, "baseball-sim/") && strings.HasPrefix(path, f+"/")) {
			return true
		}
	}
	return false
}

// TestEngineIsPure checks internal/engine and internal/hooks, which the
// engine imports (E8.1), and internal/teamabilities, whose hooks it runs
// (E21.3).
func TestEngineIsPure(t *testing.T) {
	files := 0
	for _, root := range []string{".", "../hooks", "../teamabilities"} {
		walkPure(t, root, &files)
	}
	if files < 10 {
		t.Fatalf("only %d files checked; is the walk broken?", files)
	}
}

func walkPure(t *testing.T, root string, files *int) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		for _, tool := range tools {
			if d.IsDir() && path == filepath.FromSlash(tool) {
				return filepath.SkipDir
			}
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		*files++
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if isForbidden(p) || root != "." && p == "baseball-sim/internal/engine" {
				t.Errorf("%s imports %q", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
