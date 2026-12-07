package narration

import (
	"strconv"
	"strings"
)

// colourWords are the plain words narration uses for team colours (E23.4),
// with the colour each stands for. Team colours are generated, so nothing
// stores a name: colourWord picks the nearest of these. Order matters for
// ties (the earlier word wins).
var colourWords = []struct {
	word    string
	r, g, b int
}{
	{"white", 0xF5, 0xF5, 0xF5}, {"silver", 0xC0, 0xC0, 0xC0}, {"grey", 0x80, 0x80, 0x80},
	{"black", 0x1A, 0x1A, 0x1A}, {"red", 0xD0, 0x30, 0x30}, {"crimson", 0x9B, 0x1B, 0x30},
	{"orange", 0xF0, 0x80, 0x20}, {"gold", 0xD4, 0xAF, 0x37}, {"yellow", 0xF2, 0xD0, 0x24},
	{"lime", 0x9A, 0xCD, 0x32}, {"green", 0x2E, 0x8B, 0x57}, {"teal", 0x13, 0x80, 0x86},
	{"cyan", 0x30, 0xC0, 0xD0}, {"sky blue", 0x87, 0xCE, 0xEB}, {"blue", 0x20, 0x50, 0xC0},
	{"navy", 0x1F, 0x2A, 0x5A}, {"purple", 0x6A, 0x3D, 0x9A}, {"lavender", 0xB8, 0xA6, 0xE0},
	{"pink", 0xF0, 0x80, 0xB0}, {"magenta", 0xC0, 0x20, 0x90}, {"brown", 0x7A, 0x4A, 0x2A},
	{"tan", 0xD2, 0xB4, 0x8C}, {"cream", 0xF3, 0xE9, 0xC6}, {"chrome", 0xA8, 0xB0, 0xB8},
}

// colourWord is the nearest colour word (squared RGB distance; ties go to
// the earlier word) to hex, "#RRGGBB" or "RRGGBB"; "" when hex isn't one.
func colourWord(hex string) string {
	h := strings.TrimPrefix(hex, "#")
	if len(h) != 6 {
		return ""
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return ""
	}
	r, g, b := int(v>>16&0xFF), int(v>>8&0xFF), int(v&0xFF)
	best, bestD := "", -1
	for _, c := range colourWords {
		d := (r-c.r)*(r-c.r) + (g-c.g)*(g-c.g) + (b-c.b)*(b-c.b)
		if bestD < 0 || d < bestD {
			best, bestD = c.word, d
		}
	}
	return best
}
