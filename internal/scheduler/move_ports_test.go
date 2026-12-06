package scheduler

import (
	"errors"
	"testing"

	robotcap "robot/internal/capability/robot"
	robotconfig "robot/internal/capability/robotconfig"
	"robot/internal/shared"
)

type townMoveRuntime struct {
	noopRuntime
	commands []shared.RuntimeMoveCommand
	failAt   int
	err      error
}

func (r *townMoveRuntime) Move(command shared.RuntimeMoveCommand) error {
	r.commands = append(r.commands, command)
	if len(r.commands) == r.failAt {
		return r.err
	}
	return nil
}

func TestTownMoveDirectionsMatchOriginalLinux(t *testing.T) {
	for _, tc := range []struct{ dx, dy, direction int }{
		{-100, -40, 7}, {0, -40, 8}, {100, -40, 9},
		{-100, 0, 4}, {0, 0, 5}, {100, 0, 6},
		{-100, 40, 1}, {0, 40, 2}, {100, 40, 3},
	} {
		if got := shared.TownMoveDirection(tc.dx, tc.dy); got != tc.direction {
			t.Errorf("direction(%d,%d)=%d, want %d", tc.dx, tc.dy, got, tc.direction)
		}
	}
}

func TestTownMoveReportsCurrentPositionAndStopsBeforeSegmentPause(t *testing.T) {
	runtime := &townMoveRuntime{}
	env := moveActionEnv{manager: &RobotManager{doll: runtime}}
	info := robotcap.Info{UID: 101, Village: 1, Area: 0, X: 100, Y: 100}
	// A configured fixed stop must not turn actual movement into a slide.
	rc := robotconfig.RuntimeConfig{MoveType: 5}
	for step := 1; step <= 3; step++ {
		if err := env.DispatchMoveStep(info, 1, 0, 105, 97, step, 3, 65535, rc); err != nil {
			t.Fatal(err)
		}
		want := 2 * step
		if len(runtime.commands) != want {
			t.Fatalf("step %d sent %d commands, want %d", step, len(runtime.commands), want)
		}
	}
	for i, command := range runtime.commands {
		want := 9
		if i%2 == 1 {
			want = 5
		}
		if command.UID != info.UID || command.Village != 1 || command.Area != 0 || command.MoveType != want {
			t.Fatalf("command %d = %+v", i, command)
		}
	}
	if first := runtime.commands[0]; first.X != 100 || first.Y != 100 {
		t.Fatalf("movement started at a future endpoint: %+v", first)
	}
	last := runtime.commands[len(runtime.commands)-1]
	if last.X != 105 || last.Y != 97 || last.Speed != 65535 {
		t.Fatalf("stop changed destination or speed: %+v", last)
	}
}

func TestTownMoveBoundsPositionCorrectionsDuringLongSegment(t *testing.T) {
	runtime := &townMoveRuntime{}
	env := moveActionEnv{manager: &RobotManager{doll: runtime}}
	if err := env.DispatchMoveStep(robotcap.Info{UID: 101, X: 100, Y: 100}, 1, 0, 220, 140, 1, 1, 65535, robotconfig.RuntimeConfig{}); err != nil {
		t.Fatal(err)
	}
	previous := runtime.commands[0]
	for i, command := range runtime.commands {
		dx, dy := command.X-previous.X, command.Y-previous.Y
		if dx < 0 || dx > 12 || dy < 0 || dy > 12 {
			t.Fatalf("unbounded correction %d: %+v -> %+v", i, previous, command)
		}
		if i < len(runtime.commands)-1 && command.MoveType != 3 {
			t.Fatalf("movement stopped before reaching segment endpoint: %+v", command)
		}
		previous = command
	}
	if previous.X != 220 || previous.Y != 140 || previous.MoveType != 5 {
		t.Fatalf("final stop = %+v", previous)
	}
}

func TestTownMoveDoesNotInventMotionForRoundedZeroSegment(t *testing.T) {
	runtime := &townMoveRuntime{}
	env := moveActionEnv{manager: &RobotManager{doll: runtime}}
	if err := env.DispatchMoveStep(robotcap.Info{UID: 101, X: 100, Y: 100}, 1, 0, 101, 100, 1, 8, 200, robotconfig.RuntimeConfig{MoveType: 6}); err != nil {
		t.Fatal(err)
	}
	if len(runtime.commands) != 1 || runtime.commands[0].MoveType != 5 {
		t.Fatalf("zero-length step = %+v", runtime.commands)
	}
}

func TestTownMovePropagatesMoveAndStopFailures(t *testing.T) {
	for _, failAt := range []int{1, 2} {
		runtime := &townMoveRuntime{failAt: failAt, err: errors.New("move transport unavailable")}
		env := moveActionEnv{manager: &RobotManager{doll: runtime}}
		err := env.DispatchMoveStep(robotcap.Info{UID: 101, X: 100, Y: 100}, 1, 0, 102, 100, 2, 2, 65535, robotconfig.RuntimeConfig{})
		if !errors.Is(err, runtime.err) || len(runtime.commands) != failAt {
			t.Fatalf("failure at %d: commands=%+v error=%v", failAt, runtime.commands, err)
		}
	}
}
