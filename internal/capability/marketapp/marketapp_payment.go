package marketapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"robot/internal/foundation/hostprofile"
	processfoundation "robot/internal/foundation/process"
)

//go:embed paymenthook/hook.bin
var auctionPaymentHook []byte

//go:embed paymenthook/payment.sql
var auctionPaymentSQL string

const paymentGameSHA256 = "da417c5e65918f655afcddb6edfdaf2fa1e77b2f208e5aa397f021fa23b79979"

// Billing protection follows the game lifecycle even when listing automation
// is disabled. Installed hooks are checked with reads only; a restarted game
// receives a fresh allocation before the next market maintenance action.
func (a *App) paymentLoop(ctx context.Context) {
	defer close(a.paymentDone)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	lastError := ""
	for {
		if a.dfGameRRunning() {
			if err := a.ensureCeraPayment(); err != nil {
				if message := err.Error(); message != lastError {
					a.appendLog(LogEvent{Type: "cera_payment", Market: marketServiceNamePoint, Status: marketLogStatusFailed, Message: message})
					lastError = message
				}
			} else {
				lastError = ""
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

var paymentCallSites = []struct {
	address, original int64
	entry             int
}{
	{0x084e7d42, 0x08175c5c, 0}, // reserve before sending to point
	{0x084d71c8, 0x08173c48, 1}, // successful principal
	{0x084d72bb, 0x08173c48, 1}, // successful commission
	{0x084d6f5c, 0x08173d1c, 2}, // rejected principal
	{0x084d704f, 0x08173d1c, 2}, // rejected commission
}

func paymentCall(address, target int64) []byte {
	code := []byte{0xe8, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(code[1:], uint32(target-address-5))
	return code
}

func paymentEntry(base int64, index int) int64 {
	return base + int64(binary.LittleEndian.Uint32(auctionPaymentHook[index*4:]))
}

// ensureCeraPayment runs before point is considered ready for market actions.
// The SQL routines and all five hooks form one installation; the original
// confirm path must never debit a held transaction a second time.
func (a *App) ensureCeraPayment() error {
	a.patchMu.Lock()
	defer a.patchMu.Unlock()
	r, ok := a.repository.(SQLRepository)
	if !ok {
		return fmt.Errorf("gold-auction billing requires SQL repository")
	}
	pid, image, err := a.paymentGameProcess()
	if err != nil {
		return err
	}
	installed := false
	err = processfoundation.WithMemoryFile(pid, false, paymentCallSites[0].address, func(mem processfoundation.MemoryFile, _ bool) error {
		first := make([]byte, 5)
		if _, err := mem.ReadAt(first, paymentCallSites[0].address); err != nil {
			return err
		}
		if !bytes.Equal(first, paymentCall(paymentCallSites[0].address, paymentCallSites[0].original)) {
			if first[0] != 0xe8 {
				return fmt.Errorf("unsupported gold-auction entry %x", first)
			}
			target := uint32(paymentCallSites[0].address+5) + binary.LittleEndian.Uint32(first[1:])
			base := int64(target - binary.LittleEndian.Uint32(auctionPaymentHook[:4]))
			installed = true
			return verifyPaymentHooks(mem, base)
		}
		return nil
	})
	if err != nil || installed {
		return err
	}
	f, err := os.Open(image)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, hashErr := io.Copy(h, f)
	_ = f.Close()
	if hashErr != nil {
		return hashErr
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != paymentGameSHA256 {
		return fmt.Errorf("unsupported gold-auction game ELF")
	}
	if err := r.ensurePaymentRoutines(); err != nil {
		return err
	}
	return processfoundation.WithExecutableMemory(pid, paymentCallSites[0].address, func(mem processfoundation.ExecutableMemory) error {
		for _, site := range paymentCallSites {
			buf := make([]byte, 5)
			if _, err := mem.ReadAt(buf, site.address); err != nil {
				return err
			}
			if !bytes.Equal(buf, paymentCall(site.address, site.original)) {
				return fmt.Errorf("billing instructions differ at %x: %x", site.address, buf)
			}
		}
		base, err := mem.Allocate(len(auctionPaymentHook))
		if err != nil {
			return err
		}
		rollback := func(cause error) error {
			var failures []error
			for _, site := range paymentCallSites {
				_, err := mem.WriteAt(paymentCall(site.address, site.original), site.address)
				failures = append(failures, err)
			}
			// Keep the allocation if an entry could still reference it.
			if errors.Join(failures...) == nil {
				failures = append(failures, mem.Free(base, len(auctionPaymentHook)))
			}
			return errors.Join(append([]error{cause}, failures...)...)
		}
		if n, err := mem.WriteAt(auctionPaymentHook, base); err != nil || n != len(auctionPaymentHook) {
			return rollback(errors.Join(err, io.ErrShortWrite))
		}
		for _, site := range paymentCallSites {
			if n, err := mem.WriteAt(paymentCall(site.address, paymentEntry(base, site.entry)), site.address); err != nil || n != 5 {
				return rollback(errors.Join(err, io.ErrShortWrite))
			}
		}
		if err := verifyPaymentHooks(mem, base); err != nil {
			return rollback(err)
		}
		a.appendLog(LogEvent{Type: "cera_payment", Status: marketLogStatusSuccess, Message: fmt.Sprintf("pid=%d code=0x%x bytes=%d gold-auction billing installed", pid, base, len(auctionPaymentHook))})
		return nil
	})
}

func verifyPaymentHooks(mem io.ReaderAt, base int64) error {
	buf := make([]byte, len(auctionPaymentHook))
	if _, err := mem.ReadAt(buf, base); err != nil {
		return err
	}
	if !bytes.Equal(buf, auctionPaymentHook) {
		return fmt.Errorf("gold-auction hook code differs")
	}
	for _, site := range paymentCallSites {
		if _, err := mem.ReadAt(buf[:5], site.address); err != nil {
			return err
		}
		if !bytes.Equal(buf[:5], paymentCall(site.address, paymentEntry(base, site.entry))) {
			return fmt.Errorf("gold-auction hook differs at %x", site.address)
		}
	}
	return nil
}

func (a *App) paymentGameProcess() (int, string, error) {
	if runtime.GOOS == "windows" {
		pid, err := marketServicePIDForHost("game")
		service, _ := hostprofile.ServiceFor("game")
		return pid, service.Image, err
	}
	data, err := exec.Command("pidof", "df_game_r").Output()
	if err != nil {
		return 0, "", err
	}
	wanted, err := os.Stat(a.dfGameR)
	if err != nil {
		return 0, "", err
	}
	for _, field := range strings.Fields(string(data)) {
		pid, _ := strconv.Atoi(field)
		image := fmt.Sprintf("/proc/%d/exe", pid)
		actual, err := os.Stat(image)
		if err == nil && os.SameFile(wanted, actual) {
			return pid, image, nil
		}
	}
	return 0, "", fmt.Errorf("configured game process not found")
}

func (r SQLRepository) ensurePaymentRoutines() error {
	// These tables participate in the same transaction as the reservation.
	var count int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA='taiwan_billing' AND TABLE_NAME IN ('cash_cera','log_purchase_history') AND ENGINE='InnoDB'`).Scan(&count); err != nil {
		return err
	}
	if count != 2 {
		return fmt.Errorf("gold-auction billing requires InnoDB cash and purchase tables")
	}
	statements := strings.Split(auctionPaymentSQL, "-- split")
	if _, err := r.db.Exec(statements[0]); err != nil {
		return err
	}
	for i, name := range []string{"robot_auction_hold_v1", "robot_auction_finish_v1"} {
		if err := r.db.QueryRow(`SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA='taiwan_billing' AND ROUTINE_NAME=?`, name).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if _, err := r.db.Exec(statements[i+1]); err != nil {
				return fmt.Errorf("install %s: %w", name, err)
			}
		}
	}
	return nil
}
