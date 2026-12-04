package gear

import (
	"bytes"
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"

	configfiles "baseball-sim/config"
)

// Config is config/gear.yaml: how often each rarity is made and how much
// starting gear a new league gets.
type Config struct {
	RarityWeights Weights      `yaml:"rarityWeights"`
	StartingGear  StartingGear `yaml:"startingGear"`
}

// Weights are the rarity weights of every newly made piece (RollRarity).
type Weights struct {
	Standard  int `yaml:"standard"`
	Custom    int `yaml:"custom"`
	Prototype int `yaml:"prototype"`
}

func (w Weights) total() int { return w.Standard + w.Custom + w.Prototype }

// StartingGear is the new league's starting gear (Starting).
type StartingGear struct {
	// Rate is the chance each generated player starts with one Standard
	// piece, 0-1.
	Rate float64 `yaml:"rate"`
}

// ParseConfig decodes a gear config, rejecting unknown keys, and
// validates it.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("gear: config: %w", err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// DefaultConfig is the embedded config/gear.yaml.
func DefaultConfig() Config {
	c, err := ParseConfig(configfiles.GearYAML)
	if err != nil {
		panic(err) // the embedded file is part of the build
	}
	return c
}

// Validate reports every problem.
func (c Config) Validate() error {
	var errs []error
	w := c.RarityWeights
	if w.Standard < 0 || w.Custom < 0 || w.Prototype < 0 {
		errs = append(errs, fmt.Errorf("rarityWeights %+v: no weight may be negative", w))
	}
	if w.total() <= 0 {
		errs = append(errs, errors.New("rarityWeights: want a positive total"))
	}
	if r := c.StartingGear.Rate; r < 0 || r > 1 {
		errs = append(errs, fmt.Errorf("startingGear.rate %v: want 0-1", r))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("gear: config: %w", err)
	}
	return nil
}
