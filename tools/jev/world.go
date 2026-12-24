package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// realClock is time as it passes.
type realClock struct{}

func (realClock) Now() time.Time        { return time.Now() }
func (realClock) Sleep(d time.Duration) { time.Sleep(d) }

// browser opens a URL for the person at the keyboard, and never waits for it.
type browser struct {
	environ  map[string]string
	platform string
}

// Open shows the URL, best effort. A failure leaves the URL on the screen, and
// nothing here may hold up a launch.
func (b browser) Open(url string) {
	var command []string
	switch {
	case b.environ["WSL_DISTRO_NAME"] != "":
		// In WSL the browser is Windows': explorer.exe opens a URL there.
		command = []string{"explorer.exe", url}
	case b.platform == "windows":
		command = []string{"rundll32", "url.dll,FileProtocolHandler", url}
	case b.platform == "darwin":
		command = []string{"open", url}
	default:
		command = []string{"xdg-open", url}
	}
	program, err := exec.LookPath(command[0])
	if err != nil {
		return
	}
	runner := exec.Command(program, command[1:]...)
	runner.Stdin, runner.Stdout, runner.Stderr = nil, nil, nil
	detach(runner)
	if err := runner.Start(); err == nil {
		// The browser is never waited for: $BROWSER may be a program that
		// stays in the foreground.
		go func() { _ = runner.Wait() }()
	}
}

// realWorld is every port, wired to this machine.
func realWorld() (World, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		// A scrubbed environment may name no home. Everything that needs one
		// then reports that it found nothing, and the launch still runs.
		home = ""
	}
	self, err := os.Executable()
	if err != nil {
		return World{}, errors.New("cannot find this program's own path")
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	environ := environMap(os.Environ())
	return World{
		Oracle:   newOracle(),
		Files:    files{},
		Host:     host{},
		Proxy:    proxyHost{},
		Browser:  browser{environ: environ, platform: runtime.GOOS},
		Clock:    realClock{},
		Environ:  environ,
		Home:     home,
		Self:     self,
		Checkout: checkoutOf(self, environ),
		Platform: runtime.GOOS,
		Out:      os.Stdout,
		Err:      os.Stderr,
	}, nil
}

// checkoutOf is the dotfiles checkout this program belongs to. The binary sits
// in <checkout>/output/jev/, and DOTFILES_DIR overrides that for a checkout
// somewhere else.
func checkoutOf(self string, environ map[string]string) string {
	if dir := environ["DOTFILES_DIR"]; dir != "" {
		return dir
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(self)))
}
