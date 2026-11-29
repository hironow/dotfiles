package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

var errNotFoundForTest = host.ErrNotFound

func TestWSLIsSeenFromTheEnvironmentOrTheKernel(t *testing.T) {
	cases := []struct {
		goos, distro, kernel string
		want                 bool
	}{
		{"linux", "Ubuntu", "", true},
		{"linux", "", "6.6.87.2-microsoft-standard-WSL2\n", true}, // ssh, systemd and root sessions have no WSL_DISTRO_NAME
		{"linux", "", "4.4.0-19041-Microsoft\n", true},
		{"linux", "", "6.12.0-1-generic\n", false},
		{"linux", "", "", false},
		{"darwin", "Ubuntu", "", false},
	}
	for _, c := range cases {
		m := &fake.Inspector{OS: c.goos, HomeDir: "/home/u", Distro: c.distro}
		if c.kernel != "" {
			m.Files = map[string]string{"/proc/sys/kernel/osrelease": c.kernel}
		}
		if got := isWSL(m); got != c.want {
			t.Errorf("isWSL(%s, %q, %q) = %v, want %v", c.goos, c.distro, c.kernel, got, c.want)
		}
	}
}

func TestCoverageNamesWhatWasNotScanned(t *testing.T) {
	cases := []struct {
		name       string
		goos       string
		wsl, store bool
		want, not  []string
	}{
		{"macOS", "darwin", false, false, []string{"keychain identities"}, []string{"LocalMachine", "WSL", "scanned the Windows"}},
		{"Linux", "linux", false, false, nil, []string{"keychain", "LocalMachine", "Windows side"}},
		{"Windows, store read", "windows", false, true, []string{`scanned the Windows certificate store CurrentUser\My`, `LocalMachine\My`, "Authenticode", "WSL distributions"}, []string{"keychain"}},
		{"Windows, store not read", "windows", false, false, []string{`the Windows certificate store CurrentUser\My`, `LocalMachine\My`}, []string{"scanned the Windows certificate store"}},
		{"WSL", "linux", true, false, []string{"Windows side", "Windows shell"}, []string{"--home", "LocalMachine"}},
	}
	for _, c := range cases {
		got := coverage(c.goos, c.wsl, c.store)
		for _, w := range append(c.want, "not scanned", "certificate files", "TLS servers unless --probe", "virtual machines and containers", "Sigstore", "Apple notarization", "not a clean bill of health") {
			if !strings.Contains(got, w) {
				t.Errorf("%s: coverage lacks %q: %s", c.name, w, got)
			}
		}
		for _, n := range c.not {
			if strings.Contains(got, n) {
				t.Errorf("%s: coverage has %q: %s", c.name, n, got)
			}
		}
	}
}

func TestRunEndsWithTheCoverageOfThisMachine(t *testing.T) {
	m := certMachine(nil, nil)
	fs := Run(context.Background(), m, nil, Embedded().Checked)
	last := fs[len(fs)-1]
	if last.Name != "crypto-coverage" || !strings.Contains(last.Detail, `scanned the Windows certificate store CurrentUser\My`) {
		t.Errorf("a Windows run whose store was read does not say so last: %+v", last)
	}
	if find(fs, "crypto-cert", "holds no certificate") == nil {
		t.Errorf("a Windows run does not report its certificate store: %+v", fs)
	}
	fs = Run(context.Background(), certMachine(nil, errors.New("Access is denied.")), nil, Embedded().Checked)
	if last := fs[len(fs)-1]; strings.Contains(last.Detail, "scanned the Windows certificate store") {
		t.Errorf("a Windows run whose store was not read says it was scanned: %+v", last)
	}
}
