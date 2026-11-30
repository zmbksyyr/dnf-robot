//go:build linux && amd64

package process

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Execute code in a real compat process, across two stop/resume cycles. This
// checks the ptrace register ABI, mmap2, instruction restoration and munmap.
func TestExecutableMemoryI386(t *testing.T) {
	for _, source := range []string{"executable_i386.s", "executable_i386_vdso.s"} {
		t.Run(source, func(t *testing.T) { testExecutableMemoryI386(t, source) })
	}
}

func testExecutableMemoryI386(t *testing.T, source string) {
	for _, tool := range []string{"as", "ld"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	dir := t.TempDir()
	obj, image := filepath.Join(dir, "child.o"), filepath.Join(dir, "child")
	if out, err := exec.Command("as", "--32", filepath.Join("testdata", source), "-o", obj).CombinedOutput(); err != nil {
		t.Fatalf("assemble: %v %s", err, out)
	}
	if out, err := exec.Command("ld", "-m", "elf_i386", obj, "-o", image).CombinedOutput(); err != nil {
		t.Fatalf("link: %v %s", err, out)
	}
	f, err := elf.Open(image)
	if err != nil {
		t.Fatal(err)
	}
	symbols, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	addresses := map[string]int64{}
	for _, s := range symbols {
		addresses[s.Name] = int64(s.Value)
	}
	_ = f.Close()
	child := exec.Command(image)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	time.Sleep(20 * time.Millisecond)
	var base int64
	code := []byte{0xff, 0x05, 0, 0, 0, 0, 0xc3} // inc dword [counter]; ret
	binary.LittleEndian.PutUint32(code[2:], uint32(addresses["counter"]))
	err = WithExecutableMemory(child.Process.Pid, addresses["_start"], func(m ExecutableMemory) error {
		var err error
		base, err = m.Allocate(4096)
		if err != nil {
			return err
		}
		if _, err = m.WriteAt(code, base); err != nil {
			return err
		}
		buf := make([]byte, len(code))
		if _, err = m.ReadAt(buf, base); err != nil {
			return err
		}
		if !bytes.Equal(buf, code) {
			return fmt.Errorf("allocation readback differs")
		}
		ptr := make([]byte, 4)
		binary.LittleEndian.PutUint32(ptr, uint32(base))
		_, err = m.WriteAt(ptr, addresses["slot"])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		var n uint32
		err = WithMemoryFile(child.Process.Pid, false, addresses["counter"], func(m MemoryFile, _ bool) error {
			var b [4]byte
			_, err := m.ReadAt(b[:], addresses["counter"])
			n = binary.LittleEndian.Uint32(b[:])
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("injected function did not execute: counter=%d", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := WithExecutableMemory(child.Process.Pid, addresses["_start"], func(m ExecutableMemory) error { return m.Free(base, 4096) }); err != nil {
		t.Fatal(err)
	}
}
