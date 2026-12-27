//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The test binary doubles as a program that stays open.
func TestMain(m *testing.M) {
	if os.Getenv("STAY_OPEN") != "" {
		time.Sleep(20 * time.Second)
		return
	}
	os.Exit(m.Run())
}

func TestReplaceAndUndoWhileRunning(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "program.exe")
	if err := os.WriteFile(target, original, 0o755); err != nil {
		t.Fatal(err)
	}
	c := exec.Command(target)
	c.Env = append(os.Environ(), "STAY_OPEN=1")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
	if err := replace(target, []byte("new")); err != nil {
		t.Fatal("replace:", err)
	}
	if b, _ := os.ReadFile(target); string(b) != "new" {
		t.Fatal("the new program is not in place")
	}
	if err := undo(target); err != nil {
		t.Fatal("undo:", err)
	}
	if b, _ := os.ReadFile(target); len(b) != len(original) {
		t.Fatal("the original program did not come back")
	}
}
