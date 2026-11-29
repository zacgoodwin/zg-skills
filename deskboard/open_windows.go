//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

// openURL hands a URL to the default browser.
func openURL(u string) error {
	return hidden(exec.Command("rundll32", "url.dll,FileProtocolHandler", u)).Start()
}

// openAppWindow opens a small chromeless window in Edge, which ships with
// Windows 11. It falls back to the default browser.
func openAppWindow(u string, w, h int) error {
	candidates := []string{
		os.Getenv("ProgramFiles(x86)") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Microsoft\Edge\Application\msedge.exe`,
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			return exec.Command(path, "--app="+u, fmt.Sprintf("--window-size=%d,%d", w, h)).Start()
		}
	}
	return openURL(u)
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func setAutostart(on bool) error {
	if !on {
		return hidden(exec.Command("reg", "delete", runKey, "/v", "Deskboard", "/f")).Run()
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return hidden(exec.Command("reg", "add", runKey, "/v", "Deskboard", "/t", "REG_SZ", "/d", `"`+exe+`"`, "/f")).Run()
}
