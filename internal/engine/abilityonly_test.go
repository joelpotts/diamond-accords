package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
)

// abilityOnly are the attributes the engine must never read (E24.4): only
// abilities scale with them, from their game-start values.
var abilityOnly = []string{"Leadership", "Stamina", "Durability"}

// abilityOnlyReads lists every read of an ability-only attribute in the
// Go source under root (tests and the tools generators skipped): a
// selector domain.<Attr> or a string literal naming one.
func abilityOnlyReads(t *testing.T, root string) (found []string, files int) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		for _, tool := range tools {
			if d.IsDir() && path == filepath.Join(root, filepath.FromSlash(tool)) {
				return filepath.SkipDir
			}
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		files++
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && id.Name == "domain" && slices.Contains(abilityOnly, x.Sel.Name) {
					found = append(found, fmt.Sprintf("%s: domain.%s", fset.Position(x.Pos()), x.Sel.Name))
				}
			case *ast.BasicLit:
				if x.Kind == token.STRING {
					if s, err := strconv.Unquote(x.Value); err == nil && slices.Contains(abilityOnly, s) {
						found = append(found, fmt.Sprintf("%s: %q", fset.Position(x.Pos()), s))
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found, files
}

// The engine never reads Leadership, Stamina or Durability (E24.4).
func TestEngineNeverReadsAbilityOnlyAttributes(t *testing.T) {
	found, files := abilityOnlyReads(t, ".")
	if files < 20 {
		t.Fatalf("only %d files checked; is the walk broken?", files)
	}
	for _, f := range found {
		t.Errorf("%s: the engine reads an ability-only attribute; only abilities may (E24.4)", f)
	}
}

// The check finds a read, naming the file and line.
func TestAbilityOnlyCheckFindsReads(t *testing.T) {
	dir := t.TempDir()
	src := "package x\n\nimport \"baseball-sim/internal/domain\"\n\nvar _ = domain.Stamina\n\nvar _, _ = domain.AttrByKey(\"Leadership\")\n"
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	found, _ := abilityOnlyReads(t, dir)
	if len(found) != 2 || !strings.Contains(found[0], "x.go:5:") || !strings.Contains(found[0], "domain.Stamina") ||
		!strings.Contains(found[1], "x.go:7:") || !strings.Contains(found[1], `"Leadership"`) {
		t.Errorf("found %v", found)
	}
}

// Every AbilityOnly attribute is one the check bans, so a fourth can't slip
// through.
func TestAbilityOnlyListIsComplete(t *testing.T) {
	var keys []string
	for _, d := range domain.AbilityOnlyAttrs() {
		keys = append(keys, d.Key)
	}
	got, want := slices.Sorted(slices.Values(keys)), slices.Sorted(slices.Values(abilityOnly))
	if !slices.Equal(got, want) {
		t.Errorf("AbilityOnly attributes %v, the check bans %v", got, want)
	}
}
