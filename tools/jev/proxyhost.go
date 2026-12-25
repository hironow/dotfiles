package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// probeTimeout bounds one /health call.
const probeTimeout = 2 * time.Second

// proxyHost starts and finds the headroom proxy on this machine.
type proxyHost struct{}

// Lock is in proxylock_unix.go and proxylock_windows.go: the lock is the
// operating system's, so that it goes away with a launch that is killed.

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
