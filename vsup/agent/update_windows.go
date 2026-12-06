//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// installUpdate creates a helper script that stops the VDeskAgent service
// (releasing the lock on vdesk-agent.exe), runs the installer with --update,
// waits for it to finish, and restarts the service with the new binary.
// The script runs detached so the agent process can exit cleanly.
func installUpdate(path string) error {
	dir := filepath.Dir(path)
	script := filepath.Join(dir, "vdesk-update.cmd")

	content := fmt.Sprintf(`@echo off
sc stop VDeskAgent >nul 2>&1
timeout /t 5 /nobreak >nul
start "" /wait "%s" --update
timeout /t 10 /nobreak >nul
sc start VDeskAgent >nul 2>&1
del "%%~f0"
`, path)

	if err := os.WriteFile(script, []byte(content), 0644); err != nil {
		return err
	}

	const detachedProcess = 0x00000008
	cmd := exec.Command("cmd.exe", "/C", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP,
	}
	if err := cmd.Start(); err != nil {
		os.Remove(script)
		return err
	}
	return cmd.Process.Release()
}

const updateNote = ""
