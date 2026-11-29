// Deskboard helper: reads mail and calendar from a plMail server over JMAP
// and serves them to the wallpaper page on 127.0.0.1.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var version = "dev"

func main() {
	demo := flag.Bool("demo", false, "serve sample data instead of talking to plMail")
	setup := flag.Bool("setup", false, "open the setup page")
	install := flag.Bool("install", false, "start Deskboard when you sign in to Windows")
	uninstall := flag.Bool("uninstall", false, "stop starting Deskboard at sign-in")
	port := flag.Int("port", 0, "port to listen on (saved)")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	dir := dataDir()
	st, err := openStore(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "deskboard:", err)
		os.Exit(1)
	}
	if lf, err := openLog(filepath.Join(dir, "deskboard.log")); err == nil {
		log.SetOutput(io.MultiWriter(os.Stderr, lf))
	}
	if *port != 0 {
		_ = st.update(func(c *Config) { c.Port = *port })
	}
	if *install || *uninstall {
		if err := setAutostart(*install); err != nil {
			log.Fatalf("autostart: %v", err)
		}
		if *uninstall {
			return
		}
	}

	a := newApp(st, *demo)
	cfg := st.get()
	addr := fmt.Sprintf("127.0.0.1:%d", cfg.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// Already running: a second launch just reopens setup when asked.
		if *setup {
			_ = openURL(a.localBase() + "/setup")
			return
		}
		log.Fatalf("cannot listen on %s (already running?): %v", addr, err)
	}

	if exe, err := os.Executable(); err == nil {
		a.writeLocalJS(filepath.Join(filepath.Dir(exe), "wallpaper"))
	}
	if wd, err := os.Getwd(); err == nil {
		a.writeLocalJS(filepath.Join(wd, "wallpaper"))
	}

	ctx := context.Background()
	go a.loop(ctx)

	if *setup || (!cfg.configured() && !*demo) {
		go func() {
			time.Sleep(300 * time.Millisecond)
			_ = openURL(a.localBase() + "/setup")
		}()
	}

	log.Printf("deskboard %s listening on http://%s (data in %s)", version, addr, dir)
	srv := &http.Server{Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.Serve(ln))
}

func openLog(path string) (*os.File, error) {
	if fi, err := os.Stat(path); err == nil && fi.Size() > 1<<20 {
		_ = os.Remove(path)
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}
