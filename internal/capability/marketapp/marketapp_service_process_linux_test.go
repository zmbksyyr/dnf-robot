//go:build linux

package marketapp

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRelativeMarketServiceImageUsesItsServiceDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "auction")
	imagePath := filepath.Join(dir, "df_auction_r")
	image, err := os.ReadFile("/bin/sleep")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "cfg"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, image, 0700); err != nil {
		t.Fatal(err)
	}
	mustWriteServiceFile(t, filepath.Join(dir, "cfg", "auction_siroco.cfg"))
	cmd := exec.Command(imagePath, "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	app := &App{serviceRoot: root, serviceRunScript: filepath.Join(root, "missing-run"),
		serviceHomeRoot: filepath.Join(root, "missing-home")}
	service := app.marketServiceSpecs()[0]
	if service.launchErr != nil {
		t.Fatal(service.launchErr)
	}
	if got := marketServicePID(service.bin); got != cmd.Process.Pid {
		t.Fatalf("service image %q in %q matched pid %d, want %d", service.bin, service.dir, got, cmd.Process.Pid)
	}
}

func TestMarketServiceMatchesImageAndStopsOnlyOwnedProcess(t *testing.T) {
	image, err := os.ReadFile("/bin/sleep")
	if err != nil {
		t.Fatal(err)
	}
	start := func() (string, *exec.Cmd) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "df_auction_r")
		if err := os.WriteFile(path, image, 0700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(path, "30")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		return path, cmd
	}
	firstPath, first := start()
	secondPath, second := start()
	if got := marketServicePID(firstPath); got != first.Process.Pid {
		t.Fatalf("first image pid=%d, want %d", got, first.Process.Pid)
	}
	if got := marketServicePID(secondPath); got != second.Process.Pid {
		t.Fatalf("second image pid=%d, want %d", got, second.Process.Pid)
	}
	alias := filepath.Join(t.TempDir(), "auction-link")
	if err := os.Symlink(firstPath, alias); err != nil {
		t.Fatal(err)
	}
	if got := marketServicePID(alias); got != first.Process.Pid {
		t.Fatalf("symlink pid=%d, want %d", got, first.Process.Pid)
	}
	if got := marketServicePID(filepath.Join(t.TempDir(), "df_auction_r")); got != 0 {
		t.Fatalf("missing image matched unrelated process %d", got)
	}
	app := testApp(t)
	if err := app.stopMarketServiceForItemInfo("auction", "127.0.0.1:0", firstPath); err != nil {
		t.Fatal(err)
	}
	if got := marketServicePID(firstPath); got != 0 {
		t.Fatalf("stopped image remains running: %d", got)
	}
	if err := second.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("unrelated same-name process was stopped: %v", err)
	}
	if got := marketServicePID(secondPath); got != second.Process.Pid {
		t.Fatalf("other image pid=%d, want %d", got, second.Process.Pid)
	}
}
