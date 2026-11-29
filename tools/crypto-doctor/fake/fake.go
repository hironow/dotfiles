// Package fake is a small in-memory machine for tests and local runs.
package fake

import (
	"context"
	"sort"
	"strings"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// Read is one ReadHead request, so a test can see how much of a file was asked for.
type Read struct {
	Path  string
	Limit int
}

// Inspector is a fake machine: files by path, command outputs, a keyring.
type Inspector struct {
	OS           string
	HomeDir      string
	Files        map[string]string
	ReadErrs     map[string]error // a ReadHead that fails for a reason other than absence
	SystemConfig string           // "" means /etc/ssh/ssh_config
	// SystemConfigUnknown makes SystemSSHConfig return "" (not known here).
	SystemConfigUnknown bool
	Cmds                map[host.Cmd]string
	CmdErrs             map[host.Cmd]error // a command that fails (an exit status, a timeout)
	// Go is what GoToolchain returns; "" with no GoErr means no go on PATH.
	Go     string
	GoErr  error
	Distro string // WSL_DISTRO_NAME
	// Certs and CertsErr are what PersonalCertificates returns; CertsAsked
	// records that it was called.
	Certs       [][]byte
	CertsErr    error
	CertsAsked  bool
	Keyring     string
	KeyringErr  error
	Reads       []Read
	RanCommands []host.Cmd
}

func (f *Inspector) GOOS() string { return f.OS }
func (f *Inspector) Home() string { return f.HomeDir }

func (f *Inspector) SystemSSHConfig() string {
	if f.SystemConfigUnknown {
		return ""
	}
	if f.SystemConfig != "" {
		return f.SystemConfig
	}
	return "/etc/ssh/ssh_config"
}

func (f *Inspector) ReadDir(path string) ([]string, error) {
	prefix := strings.TrimSuffix(path, "/") + "/"
	seen := map[string]bool{}
	for p := range f.Files {
		if rest, ok := strings.CutPrefix(p, prefix); ok {
			name, _, deeper := strings.Cut(rest, "/")
			if deeper {
				name += "/" // a directory, as the real ReadDir marks it
			}
			seen[name] = true
		}
	}
	if len(seen) == 0 {
		return nil, host.ErrNotFound
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

func (f *Inspector) ReadHead(path string, limit int) ([]byte, error) {
	f.Reads = append(f.Reads, Read{path, limit})
	if err := f.ReadErrs[path]; err != nil {
		return nil, err
	}
	text, ok := f.Files[path]
	if !ok {
		return nil, host.ErrNotFound
	}
	b := []byte(text)
	if len(b) > limit {
		b = b[:limit]
	}
	return b, nil
}

func (f *Inspector) Run(_ context.Context, c host.Cmd) (string, error) {
	f.RanCommands = append(f.RanCommands, c)
	if err := f.CmdErrs[c]; err != nil {
		return "", err
	}
	out, ok := f.Cmds[c]
	if !ok {
		return "", host.ErrNotFound
	}
	return out, nil
}

func (f *Inspector) GoToolchain() (string, error) {
	if f.GoErr != nil {
		return "", f.GoErr
	}
	if f.Go == "" {
		return "", host.ErrNotFound
	}
	return f.Go, nil
}

func (f *Inspector) WSLDistro() string { return f.Distro }

func (f *Inspector) PersonalCertificates() ([][]byte, error) {
	f.CertsAsked = true
	return f.Certs, f.CertsErr
}

func (f *Inspector) PublicKeyring(context.Context) (string, error) {
	if f.KeyringErr != nil {
		return "", f.KeyringErr
	}
	return f.Keyring, nil
}

// Prober is a fake TLS prober: results and errors by host.
type Prober struct {
	Results map[string]host.TLSResult
	Errs    map[string]error
	Asked   []string
}

func (p *Prober) Probe(_ context.Context, h string) (host.TLSResult, error) {
	p.Asked = append(p.Asked, h)
	if err := p.Errs[h]; err != nil {
		return host.TLSResult{}, err
	}
	r, ok := p.Results[h]
	if !ok {
		return host.TLSResult{}, host.ErrNotFound
	}
	return r, nil
}
