package gen

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// Names are the word lists player and team names are drawn from.
type Names struct {
	First, Last, Nicknames []string // players
	Cities, Teams          []string // team cities and team nicknames
}

// LoadNames reads first.txt, last.txt, nicknames.txt, cities.txt and
// teams.txt from dir (normally content/names).
func LoadNames(dir string) (Names, error) { return LoadNamesFS(os.DirFS(dir)) }

// LoadNamesFS is LoadNames for any fs.FS.
func LoadNamesFS(fsys fs.FS) (Names, error) {
	var n Names
	for _, f := range []struct {
		file string
		dst  *[]string
	}{
		{"first.txt", &n.First},
		{"last.txt", &n.Last},
		{"nicknames.txt", &n.Nicknames},
		{"cities.txt", &n.Cities},
		{"teams.txt", &n.Teams},
	} {
		lines, err := readList(fsys, f.file)
		if err != nil {
			return Names{}, err
		}
		*f.dst = lines
	}
	return n, nil
}

// readList returns the non-empty, non-comment (#) lines of a file, trimmed,
// in file order.
func readList(fsys fs.FS, name string) ([]string, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("gen: names: %w", err)
	}
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("gen: names: %s: %w", name, err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("gen: names: %s is empty", name)
	}
	return out, nil
}
