package doctor

import (
	"strings"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

const kernelRelease = "/proc/sys/kernel/osrelease"

// isWSL is the rule of ca-doctor: WSL_DISTRO_NAME, or a kernel release that
// names Microsoft. The variable is set only in a shell that wsl.exe started;
// ssh, systemd and root sessions have only the kernel name. A container on
// WSL counts too: its line only says that Windows was not scanned, which is
// true there as well.
func isWSL(in host.Inspector) bool {
	if in.GOOS() != "linux" {
		return false
	}
	if in.WSLDistro() != "" {
		return true
	}
	b, err := in.ReadHead(kernelRelease, 256)
	return err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft")
}

// coverage names what this run did not scan, so that the absence of a WARN
// is not read as a clean bill of health (ADR-0066 D2).
func coverage(goos string, wsl, storeRead bool) string {
	var b strings.Builder
	if goos == "windows" && storeRead {
		b.WriteString("scanned " + personalStore + ". ")
	}
	not := []string{
		"certificate files",
		"the OS trust store (ca-doctor checks it)",
		"TLS servers unless --probe is given",
		"the virtual machines and containers this machine runs (run crypto-doctor inside each)",
	}
	switch goos {
	case "darwin":
		not = append(not, "keychain identities")
	case "windows":
		if !storeRead {
			not = append(not, personalStore)
		}
		not = append(not, `the store LocalMachine\My`, "Authenticode signatures (scripts/ollama_host.py trusts them)", "the WSL distributions (run just crypto-doctor inside each)")
	}
	b.WriteString("not scanned: " + strings.Join(not, ", ") + ".")
	if wsl {
		b.WriteString(" This is WSL: the Windows side (its ~/.ssh, its ssh-agent and its certificate store) is not scanned from here; run just crypto-doctor in a Windows shell.")
	}
	b.WriteString(" The repository's OpenPGP signing keys come from a reviewed record that CI checks against the checkout (repo-lint crypto-anchors); its other trust paths are not in the record yet: Sigstore attestations (uv in the dev container) and Apple notarization (the macOS AWS CLI).")
	b.WriteString(" Absence of a WARN above is not a clean bill of health.")
	return b.String()
}
