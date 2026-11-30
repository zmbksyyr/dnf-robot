//go:build windows

package webadmin

import (
	"fmt"
	"strconv"
	"strings"

	"robot/internal/foundation/hostprofile"
	"robot/internal/foundation/process"
)

func gamePIDForPort(port int) (int, error) {
	if port <= 0 || port > 65535 {
		return 0, fmt.Errorf("invalid game port %d", port)
	}
	data, err := process.BackgroundCommand("netstat", "-ano", "-p", "tcp").Output()
	if err != nil {
		return 0, fmt.Errorf("read listening ports: %w", err)
	}
	suffix := ":" + strconv.Itoa(port)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[0], "TCP") ||
			!strings.EqualFold(fields[3], "LISTENING") || !strings.HasSuffix(fields[1], suffix) {
			continue
		}
		pid, parseErr := strconv.Atoi(fields[4])
		if parseErr != nil || pid <= 0 {
			continue
		}
		verified, verifyErr := hostprofile.ProcessID("game")
		if verifyErr != nil {
			return 0, verifyErr
		}
		if verified != pid {
			return 0, fmt.Errorf("port %d belongs to another game process", port)
		}
		return pid, nil
	}
	return 0, fmt.Errorf("%w on port %d", errPartyCompatUnavailable, port)
}

func withStoppedProcess(pid int, fn func() error) error { return process.WithStoppedProcess(pid, fn) }
