//go:build linux && amd64

package process

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

type executableMemory struct {
	*processMemoryFile
	scratch uint32
}

func traceWait(pid int) (syscall.WaitStatus, error) {
	var status syscall.WaitStatus
	for {
		_, err := syscall.Wait4(pid, &status, 0, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		return status, err
	}
}

type registers32 [17]uint32

// GETREGSET explicitly selects the target's i386 NT_PRSTATUS layout. GETREGS
// differs between WSL and Linux kernels for a 64-bit tracer of a 32-bit task.
func traceRegisters32(pid int, set bool, regs *registers32) error {
	iov := syscall.Iovec{Base: (*byte)(unsafe.Pointer(regs)), Len: 68}
	request := uintptr(0x4204)
	if set {
		request = 0x4205
	}
	_, _, err := syscall.Syscall6(syscall.SYS_PTRACE, request, uintptr(pid), 1, uintptr(unsafe.Pointer(&iov)), 0, 0)
	if err != 0 {
		return err
	}
	if iov.Len != 68 {
		return fmt.Errorf("unexpected i386 register size %d", iov.Len)
	}
	return nil
}

// Execute int80 at the supplied executable probe, then restore the interrupted
// thread. A sleeping thread may be inside the VDSO's sysenter return sequence;
// that sequence is not a reliable place to replace with a different syscall.
func (m executableMemory) syscall32(number, a, b, c, d, e, f uint32) (value uint32, err error) {
	var saved registers32
	if err = traceRegisters32(m.pid, false, &saved); err != nil {
		return
	}
	if saved[13] != 0x23 {
		return 0, fmt.Errorf("target is not an i386 process (cs=%x)", saved[13])
	}
	var original [3]byte
	if _, err = m.ReadAt(original[:], int64(m.scratch)); err != nil {
		return
	}
	if _, err = m.WriteAt([]byte{0xcd, 0x80, 0xcc}, int64(m.scratch)); err != nil {
		return
	}
	defer func() {
		_, codeErr := m.WriteAt(original[:], int64(m.scratch))
		regErr := traceRegisters32(m.pid, true, &saved)
		err = errors.Join(err, codeErr, regErr)
	}()
	regs := saved
	regs[12] = m.scratch
	regs[6], regs[11] = number, 0xffffffff
	regs[0], regs[1], regs[2] = a, b, c
	regs[3], regs[4], regs[5] = d, e, f
	if err = traceRegisters32(m.pid, true, &regs); err != nil {
		return
	}
	if err = syscall.PtraceCont(m.pid, 0); err != nil {
		return
	}
	// A group-stop may be reported before the injected instruction runs.
	for {
		var status syscall.WaitStatus
		status, err = traceWait(m.pid)
		if err != nil {
			return
		}
		if !status.Stopped() {
			return 0, fmt.Errorf("target exited during memory syscall: %v", status)
		}
		if status.StopSignal() == syscall.SIGTRAP {
			break
		}
		if status.StopSignal() != syscall.SIGSTOP {
			return 0, fmt.Errorf("unexpected memory syscall signal: %v", status.StopSignal())
		}
		if err = syscall.PtraceCont(m.pid, 0); err != nil {
			return
		}
	}
	if err = traceRegisters32(m.pid, false, &regs); err != nil {
		return
	}
	if regs[12] != m.scratch+3 {
		return 0, fmt.Errorf("memory syscall stopped at unexpected address %x", regs[12])
	}
	value = regs[6]
	if value >= 0xfffff001 {
		return 0, syscall.Errno(-int32(value))
	}
	return
}

func (m executableMemory) Allocate(size int) (int64, error) {
	if size <= 0 || uint64(size) > 0xffffffff {
		return 0, fmt.Errorf("invalid allocation size %d", size)
	}
	address, err := m.syscall32(192, 0, uint32(size), 7, 0x22, 0xffffffff, 0)
	return int64(address), err
}

func (m executableMemory) Free(address int64, size int) error {
	_, err := m.syscall32(91, uint32(address), uint32(size), 0, 0, 0, 0)
	return err
}

func WithExecutableMemory(pid int, probe int64, fn func(ExecutableMemory) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return WithStoppedProcess(pid, func() (err error) {
		if err = syscall.PtraceAttach(pid); err != nil {
			return
		}
		defer func() { err = errors.Join(err, syscall.PtraceDetach(pid)) }()
		status, err := traceWait(pid)
		if err != nil {
			return err
		}
		if !status.Stopped() {
			return fmt.Errorf("target did not stop: %v", status)
		}
		file, err := openMemoryFile(pid, true)
		if err != nil {
			return err
		}
		defer file.Close()
		if err := probeMemoryFile(file, probe); err != nil {
			return err
		}
		return fn(executableMemory{processMemoryFile: &processMemoryFile{file: file, pid: pid, traced: true}, scratch: uint32(probe)})
	})
}
