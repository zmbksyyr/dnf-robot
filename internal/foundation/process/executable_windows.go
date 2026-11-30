//go:build windows

package process

import (
	"fmt"
	"syscall"
)

var allocateMemory = kernel32.NewProc("VirtualAllocEx")
var freeMemory = kernel32.NewProc("VirtualFreeEx")

type executableMemory struct{ windowsMemory }

func (m executableMemory) Allocate(size int) (int64, error) {
	if size <= 0 {
		return 0, fmt.Errorf("invalid allocation size %d", size)
	}
	address, _, err := allocateMemory.Call(uintptr(m.handle), 0, uintptr(size), 0x3000, 0x40)
	if address == 0 {
		return 0, fmt.Errorf("allocate executable memory: %w", err)
	}
	if address > 0xffffffff {
		_, _, _ = freeMemory.Call(uintptr(m.handle), address, 0, 0x8000)
		return 0, fmt.Errorf("allocation is outside the i386 address space")
	}
	return int64(address), nil
}

func (m executableMemory) Free(address int64, _ int) error {
	ok, _, err := freeMemory.Call(uintptr(m.handle), uintptr(address), 0, 0x8000)
	if ok == 0 {
		return fmt.Errorf("free executable memory: %w", err)
	}
	return nil
}

func WithExecutableMemory(pid int, probe int64, fn func(ExecutableMemory) error) error {
	h, err := syscall.OpenProcess(0x10|0x20|0x8, false, uint32(pid))
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	return WithStoppedProcess(pid, func() error {
		m := executableMemory{windowsMemory{h, true}}
		var b [1]byte
		if _, err := m.ReadAt(b[:], probe); err != nil {
			return err
		}
		return fn(m)
	})
}
