package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func terminalBlock(provider, thread, currentThread, inherited string) string {
	// An explicit --thread can refer to an agent outside the caller's pane.
	if thread != currentThread {
		inherited = ""
	}
	if provider != "codex" || runtime.GOOS != "linux" || !uuidPattern.MatchString(thread) {
		return inherited
	}
	return resumedBlock("/proc", thread, inherited, foregroundPID)
}

// A shared Codex server may run tools without REX_BLOCK or with another
// terminal's value. Match only interactive resume commands for this user.
func resumedBlock(proc, thread, inherited string, foreground func(string) int) string {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return inherited
	}
	var match string
	var foundThread bool
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || !entry.IsDir() {
			continue
		}
		dir := filepath.Join(proc, entry.Name())
		name, err := os.ReadFile(filepath.Join(dir, "comm"))
		if err != nil || string(name) != "codex\n" {
			continue
		}
		status, err := os.ReadFile(filepath.Join(dir, "status"))
		if err != nil || !bytes.Contains(status, []byte("\nUid:\t"+strconv.Itoa(os.Getuid())+"\t")) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "cmdline"))
		if err != nil {
			continue
		}
		args := strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
		if len(args) < 3 || args[1] != "resume" || !uuidPattern.MatchString(args[len(args)-1]) {
			continue
		}
		env, err := os.ReadFile(filepath.Join(dir, "environ"))
		if err != nil {
			continue
		}
		block := rexBlock(env)
		if block == "" {
			continue
		}
		if block == inherited {
			inherited = ""
		}
		if args[len(args)-1] != thread {
			continue
		}
		foundThread = true
		if foreground(block) != pid {
			continue
		}
		if match != "" && match != block {
			return ""
		}
		match = block
	}
	if foundThread {
		return match
	}
	return inherited
}

func rexBlock(env []byte) string {
	for item := range bytes.SplitSeq(env, []byte{0}) {
		if id, ok := bytes.CutPrefix(item, []byte("REX_BLOCK=block:")); ok && uuidPattern.Match(id) {
			return "block:" + string(id)
		}
	}
	return ""
}

func foregroundPID(block string) int {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// Without -s, Rex scopes -b to the inherited REX_BLOCK's session.
	data, err := exec.CommandContext(ctx, "rex", "--autostart=false", "block", "call", "-s", block, "-b", block, "process").Output()
	var process struct {
		Foreground struct{ PID int }
	}
	if err != nil || json.Unmarshal(data, &process) != nil {
		return 0
	}
	return process.Foreground.PID
}
