//go:build !windows

package main

import (
	"errors"
	"log"
	"os/exec"
)

func openURL(u string) error {
	log.Printf("open %s", u)
	if path, err := exec.LookPath("xdg-open"); err == nil {
		return exec.Command(path, u).Start()
	}
	return nil
}

func openAppWindow(u string, w, h int) error { return openURL(u) }

func setAutostart(on bool) error { return errors.New("autostart is only supported on Windows") }
