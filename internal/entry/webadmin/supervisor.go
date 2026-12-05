package webadmin

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"time"

	"robot/internal/foundation/config"
	foundationlog "robot/internal/foundation/log"
	"robot/internal/foundation/process"
)

const webAdminShutdownTimeout = 6 * time.Second
const MaxSupervisorConfigBytes = 1 << 20

func StartSupervisor(cfg *config.SysConfig) func() {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			cmd, lifetime, err := startChild(cfg)
			if err != nil {
				foundationlog.Robotf("web admin start failed: %v\n", err)
				select {
				case <-stop:
					return
				case <-time.After(3 * time.Second):
					continue
				}
			}
			pid := 0
			if cmd.Process != nil {
				pid = cmd.Process.Pid
			}
			foundationlog.Robotf("web admin listening on %s pid=%d\n", fmt.Sprintf("0.0.0.0:%d", cfg.WebPort), pid)
			waitCh := make(chan error, 1)
			go func() { waitCh <- cmd.Wait() }()
			select {
			case <-stop:
				_ = lifetime.Close()
				if cmd.Process != nil {
					select {
					case <-waitCh:
					case <-time.After(webAdminShutdownTimeout):
						foundationlog.Robotf("web admin graceful shutdown timed out pid=%d; killing\n", pid)
						_ = cmd.Process.Kill()
						<-waitCh
					}
				}
				return
			case err := <-waitCh:
				_ = lifetime.Close()
				foundationlog.Robotf("web admin exited pid=%d err=%v; restarting\n", pid, err)
				select {
				case <-stop:
					return
				case <-time.After(2 * time.Second):
				}
			}
		}
	}()
	return func() {
		close(stop)
		<-done
	}
}

func startChild(cfg *config.SysConfig) (*exec.Cmd, *os.File, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	robotAddr := fmt.Sprintf("127.0.0.1:%d", cfg.RobotPort)
	webAddr := fmt.Sprintf("0.0.0.0:%d", cfg.WebPort)
	snapshot, err := json.Marshal(cfg)
	if err != nil {
		return nil, nil, err
	}
	if len(snapshot) > MaxSupervisorConfigBytes {
		return nil, nil, fmt.Errorf("web admin config snapshot exceeds %d bytes", MaxSupervisorConfigBytes)
	}
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	defer readEnd.Close()
	cmd := process.BackgroundCommand(exe, "--web-admin", "--web-parent-stdin", "--robot-addr", robotAddr, "--web-addr", webAddr)
	cmd.Stdin = readEnd
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = writeEnd.Close()
		return nil, nil, err
	}
	// Only the parent owns the writer. A crash closes it in the kernel even
	// when the supervisor never gets a chance to request shutdown.
	if _, err := writeEnd.Write(append(snapshot, '\n')); err != nil {
		_ = writeEnd.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, nil, err
	}
	return cmd, writeEnd, nil
}
