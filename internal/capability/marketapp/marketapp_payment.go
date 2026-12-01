package marketapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
			err := a.ensureCeraPayment()
			count := 0
			if err == nil {
				count, err = a.repository.(SQLRepository).recoverCeraPayments(ctx)
			}
			if err != nil {
				if message := err.Error(); message != lastError {
					a.appendLog(LogEvent{Type: "cera_payment", Market: marketServiceNamePoint, Status: marketLogStatusFailed, Message: message})
					lastError = message
				}
			} else {
				lastError = ""
				if count > 0 {
					a.appendLog(LogEvent{Type: "cera_payment", Status: marketLogStatusSuccess, Message: fmt.Sprintf("recovered %d gold-auction payments", count)})
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type paymentCallSite struct {
	address, original int64
	entry             int
}

var paymentCallSites = []paymentCallSite{
	{0x084e7d42, 0x08175c5c, 0}, // reserve before sending to point
	{0x084d71c8, 0x08173c48, 1}, // successful principal
	{0x084d72bb, 0x08173c48, 1}, // successful commission
	{0x084d6f5c, 0x08173d1c, 2}, // rejected principal
	{0x084d704f, 0x08173d1c, 2}, // rejected commission
	{0x08215468, 0x080cbc4e, 4}, // next purchase clears a settled pending transaction
	{0x08215b48, 0x080cbc4e, 4}, // market search also releases the client's waiting command
	{0x0821632a, 0x080cbc4e, 4}, // search without an item key
	{0x084d6cd2, 0x084d6cda, 5}, // associate a delayed reply with its original auction
	{0x084e7e68, 0x082f7c2c, 6}, // carry the purchase ID to point
	{0x0847ca76, 0x08570fde, 9}, // preserve the ID in the game's rebuilt result signal
}

var paymentPointCallSites = []paymentCallSite{
	{0x08071bfb, 0x08071230, 3},  // actual buyer attachment, after successful insert
	{0x08071cb1, 0x08071230, 3},  // seller attachment belongs to the same transaction
	{0x080784a5, 0x0807293e, 7},  // echo purchase ID and queue actual rejections
	{0x080725a1, 0x080a1fba, 8},  // persist queued rejection on the original DB thread
	{0x080531a1, 0x080a5970, 10}, // retain delete message until the sale job is complete
	{0x08053cb2, 0x080a5970, 10}, // retain successful-bid delivery message
	{0x080541e4, 0x080a5970, 10}, // retain delivery message
	{0x080543cc, 0x080a5970, 11}, // enqueue one sale job with the original three messages
	{0x08071b83, 0x080728ea, 12}, // begin transaction and run original delete/history handlers
	{0x08070f33, 0x0807299c, 13}, // delete uses the mail transaction's connection
	{0x0807214e, 0x0807299c, 13}, // history uses that same connection
	{0x08071d4a, 0x0807299c, 13}, // final history postal IDs use that same connection
	{0x08070fd2, 0x080a2016, 14}, // observe original delete result
	{0x08072499, 0x080a2016, 14}, // observe original history result
	{0x08071dfe, 0x080a2016, 15}, // commit before mailbox notifications
	{0x080784c5, 0x080adfb6, 16}, // send success only after the DB queue commits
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
// The game billing hooks and point delivery receipt use the same installer; the original
// confirm path must never debit a held transaction a second time.
func (a *App) ensureCeraPayment() error {
	a.patchMu.Lock()
	defer a.patchMu.Unlock()
	r, ok := a.repository.(SQLRepository)
	if !ok {
		return fmt.Errorf("gold-auction billing requires SQL repository")
	}
	for _, service := range []struct {
		name, hash string
		sites      []paymentCallSite
	}{
		{"game", paymentGameSHA256, paymentCallSites},
		{"point", "0339aa6cc51f32c4b50fe9e55f3fd8b00d4b495fcad46871c59a5eda345c9256", paymentPointCallSites},
	} {
		pid, image, err := a.paymentProcess(service.name)
		if service.name == "point" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := a.installPaymentHooks(r, pid, image, service.hash, service.sites); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) installPaymentHooks(r SQLRepository, pid int, image, imageHash string, sites []paymentCallSite) error {
	installed := false
	err := processfoundation.WithMemoryFile(pid, false, sites[0].address, func(mem processfoundation.MemoryFile, _ bool) error {
		first := make([]byte, 5)
		if _, err := mem.ReadAt(first, sites[0].address); err != nil {
			return err
		}
		if !bytes.Equal(first, paymentCall(sites[0].address, sites[0].original)) {
			if first[0] != 0xe8 {
				return fmt.Errorf("unsupported gold-auction entry %x", first)
			}
			target := uint32(sites[0].address+5) + binary.LittleEndian.Uint32(first[1:])
			base := int64(target - binary.LittleEndian.Uint32(auctionPaymentHook[sites[0].entry*4:]))
			installed = true
			return verifyPaymentHooks(mem, base, sites)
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
	if fmt.Sprintf("%x", h.Sum(nil)) != imageHash {
		return fmt.Errorf("unsupported gold-auction ELF: %s", image)
	}
	if err := r.ensurePaymentRoutines(); err != nil {
		return err
	}
	return processfoundation.WithExecutableMemory(pid, sites[0].address, func(mem processfoundation.ExecutableMemory) error {
		for _, site := range sites {
			buf := make([]byte, 5)
			if _, err := mem.ReadAt(buf, site.address); err != nil {
				return err
			}
			if !bytes.Equal(buf, paymentCall(site.address, site.original)) {
				return fmt.Errorf("billing instructions differ at %x: %x", site.address, buf)
			}
		}
		// The final header word points to 12 zeroed bytes after the immutable
		// code. DB thread 0 owns this transient transaction state.
		allocationSize := int(binary.LittleEndian.Uint32(auctionPaymentHook[17*4:])) + 12
		base, err := mem.Allocate(allocationSize)
		if err != nil {
			return err
		}
		rollback := func(cause error) error {
			var failures []error
			for _, site := range sites {
				_, err := mem.WriteAt(paymentCall(site.address, site.original), site.address)
				failures = append(failures, err)
			}
			// Keep the allocation if an entry could still reference it.
			if errors.Join(failures...) == nil {
				failures = append(failures, mem.Free(base, allocationSize))
			}
			return errors.Join(append([]error{cause}, failures...)...)
		}
		if n, err := mem.WriteAt(auctionPaymentHook, base); err != nil || n != len(auctionPaymentHook) {
			return rollback(errors.Join(err, io.ErrShortWrite))
		}
		for _, site := range sites {
			if n, err := mem.WriteAt(paymentCall(site.address, paymentEntry(base, site.entry)), site.address); err != nil || n != 5 {
				return rollback(errors.Join(err, io.ErrShortWrite))
			}
		}
		if err := verifyPaymentHooks(mem, base, sites); err != nil {
			return rollback(err)
		}
		if imageHash != paymentGameSHA256 {
			generation := make([]byte, 16)
			if _, err := rand.Read(generation); err != nil {
				return rollback(err)
			}
			if _, err := r.db.Exec(`INSERT INTO taiwan_billing.robot_auction_runtime VALUES(1,?)
				ON DUPLICATE KEY UPDATE generation=VALUES(generation)`, fmt.Sprintf("%x", generation)); err != nil {
				return rollback(err)
			}
		}
		a.appendLog(LogEvent{Type: "cera_payment", Status: marketLogStatusSuccess, Message: fmt.Sprintf("pid=%d code=0x%x bytes=%d gold-auction billing installed", pid, base, len(auctionPaymentHook))})
		return nil
	})
}

func verifyPaymentHooks(mem io.ReaderAt, base int64, sites []paymentCallSite) error {
	buf := make([]byte, len(auctionPaymentHook))
	if _, err := mem.ReadAt(buf, base); err != nil {
		return err
	}
	if !bytes.Equal(buf, auctionPaymentHook) {
		return fmt.Errorf("gold-auction hook code differs")
	}
	for _, site := range sites {
		if _, err := mem.ReadAt(buf[:5], site.address); err != nil {
			return err
		}
		if !bytes.Equal(buf[:5], paymentCall(site.address, paymentEntry(base, site.entry))) {
			return fmt.Errorf("gold-auction hook differs at %x", site.address)
		}
	}
	return nil
}

func (a *App) paymentProcess(name string) (int, string, error) {
	if runtime.GOOS == "windows" {
		pid, err := hostprofile.ProcessID(name)
		service, _ := hostprofile.ServiceFor(name)
		if err == nil && pid <= 0 {
			err = os.ErrNotExist
		}
		return pid, service.Image, err
	}
	wantedImage := a.dfGameR
	if name == "point" {
		service, ok := a.marketServiceSpecByName(name)
		if !ok {
			return 0, "", fmt.Errorf("configured point service not found")
		}
		wantedImage = filepath.Join(service.dir, service.bin)
	}
	data, err := exec.Command("pidof", filepath.Base(wantedImage)).Output()
	if err != nil {
		return 0, "", fmt.Errorf("%s process: %w", name, os.ErrNotExist)
	}
	wanted, err := os.Stat(wantedImage)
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
	return 0, "", fmt.Errorf("configured %s process: %w", name, os.ErrNotExist)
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
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM information_schema.TABLES WHERE
		(TABLE_SCHEMA='taiwan_cain_2nd' AND TABLE_NAME IN ('postal','letter')) OR
		(TABLE_SCHEMA='taiwan_cain_auction_cera' AND (TABLE_NAME='auction_main' OR TABLE_NAME REGEXP '^auction_history_[0-9]{6}$'))
		HAVING SUM(ENGINE<>'InnoDB')=0`).Scan(&count); err != nil {
		return fmt.Errorf("gold-auction delivery requires InnoDB mail and auction tables: %w", err)
	}
	statements := strings.Split(auctionPaymentSQL, "-- split")
	for _, statement := range statements[:5] {
		if _, err := r.db.Exec(statement); err != nil {
			return err
		}
	}
	for i, name := range []string{"robot_auction_hold_v4", "robot_auction_finish_v2"} {
		if err := r.db.QueryRow(`SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA='taiwan_billing' AND ROUTINE_NAME=?`, name).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if _, err := r.db.Exec(statements[i+5]); err != nil {
				return fmt.Errorf("install %s: %w", name, err)
			}
		}
	}
	return nil
}
