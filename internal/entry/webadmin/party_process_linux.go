//go:build linux

package webadmin

import "robot/internal/foundation/process"

func withStoppedProcess(pid int, fn func() error) error { return process.WithStoppedProcess(pid, fn) }

func gamePIDForPort(port int) (int, error) { return gamePIDForPortLinux(port) }
