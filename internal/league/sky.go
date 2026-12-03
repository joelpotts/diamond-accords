package league

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/engine/rng"
)

// SkyColor is a named sky colour (content/sky/colors.yaml, E18.2). At a
// season's close the champion's colours choose next season's sky: public
// text that never says why.
type SkyColor struct {
	Name string `yaml:"name"`
	Hex  string `yaml:"hex"` // #RRGGBB, upper case
}

// MinSkyColors is the fewest entries the sky list may have.
const MinSkyColors = 12

// SkyColorsFile is the file LoadSkyColors reads.
const SkyColorsFile = "sky/colors.yaml"

var skyHex = regexp.MustCompile(`^#[0-9A-F]{6}$`)

// LoadSkyColors reads and validates sky/colors.yaml from fsys (the content
// directory). Every problem is reported, with the file and entry.
func LoadSkyColors(fsys fs.FS) ([]SkyColor, error) {
	data, err := fs.ReadFile(fsys, SkyColorsFile)
	if err != nil {
		return nil, fmt.Errorf("league: sky colours: %w", err)
	}
	var doc struct {
		Colors []SkyColor `yaml:"colors"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("league: %s: %w", SkyColorsFile, err)
	}
	var errs []error
	names, hexes := map[string]int{}, map[string]int{}
	for i, c := range doc.Colors {
		at := fmt.Sprintf("%s: color %d (%s)", SkyColorsFile, i+1, c.Name)
		if n := len([]rune(c.Name)); n < 3 || n > 30 {
			errs = append(errs, fmt.Errorf("%s: name has %d characters, want 3-30", at, n))
		}
		if prev, dup := names[strings.ToLower(c.Name)]; dup {
			errs = append(errs, fmt.Errorf("%s: name repeats color %d", at, prev))
		}
		names[strings.ToLower(c.Name)] = i + 1
		if !skyHex.MatchString(c.Hex) {
			errs = append(errs, fmt.Errorf("%s: hex %q: want #RRGGBB in upper case", at, c.Hex))
		}
		if prev, dup := hexes[c.Hex]; dup {
			errs = append(errs, fmt.Errorf("%s: hex %s repeats color %d", at, c.Hex, prev))
		}
		hexes[c.Hex] = i + 1
	}
	if len(doc.Colors) < MinSkyColors {
		errs = append(errs, fmt.Errorf("%s: %d colors, want at least %d", SkyColorsFile, len(doc.Colors), MinSkyColors))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("league: invalid sky colours:\n%w", err)
	}
	return doc.Colors, nil
}

// rgb parses #RRGGBB (either case).
func rgb(hex string) ([3]int, bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return [3]int{}, false
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return [3]int{}, false
	}
	return [3]int{int(v >> 16 & 0xFF), int(v >> 8 & 0xFF), int(v & 0xFF)}, true
}

// PickSky is next season's sky (pure): one of the champion's colours, at
// index rng.Hash64(seasonSeed, "sky", championID) % len, then the named
// colour nearest to it (squared RGB distance; the first in file order on a
// tie). Colours that don't parse are skipped; a champion with none gets
// the first entry. sky must not be empty.
func PickSky(seasonSeed uint64, championID string, championColors []string, sky []SkyColor) SkyColor {
	var valid [][3]int
	for _, c := range championColors {
		if v, ok := rgb(c); ok {
			valid = append(valid, v)
		}
	}
	if len(valid) == 0 {
		return sky[0]
	}
	want := valid[rng.Hash64(seasonSeed, "sky", championID)%uint64(len(valid))]
	best, bestD := 0, -1
	for i, s := range sky {
		v, _ := rgb(s.Hex)
		d := 0
		for k := range 3 {
			d += (v[k] - want[k]) * (v[k] - want[k])
		}
		if bestD < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return sky[best]
}
