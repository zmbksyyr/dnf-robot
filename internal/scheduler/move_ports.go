package scheduler

import (
	"math"
	"time"

	robotcap "robot/internal/capability/robot"
	robotaction "robot/internal/capability/robotaction"
	robotconfig "robot/internal/capability/robotconfig"
	"robot/internal/shared"
)

func (m *RobotManager) moveService() robotaction.MoveService {
	return robotaction.MoveService{Env: moveActionEnv{manager: m}}
}

type moveActionEnv struct {
	manager *RobotManager
}

func (e moveActionEnv) DispatchMoveStep(info robotcap.Info, targetVillage, targetArea, targetX, targetY, step, steps, speed int, rc robotconfig.RuntimeConfig) error {
	x := info.X + (targetX-info.X)*step/steps
	y := info.Y + (targetY-info.Y)*step/steps
	previousX := info.X + (targetX-info.X)*(step-1)/steps
	previousY := info.Y + (targetY-info.Y)*(step-1)/steps
	command := shared.RuntimeMoveCommand{
		UID:      info.UID,
		Village:  targetVillage,
		Area:     targetArea,
		X:        x,
		Y:        y,
		MoveType: townMoveDirection(x-previousX, y-previousY),
		Speed:    speed,
	}
	if err := e.manager.doll.Move(command); err != nil {
		return err
	}
	if step == steps && command.MoveType != 5 {
		// Preserve the last segment before explicitly stopping at its endpoint.
		delay := time.Duration(rc.MoveStepDelayMS) * time.Millisecond
		if speed > 0 {
			travel := time.Duration(math.Hypot(float64(x-previousX), float64(y-previousY)) / float64(speed) * float64(time.Second))
			if travel > delay {
				delay = travel
			}
		}
		time.Sleep(delay)
		command.MoveType = 5
		if err := e.manager.doll.Move(command); err != nil {
			return err
		}
	}
	if step == steps && e.manager.positionWrites != nil {
		_ = e.manager.positionWrites.Queue(info, targetVillage, targetArea, targetX, targetY)
	}
	return nil
}

func townMoveDirection(dx, dy int) int {
	// Original Linux town directions use the numeric keypad: up=8,
	// left=4, right=6, down=2 and stop=5, including diagonals.
	direction := 5
	if dx < 0 {
		direction--
	} else if dx > 0 {
		direction++
	}
	if dy < 0 {
		direction += 3
	} else if dy > 0 {
		direction -= 3
	}
	return direction
}

func (e moveActionEnv) LoadMapCatalog() []shared.MapCatalogItem {
	return e.manager.loadMapCatalog()
}

func (e moveActionEnv) RandBetween(min, max int) int {
	return e.manager.randBetween(min, max)
}

func (e moveActionEnv) RuntimeStatus(uid int) (robotcap.RuntimeStatus, bool) {
	return e.manager.runtimeStatus(uid)
}

func (e moveActionEnv) RuntimeStatusMap() map[int]robotcap.RuntimeStatus {
	return e.manager.runtimeStatusMap()
}

func (e moveActionEnv) SelectRobots(req robotcap.CommandRequest) ([]robotcap.Info, error) {
	return e.manager.repo().SelectRobots(req)
}
