package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestResumedBlock(t *testing.T) {
	proc := t.TempDir()
	const first = "00000000-0000-4000-8000-000000000001"
	const second = "00000000-0000-4000-8000-000000000002"
	const a = "block:00000000-0000-4000-8000-000000000003"
	const b = "block:00000000-0000-4000-8000-000000000004"
	add := func(pid int, thread, block string) {
		t.Helper()
		dir := filepath.Join(proc, fmt.Sprint(pid))
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string]string{
			"comm":    "codex\n",
			"status":  fmt.Sprintf("Name:\tcodex\nUid:\t%d\t", os.Getuid()),
			"cmdline": "codex\x00resume\x00--remote\x00test\x00" + thread + "\x00",
			"environ": "TEST=value\x00REX_BLOCK=" + block + "\x00",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	add(1, first, a)
	add(2, second, b)
	pids := map[string]int{a: 1, b: 2}
	foreground := func(block string) int { return pids[block] }
	for _, inherited := range []string{"", a, b} {
		if got := resumedBlock(proc, second, inherited, foreground); got != b {
			t.Fatalf("inherited %q: got %q", inherited, got)
		}
	}
	delete(pids, b)
	if got := resumedBlock(proc, second, a, foreground); got != "" {
		t.Fatal("bound to another thread", got)
	}
	add(3, second, b)
	pids[b] = 3
	if got := resumedBlock(proc, second, a, foreground); got != b {
		t.Fatal("failed to pick foreground process", got)
	}
	add(4, second, a)
	pids[a] = 4
	if got := resumedBlock(proc, second, "", foreground); got != "" {
		t.Fatal("ambiguous resume", got)
	}
}
