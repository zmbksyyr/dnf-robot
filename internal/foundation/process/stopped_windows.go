//go:build windows

package process

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	threadSuspendResume = 0x0002
	snapshotThreads     = 0x00000004
	invalidHandleValue  = ^uintptr(0)
)

var (
	createToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	thread32First            = kernel32.NewProc("Thread32First")
	thread32Next             = kernel32.NewProc("Thread32Next")
	openThread               = kernel32.NewProc("OpenThread")
	suspendThread            = kernel32.NewProc("SuspendThread")
	resumeThread             = kernel32.NewProc("ResumeThread")
)

type windowsThreadEntry32 struct {
	Size           uint32
	Usage          uint32
	ThreadID       uint32
	OwnerProcessID uint32
	BasePri        int32
	DeltaPri       int32
	Flags          uint32
}

// withStoppedProcess applies a memory patch while every thread belonging to
// the verified game host is suspended. Windows has no SIGSTOP equivalent;
// suspending the process through its threads gives the same atomic patching
// boundary without attaching a debugger or changing global process state.
func WithStoppedProcess(pid int, fn func() error) (err error) {
	if pid <= 0 {
		return fmt.Errorf("invalid process pid %d", pid)
	}
	handles, err := suspendProcessThreads(uint32(pid))
	if err != nil {
		return err
	}
	defer func() {
		if resumeErr := resumeProcessThreads(handles); err == nil && resumeErr != nil {
			err = resumeErr
		}
	}()
	if fn == nil {
		return nil
	}
	return fn()
}

func suspendProcessThreads(pid uint32) ([]syscall.Handle, error) {
	snapshot, _, callErr := createToolhelp32Snapshot.Call(snapshotThreads, 0)
	if snapshot == invalidHandleValue {
		return nil, fmt.Errorf("create thread snapshot: %w", callErr)
	}
	defer syscall.CloseHandle(syscall.Handle(snapshot))

	entry := windowsThreadEntry32{Size: uint32(unsafe.Sizeof(windowsThreadEntry32{}))}
	first, _, firstErr := thread32First.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	if first == 0 {
		return nil, fmt.Errorf("enumerate process threads: %w", firstErr)
	}
	handles := make([]syscall.Handle, 0, 8)
	closeOpened := func() {
		for _, handle := range handles {
			_, _, _ = resumeThread.Call(uintptr(handle))
			_, _, _ = closeHandle.Call(uintptr(handle))
		}
	}
	for {
		if entry.OwnerProcessID == pid {
			thread, _, openErr := openThread.Call(threadSuspendResume, 0, uintptr(entry.ThreadID))
			if thread == 0 {
				closeOpened()
				return nil, fmt.Errorf("open game thread %d: %w", entry.ThreadID, openErr)
			}
			previous, _, suspendErr := suspendThread.Call(thread)
			if uint32(previous) == 0xffffffff {
				_, _, _ = closeHandle.Call(thread)
				closeOpened()
				return nil, fmt.Errorf("suspend game thread %d: %w", entry.ThreadID, suspendErr)
			}
			handles = append(handles, syscall.Handle(thread))
		}
		next, _, nextErr := thread32Next.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
		if next == 0 {
			if nextErr != syscall.Errno(18) {
				closeOpened()
				return nil, fmt.Errorf("enumerate game threads: %w", nextErr)
			}
			if len(handles) == 0 {
				return nil, fmt.Errorf("no threads found for process %d: %w", pid, nextErr)
			}
			break
		}
	}
	return handles, nil
}

func resumeProcessThreads(handles []syscall.Handle) error {
	var firstErr error
	for _, handle := range handles {
		if previous, _, err := resumeThread.Call(uintptr(handle)); uint32(previous) == 0xffffffff && firstErr == nil {
			firstErr = fmt.Errorf("resume game thread: %w", err)
		}
		_, _, _ = closeHandle.Call(uintptr(handle))
	}
	return firstErr
}
