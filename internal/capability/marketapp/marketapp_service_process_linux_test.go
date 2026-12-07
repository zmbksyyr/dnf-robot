//go:build linux

package marketapp

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

const marketServiceFixtureArg = "--market-service-fixture"

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == marketServiceFixtureArg {
		// Act as a live service until the parent stops the copied executable.
		time.Sleep(30 * time.Second)
		return
	}
	os.Exit(m.Run())
}

func startMarketServiceFixture(t *testing.T, imagePath string) *os.Process {
	t.Helper()
	image, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, image, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(imagePath, marketServiceFixtureArg)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return cmd.Process
}

func TestRelativeMarketServiceImageUsesItsServiceDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "auction")
	imagePath := filepath.Join(dir, "df_auction_r")
	if err := os.MkdirAll(filepath.Join(dir, "cfg"), 0700); err != nil {
		t.Fatal(err)
	}
	mustWriteServiceFile(t, filepath.Join(dir, "cfg", "auction_siroco.cfg"))
	process := startMarketServiceFixture(t, imagePath)
	app := &App{serviceRoot: root, serviceRunScript: filepath.Join(root, "missing-run"),
		serviceHomeRoot: filepath.Join(root, "missing-home")}
	service := app.marketServiceSpecs()[0]
	if service.launchErr != nil {
		t.Fatal(service.launchErr)
	}
	if got := marketServicePID(service.bin); got != process.Pid {
		t.Fatalf("service image %q in %q matched pid %d, want %d", service.bin, service.dir, got, process.Pid)
	}
}

func TestMarketServiceMatchesImageAndStopsOnlyOwnedProcess(t *testing.T) {
	firstPath := filepath.Join(t.TempDir(), "df_auction_r")
	secondPath := filepath.Join(t.TempDir(), "df_auction_r")
	first := startMarketServiceFixture(t, firstPath)
	second := startMarketServiceFixture(t, secondPath)
	if got := marketServicePID(firstPath); got != first.Pid {
		t.Fatalf("first image pid=%d, want %d", got, first.Pid)
	}
	if got := marketServicePID(secondPath); got != second.Pid {
		t.Fatalf("second image pid=%d, want %d", got, second.Pid)
	}
	alias := filepath.Join(t.TempDir(), "auction-link")
	if err := os.Symlink(firstPath, alias); err != nil {
		t.Fatal(err)
	}
	if got := marketServicePID(alias); got != first.Pid {
		t.Fatalf("symlink pid=%d, want %d", got, first.Pid)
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
	if err := second.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("unrelated same-name process was stopped: %v", err)
	}
	if got := marketServicePID(secondPath); got != second.Pid {
		t.Fatalf("other image pid=%d, want %d", got, second.Pid)
	}
}
