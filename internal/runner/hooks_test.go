package runner_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"baseball-sim/internal/hooks"
	"baseball-sim/internal/runner"
)

type failingHook struct {
	id    string
	phase hooks.Phase
	panic bool
}

func (h failingHook) ID() string            { return h.id }
func (h failingHook) Phases() []hooks.Phase { return []hooks.Phase{h.phase} }
func (h failingHook) Priority() int         { return 0 }
func (h failingHook) Handle(*hooks.Context) error {
	if h.panic {
		panic("hook blew up")
	}
	return errors.New("hook said no")
}

// The engine collects hook failures; the runner logs each one once: a
// panic (the hook is disabled) as an error, a returned error as a warning.
func TestRunnerLogsHookDiagnostics(t *testing.T) {
	setup, deps, _ := realGame(t, 7)
	setup.Hooks = []hooks.Hook{
		failingHook{id: "panicky", phase: hooks.PhaseInningStart, panic: true},
		failingHook{id: "grumpy", phase: hooks.PhaseGameEnd},
	}
	var buf bytes.Buffer
	deps.Logger = slog.New(slog.NewTextHandler(&buf, nil))
	r, err := runner.New(setup, deps, runner.Options{Pace: 0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(context.Background()); err != nil {
		t.Fatalf("a failing hook stopped the game: %v", err)
	}
	var failed []string
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, `msg="hook failed"`) {
			failed = append(failed, line)
		}
	}
	if len(failed) != 2 {
		t.Fatalf("logged %d hook failures, want 2:\n%s", len(failed), strings.Join(failed, "\n"))
	}
	if !strings.Contains(failed[0], "level=ERROR") || !strings.Contains(failed[0], "hook_id=panicky") ||
		!strings.Contains(failed[0], "phase=InningStart") || !strings.Contains(failed[0], "panic=true") {
		t.Errorf("panic line: %s", failed[0])
	}
	if !strings.Contains(failed[1], "level=WARN") || !strings.Contains(failed[1], "hook_id=grumpy") ||
		!strings.Contains(failed[1], "hook said no") {
		t.Errorf("error line: %s", failed[1])
	}
}
