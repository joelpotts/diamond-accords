package gameevents

import (
	"fmt"
	"math"
	"math/rand/v2"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
)

// The weather hook (E10.1): at game start it draws the wind from the home
// park's exposure and sets it; the engine then reports it in a
// weather_report after the lineups. In the Sprawl the wind is the only
// weather (lore §7.6).
const (
	WeatherHookID         = "weather"
	WeatherFactory        = "gameevents.weather"
	WeatherFactoryVersion = "1"
	// WeatherPriority runs it before every other GameStart hook, so they
	// all see the wind.
	WeatherPriority = 10
)

// Wind generation.
const (
	maxGeneratedMph = 30.0
	prevailingShare = 0.5 // a park's prevailing direction, when it has one
)

func init() { hooks.Register(WeatherFactory, WeatherFactoryVersion, buildWeather) }

// GenerateWind draws a wind for a park: under a dome always calm, drawing
// nothing. Otherwise the speed is a normal around the park's mean,
// truncated to 0..30 and rounded to 1 mph; under 3 mph it's calm (no more
// draws), else the direction is the park's prevailing one half of the time
// (if it has one), or uniform over the eight. Draws, in order: the speed
// (redrawn until it's within 0..30), then the direction. The wind-shift
// flavor event (E10.6) uses it too, on its own stream.
func GenerateWind(r *rand.Rand, exp domain.WindExposure, dome bool) state.Wind {
	if dome {
		return state.Calm
	}
	mph := exp.MeanMph + exp.SDMph*r.NormFloat64()
	for tries := 1; (mph < 0 || mph > maxGeneratedMph) && tries < 100; tries++ {
		mph = exp.MeanMph + exp.SDMph*r.NormFloat64()
	}
	mph = math.Round(min(max(mph, 0), maxGeneratedMph))
	if mph < state.CalmUnder {
		return state.Wind{Mph: mph, Dir: domain.WindCalm}
	}
	if exp.Prevailing != "" && r.Float64() < prevailingShare {
		return state.Wind{Mph: mph, Dir: exp.Prevailing}
	}
	return state.Wind{Mph: mph, Dir: domain.WindDirs[r.IntN(len(domain.WindDirs))]}
}

// WeatherSpec is the weather hook's spec for a game in park. The park's
// exposure goes in the spec, so a replay uses the wind it was played with
// whatever the park becomes.
func WeatherSpec(park domain.Park) hooks.Spec {
	p := map[string]any{"meanMph": park.Wind.MeanMph, "sdMph": park.Wind.SDMph, "dome": park.Dome}
	if park.Wind.Prevailing != "" {
		p["prevailing"] = string(park.Wind.Prevailing)
	}
	return hooks.Spec{
		ID: WeatherHookID, Kind: hooks.KindGlobal, Factory: WeatherFactory, Version: WeatherFactoryVersion,
		Priority: WeatherPriority, Params: p,
	}
}

func buildWeather(s hooks.Spec, _ hooks.BuildEnv) (hooks.Hook, error) {
	h := &weather{}
	var ok bool
	mean, okMean := s.Params["meanMph"].(float64)
	sd, okSD := s.Params["sdMph"].(float64)
	if h.dome, ok = s.Params["dome"].(bool); !ok || !okMean || !okSD || mean < 0 || sd < 0 {
		return nil, fmt.Errorf("spec %s: want meanMph >= 0, sdMph >= 0 and dome", s.ID)
	}
	h.exp = domain.WindExposure{MeanMph: mean, SDMph: sd}
	if p, ok := s.Params["prevailing"].(string); ok {
		h.exp.Prevailing = domain.WindDir(p)
		if !h.exp.Prevailing.Valid() || h.exp.Prevailing == domain.WindCalm {
			return nil, fmt.Errorf("spec %s: prevailing %q", s.ID, p)
		}
	}
	return h, nil
}

// weather is the hook: one call, at GameStart.
type weather struct {
	exp  domain.WindExposure
	dome bool
}

func (*weather) ID() string            { return WeatherHookID }
func (*weather) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseGameStart} }
func (*weather) Priority() int         { return WeatherPriority }
func (*weather) Version() string       { return WeatherFactoryVersion }

func (h *weather) Handle(hc *hooks.Context) error {
	hc.SetWind(GenerateWind(hc.RNG, h.exp, h.dome))
	return nil
}
