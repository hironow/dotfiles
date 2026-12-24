package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// probeTimeout bounds one /health call.
const probeTimeout = 2 * time.Second

// proxyHost starts and finds the headroom proxy on this machine.
type proxyHost struct{}

// Lock takes the launch lock by creating a file nobody else holds. The OS
// closes the handle when this process dies, however it dies, so a launch that
// is killed never leaves the lock behind.
func (proxyHost) Lock(path string) (func(), bool) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return func() {}, false
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		return func() {
			file.Close()
			os.Remove(path)
		}, true
	}
	// A lock left behind by a launch that is gone is taken over: a lock file
	// older than the longest a launch can wait cannot belong to a live one.
	if info, statErr := os.Stat(path); statErr == nil && time.Since(info.ModTime()) > readyWait+time.Minute {
		if os.Remove(path) == nil {
			return proxyHost{}.Lock(path)
		}
	}
	return func() {}, false
}

func (proxyHost) ReadRecord(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return data
}

func (proxyHost) WriteRecord(path string, data []byte) error {
	return files{}.Write(path, string(data))
}

// FreePort asks the OS for a port nothing is listening on.
func (proxyHost) FreePort() (int, error) {
	listener, err := net.Listen("tcp", proxy.Host+":0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

// Health asks one port whether a ready headroom proxy is there. The request
// goes straight to loopback: no HTTP proxy from the environment is used.
func (proxyHost) Health(port int) proxy.Health {
	client := &http.Client{
		Timeout:   probeTimeout,
		Transport: &http.Transport{Proxy: nil},
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, proxy.URL(port)+"/health", nil)
	if err != nil {
		return proxy.Health{}
	}
	response, err := client.Do(request)
	if err != nil {
		return proxy.Health{}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return proxy.Health{}
	}
	return proxy.ReadHealth(body)
}
