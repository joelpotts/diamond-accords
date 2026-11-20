package abilities

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/domain"
)

// Config is config/ability_balance.yaml: the flag thresholds.
type Config struct {
	// Confidence is the level of the reported CIs (0.95).
	Confidence float64 `yaml:"confidence" json:"confidence"`
	// WinPctStrong: |win% delta| above it is strong.
	WinPctStrong float64 `yaml:"winPctStrong" json:"winPctStrong"`
	// MinProcsPerGame: below it an ability is weak.
	MinProcsPerGame float64 `yaml:"minProcsPerGame" json:"minProcsPerGame"`
	// SignZ is the |delta / SE| a move against polarity needs to be flagged.
	SignZ float64 `yaml:"signZ" json:"signZ"`
	// Thresholds are, per metric, the move that makes an ability strong.
	Thresholds map[string]float64 `yaml:"thresholds" json:"thresholds"`
	// Placements are the positions fielders play in an A/B run, by ability
	// ID. A fielder without one plays right field.
	Placements map[string]string `yaml:"placements" json:"placements,omitempty"`
}

// Flags.
const (
	FlagNone           = ""
	FlagStrong         = "strong"
	FlagWeak           = "weak"
	FlagUnexpectedSign = "unexpected_sign"
)

// LoadConfig reads and validates a thresholds file; unknown keys are an
// error, and every problem is reported.
func LoadConfig(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	return ParseConfig(b, path)
}

// ParseConfig is LoadConfig for bytes; name is for error messages.
func ParseConfig(b []byte, name string) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("abilities: %s: %w", name, err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, fmt.Errorf("abilities: %s: %w", name, err)
	}
	return c, nil
}

// Validate reports every problem with the thresholds.
func (c Config) Validate() error {
	var errs []error
	if !(c.Confidence > 0 && c.Confidence < 1) {
		errs = append(errs, fmt.Errorf("confidence %v: want between 0 and 1", c.Confidence))
	}
	if !(c.WinPctStrong > 0 && c.WinPctStrong < 1) {
		errs = append(errs, fmt.Errorf("winPctStrong %v: want a fraction above 0", c.WinPctStrong))
	}
	if c.MinProcsPerGame < 0 {
		errs = append(errs, fmt.Errorf("minProcsPerGame %v: can't be negative", c.MinProcsPerGame))
	}
	if !(c.SignZ > 0) {
		errs = append(errs, fmt.Errorf("signZ %v: want above 0", c.SignZ))
	}
	for _, name := range AllMetricNames() {
		if v, ok := c.Thresholds[name]; !ok || !(v > 0) {
			errs = append(errs, fmt.Errorf("thresholds.%s: want a number above 0", name))
		}
	}
	for name := range c.Thresholds {
		if !slices.Contains(AllMetricNames(), name) {
			errs = append(errs, fmt.Errorf("thresholds.%s: not a metric (want one of %s)", name, strings.Join(AllMetricNames(), ", ")))
		}
	}
	for id, pos := range c.Placements {
		if _, err := ParsePosition(pos); err != nil {
			errs = append(errs, fmt.Errorf("placements.%s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// ParsePosition reads a position name (RF, SS, ...).
func ParsePosition(s string) (domain.Position, error) {
	var p domain.Position
	if err := p.UnmarshalText([]byte(strings.ToUpper(s))); err != nil || p == domain.PosUnknown {
		return 0, fmt.Errorf("position %q: want P, C, 1B, 2B, 3B, SS, LF, CF or RF", s)
	}
	return p, nil
}

// z is the two-sided normal quantile for the confidence level.
func (c Config) z() float64 { return normalQuantile(1 - (1-c.Confidence)/2) }
