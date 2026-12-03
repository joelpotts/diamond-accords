package kit_test

import (
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
)

func TestAmountFrom(t *testing.T) {
	a := kit.AmountFrom{Attr: "Leadership", Per: 5, Min: 2, Max: 8}
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ v, want int }{{1, 2}, {50, 2}, {65, 3}, {70, 4}, {80, 6}, {90, 8}, {100, 8}} {
		if got := a.Amount(kit.Scaled{Leadership: c.v}); got != c.want {
			t.Errorf("Leadership %d: %d, want %d", c.v, got, c.want)
		}
	}
	// Below "above" the value is negative and floors (-1.8 -> -2, never 0
	// toward zero); min then lifts it, so the floor only shows as min.
	// From "above" up: (84-70)/5 = 2.8 -> 2, (85-70)/5 = 3.
	neg := kit.AmountFrom{Attr: "Stamina", Per: 5, Min: 1, Max: 20, Above: ptr(70)}
	for _, c := range []struct{ v, want int }{{61, 1}, {69, 1}, {70, 1}, {84, 2}, {85, 3}} {
		if got := neg.Amount(kit.Scaled{Stamina: c.v}); got != c.want {
			t.Errorf("Stamina %d above 60: %d, want %d", c.v, got, c.want)
		}
	}
}

func TestLimitFrom(t *testing.T) {
	l := kit.LimitFrom{Attr: "Stamina", Per: 20, Min: 1}
	if err := l.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ v, want int }{{1, 1}, {39, 1}, {40, 2}, {60, 3}, {100, 5}} {
		if got := l.Limit(kit.Scaled{Stamina: c.v}); got != c.want {
			t.Errorf("Stamina %d: %d, want %d", c.v, got, c.want)
		}
	}
	capped := kit.LimitFrom{Attr: "Durability", Per: 10, Min: 1, Max: 3}
	if got := capped.Limit(kit.Scaled{Durability: 100}); got != 3 {
		t.Errorf("capped: %d", got)
	}
}

func TestScaleValidation(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"amount attr":   {kit.AmountFrom{Attr: "Contact", Per: 5, Min: 1, Max: 8}.Validate(), `amount_from.attr "Contact": want Leadership, Stamina or Durability`},
		"amount per 0":  {kit.AmountFrom{Attr: "Leadership", Per: 0, Min: 1, Max: 8}.Validate(), "amount_from.per 0"},
		"amount min 0":  {kit.AmountFrom{Attr: "Leadership", Per: 5, Min: 0, Max: 8}.Validate(), "amount_from.min 0"},
		"amount max":    {kit.AmountFrom{Attr: "Leadership", Per: 5, Min: 3, Max: 2}.Validate(), "amount_from.max 2"},
		"amount max 21": {kit.AmountFrom{Attr: "Leadership", Per: 5, Min: 3, Max: 21}.Validate(), "amount_from.max 21"},
		"limit attr":    {kit.LimitFrom{Attr: "Clutch", Per: 20, Min: 1}.Validate(), `limit_from.attr "Clutch"`},
		"limit per 0":   {kit.LimitFrom{Attr: "Stamina", Per: 0, Min: 1}.Validate(), "limit_from.per 0"},
		"limit min 0":   {kit.LimitFrom{Attr: "Stamina", Per: 20, Min: 0}.Validate(), "limit_from.min 0"},
		"limit max":     {kit.LimitFrom{Attr: "Stamina", Per: 20, Min: 2, Max: 1}.Validate(), "limit_from.max 1"},
	} {
		if c.err == nil || !strings.Contains(c.err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, c.err, c.want)
		}
	}
	if _, err := (kit.Scaled{}).Get("Power"); err == nil {
		t.Error("Get(Power) works")
	}
}

func TestScaledOfAndLimiter(t *testing.T) {
	var a domain.Attributes
	a.Set(domain.Leadership, 81)
	a.Set(domain.Stamina, 42)
	a.Set(domain.Durability, 7)
	if s := kit.ScaledOf(a); s != (kit.Scaled{Leadership: 81, Stamina: 42, Durability: 7}) {
		t.Errorf("ScaledOf %+v", s)
	}
	l := kit.Limiter{Max: 2}
	var took []bool
	for range 3 {
		took = append(took, l.Take())
	}
	if !slices.Equal(took, []bool{true, true, false}) || !l.Done() || l.Used != 2 {
		t.Errorf("limiter %+v, took %v", l, took)
	}
	unlimited := kit.Limiter{}
	for range 100 {
		if !unlimited.Take() {
			t.Fatal("an unlimited limiter stopped")
		}
	}
}

func ptr(n int) *int { return &n }
