package marketapp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"robot/internal/foundation/hostprofile"
)

func (a *App) dfGameRRunning() bool {
	if runtime.GOOS != "linux" {
		pid, err := marketServicePIDForHost("game")
		return err == nil && pid > 0
	}
	name := filepath.Base(strings.TrimSpace(a.dfGameR))
	if name == "." || name == "/" || name == "" {
		name = "df_game_r"
	}
	out, err := exec.Command("pidof", name).Output()
	if err == nil && len(strings.Fields(string(out))) > 0 {
		return true
	}
	out, err = exec.Command("pgrep", "-f", "(^|/)"+regexp.QuoteMeta(name)+"( |$)").Output()
	return err == nil && len(strings.Fields(string(out))) > 0
}

func marketServicePIDForHost(name string) (int, error) {
	pid, err := hostprofile.ProcessID(name)
	if err == nil && pid == 0 {
		err = fmt.Errorf("host service %s is not running", name)
	}
	return pid, err
}

func marketProcessStartTime(pid int) (time.Time, error) {
	if runtime.GOOS == "windows" {
		return hostprofile.ProcessStartTime(pid)
	}
	return linuxProcessStartTime(pid)
}

func (a *App) stopMarketServiceForItemInfo(name, addr, bin string) error {
	if runtime.GOOS != "linux" {
		return hostprofile.StopService(name)
	}
	process := filepath.Base(strings.TrimSpace(bin))
	if process == "" || process == "." || process == "/" {
		return fmt.Errorf("%s stop failed: invalid process name %q", name, bin)
	}
	pid := marketServicePID(bin)
	if pid <= 0 && !tcpReady(addr, 200*time.Millisecond) {
		a.appendLog(LogEvent{Type: "market_service", Market: name, Status: marketLogStatusStopSkipped, Message: "process and port are already down"})
		return nil
	}
	// The server's /root/stop script uses SIGKILL for these legacy services.
	// They do not reliably handle SIGTERM, so waiting for graceful shutdown adds
	// a fixed delay before reaching the same result.
	if pid > 0 {
		target, err := os.FindProcess(pid)
		if err != nil {
			return err
		}
		if err := target.Kill(); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if marketServicePID(bin) <= 0 && !tcpReady(addr, 200*time.Millisecond) {
			a.appendLog(LogEvent{Type: "market_service", Market: name, Status: marketLogStatusKilled, Message: process})
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("%s stop timeout: %s still running or port still listening", name, process)
}

func marketServicePID(bin string) int {
	if runtime.GOOS != "linux" {
		for _, name := range []string{"auction", "point"} {
			s, ok := hostprofile.ServiceFor(name)
			if ok && filepath.Clean(s.Image) == filepath.Clean(bin) {
				pid, _ := hostprofile.ProcessID(name)
				return pid
			}
		}
		return 0
	}
	name := filepath.Base(strings.TrimSpace(bin))
	if name == "" || name == "." || name == "/" {
		return 0
	}
	target, err := filepath.EvalSymlinks(strings.TrimSpace(bin))
	if err != nil {
		return 0
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return 0
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		image, err := os.Readlink(filepath.Join("/proc", entry.Name(), "exe"))
		if err == nil && filepath.Clean(image) == target {
			return pid
		}
	}
	return 0
}

func prepareMarketServiceDir(dir string) error {
	if err := os.Chmod(dir, 0777); err != nil && !os.IsPermission(err) {
		return err
	}
	matches, err := filepath.Glob(filepath.Join(dir, "pid", "*.pid"))
	if err != nil {
		return err
	}
	for _, path := range matches {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
