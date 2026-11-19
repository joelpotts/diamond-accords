package code_test

import (
	"slices"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/abilities/code"
)

// Importing the package registers exactly the shipped code abilities.
func TestRegistered(t *testing.T) {
	if got := abilities.CodeIDs(); !slices.Equal(got, code.Shipped) {
		t.Errorf("registered %v, shipped %v", got, code.Shipped)
	}
}
