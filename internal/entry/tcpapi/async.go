package tcpapi

import (
	"fmt"
	"sync"

	robotcap "robot/internal/capability/robot"
	foundationlog "robot/internal/foundation/log"
	"robot/internal/scheduler"
)

var asyncActions sync.Map

func queueRobotAction(manager *scheduler.RobotManager, name, scope string, fn func() (string, error)) string {
	if _, loaded := asyncActions.LoadOrStore(name, true); loaded {
		return wrapResult(map[string]interface{}{"ok": true, "result": map[string]interface{}{"state": "running"}})
	}
	finish, ok := manager.BeginBackgroundWork()
	if !ok {
		asyncActions.Delete(name)
		return wrapResult(map[string]interface{}{"ok": false, "error": "robot manager is shutting down"})
	}
	op := manager.BeginOperation(name, scope)
	go func() {
		defer asyncActions.Delete(name)
		defer finish()
		defer func() {
			if rec := recover(); rec != nil {
				err := fmt.Errorf("panic: %v", rec)
				manager.CompleteOperation(op.ID, "", err)
				logRobotActionf("[WebAction] %s panic err=%v\n", name, rec)
			}
		}()
		summary, err := fn()
		manager.CompleteOperation(op.ID, summary, err)
	}()
	return wrapResult(map[string]interface{}{"ok": true, "result": map[string]interface{}{"state": "queued", "operation": op}})
}

func queueExclusiveAction(manager *scheduler.RobotManager, name string, fn func()) string {
	if _, loaded := asyncActions.LoadOrStore(name, true); loaded {
		return wrapResult(map[string]interface{}{"ok": true, "result": map[string]interface{}{"state": "running"}})
	}
	finish, ok := manager.BeginBackgroundWork()
	if !ok {
		asyncActions.Delete(name)
		return wrapResult(map[string]interface{}{"ok": false, "error": "robot manager is shutting down"})
	}
	go func() {
		defer asyncActions.Delete(name)
		defer finish()
		defer func() {
			if rec := recover(); rec != nil {
				logRobotActionf("[WebAction] %s panic err=%v\n", name, rec)
			}
		}()
		fn()
	}()
	return wrapResult(map[string]interface{}{"ok": true, "result": map[string]interface{}{"state": "queued"}})
}

func robotCommandOperationResult(name string, res robotcap.CommandResult, err error) (string, error) {
	if err == nil && res.Failed > 0 {
		detail := ""
		for _, item := range res.Robots {
			if !item.OK && item.Message != "" {
				detail = fmt.Sprintf(": uid=%d %s", item.UID, item.Message)
				break
			}
		}
		err = fmt.Errorf("%d/%d robot actions failed%s", res.Failed, res.Requested, detail)
	}
	if err == nil && res.Confirmed < res.Requested {
		err = fmt.Errorf("%d/%d robot actions not confirmed", res.Requested-res.Confirmed, res.Requested)
	}
	summary := robotcap.CommandOperationSummary(res, nil)
	if err != nil {
		logRobotActionf("[WebAction] %s failed %s err=%v\n", name, summary, err)
	} else {
		logRobotActionf("[WebAction] %s done %s\n", name, summary)
	}
	return summary, err
}

func logRobotActionf(format string, args ...interface{}) {
	foundationlog.Robotf(format, args...)
}
