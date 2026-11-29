package doctor

import (
	"context"
	"encoding/base64"
	"fmt"
	"path"
	"strings"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// A private key is read for its header only: the first line says what it is.
const privateHeadLimit = 64

// sshKeyType maps the first field of an OpenSSH public key to an algorithm.
func sshKeyType(t string) (algo string, ok bool) {
	switch {
	case strings.HasPrefix(t, "ssh-rsa"):
		return "RSA", true
	case strings.HasPrefix(t, "ssh-dss"):
		return "DSA", true
	case strings.HasPrefix(t, "ecdsa-sha2-"), strings.HasPrefix(t, "sk-ecdsa-"):
		return "ECDSA", true
	case strings.HasPrefix(t, "ssh-ed25519"), strings.HasPrefix(t, "sk-ssh-ed25519"):
		return "Ed25519", true
	}
	return "", false
}

// rsaBits reads the modulus size from the blob of an ssh-rsa public key.
func rsaBits(blob []byte) int {
	next := func() []byte {
		if len(blob) < 4 {
			return nil
		}
		n := int(blob[0])<<24 | int(blob[1])<<16 | int(blob[2])<<8 | int(blob[3])
		if n < 0 || len(blob) < 4+n {
			return nil
		}
		field := blob[4 : 4+n]
		blob = blob[4+n:]
		return field
	}
	if string(next()) != "ssh-rsa" {
		return 0
	}
	next() // e
	n := next()
	for len(n) > 0 && n[0] == 0 {
		n = n[1:]
	}
	if len(n) == 0 {
		return 0
	}
	bits := (len(n) - 1) * 8
	for b := n[0]; b != 0; b >>= 1 {
		bits++
	}
	return bits
}

// keyOf finds the key in one line of a public key file, authorized_keys or
// known_hosts: the first field that is a key type (options and host names come
// before it). The comment, which may be an e-mail address, is never kept.
func keyOf(line string) (algo string, bits int, ok bool) {
	algo, bits, _, ok = parseKey(line)
	return algo, bits, ok
}

// parseKey is keyOf with the base64 key blob that follows the key type ("" if
// there is none): the blob tells two copies of one key apart from two keys.
func parseKey(line string) (algo string, bits int, blob string, ok bool) {
	fields := strings.Fields(line)
	for i, f := range fields {
		a, isKey := sshKeyType(f)
		if !isKey {
			continue
		}
		if i+1 < len(fields) {
			blob = fields[i+1]
		}
		if a == "RSA" {
			if b, err := base64.StdEncoding.DecodeString(blob); err == nil {
				bits = rsaBits(b)
			}
		}
		return a, bits, blob, true
	}
	return "", 0, "", false
}

func tilde(home, path string) string {
	if rest, ok := strings.CutPrefix(path, home); ok {
		return "~" + rest
	}
	return path
}

// CollectSSH reads ~/.ssh and asks the local ssh what it offers.
func CollectSSH(ctx context.Context, in host.Inspector) []Finding {
	dir := path.Join(in.Home(), ".ssh")
	k := readKex(ctx, in)
	tail := append(sshConfigFindings(in, k), kexFinding(k))
	names, err := in.ReadDir(dir)
	if err != nil {
		return append([]Finding{{"INFO", "crypto-ssh", "no ~/.ssh on this machine; no SSH keys to assess."}}, tail...)
	}
	has := map[string]bool{}
	for _, n := range names {
		has[n] = true
	}
	var out []Finding
	for _, n := range names {
		if strings.HasSuffix(n, "/") {
			continue // a directory
		}
		file := path.Join(dir, n)
		switch {
		case strings.HasSuffix(n, ".pub"):
			if f, ok := publicKeyFinding(in, file); ok {
				out = append(out, f)
			}
		case n == "authorized_keys":
			out = append(out, countFinding(in, file, "ssh-authorized", Remote, "authorized_keys: keys of people allowed to log in to this machine"))
		case n == "known_hosts":
			out = append(out, countFinding(in, file, "ssh-host", Vendor, "known_hosts: host keys of the servers this machine has connected to"))
		case has[n+".pub"], isKnownFile(n):
			// A private key with a .pub is reported through the .pub.
		default:
			if f, ok := privateKeyFinding(in, file); ok {
				out = append(out, f)
			}
		}
	}
	return append(out, tail...)
}

func isKnownFile(n string) bool {
	switch n {
	case "config", "environment", "rc", "known_hosts.old", "authorized_keys2":
		return true
	}
	return strings.HasPrefix(n, "known_hosts") || strings.HasPrefix(n, "config.")
}

func publicKeyFinding(in host.Inspector, path string) (Finding, bool) {
	b, err := in.ReadHead(path, host.MaxHead)
	if err != nil {
		return Finding{}, false
	}
	algo, bits, ok := keyOf(strings.SplitN(string(b), "\n", 2)[0])
	if !ok {
		return Finding{}, false
	}
	return Classify(Asset{Source: "ssh-key", Where: tilde(in.Home(), path), Algo: algo, Bits: bits, Kind: Signature, Managed: Self}), true
}

// privateKeyFinding reads the first line of a file that has no .pub. The body
// is never read: the PEM header names the algorithm for the old formats; the
// OpenSSH format does not, so its type is not read.
func privateKeyFinding(in host.Inspector, path string) (Finding, bool) {
	b, err := in.ReadHead(path, privateHeadLimit)
	if err != nil {
		return Finding{}, false
	}
	line := strings.SplitN(string(b), "\n", 2)[0]
	where := tilde(in.Home(), path)
	switch strings.TrimSpace(line) {
	case "-----BEGIN RSA PRIVATE KEY-----":
		return Classify(Asset{Source: "ssh-key", Where: where, Algo: "RSA", Kind: Signature, Managed: Self}), true
	case "-----BEGIN DSA PRIVATE KEY-----":
		return Classify(Asset{Source: "ssh-key", Where: where, Algo: "DSA", Kind: Signature, Managed: Self}), true
	case "-----BEGIN EC PRIVATE KEY-----":
		return Classify(Asset{Source: "ssh-key", Where: where, Algo: "ECDSA", Kind: Signature, Managed: Self}), true
	case "-----BEGIN OPENSSH PRIVATE KEY-----":
		return Finding{"INFO", "crypto-ssh-key", where + ": an OpenSSH private key with no .pub next to it; its type is not read. Run `ssh-keygen -y -f` on it yourself to see the type."}, true
	}
	return Finding{}, false
}

func countFinding(in host.Inspector, path, source string, managed Managed, what string) Finding {
	name := "crypto-" + source
	where := tilde(in.Home(), path)
	b, err := in.ReadHead(path, host.MaxHead)
	if err != nil {
		return Finding{"INFO", name, where + ": not readable."}
	}
	counts := map[string]int{}
	for _, line := range strings.Split(string(b), "\n") {
		if algo, _, ok := keyOf(line); ok {
			counts[algo]++
		}
	}
	rsa := counts["RSA"]
	other := 0
	for a, n := range counts {
		if a != "RSA" {
			other += n
		}
	}
	truncated := ""
	if len(b) >= host.MaxHead {
		truncated = fmt.Sprintf(" Only the first %d KiB was scanned.", host.MaxHead>>10)
	}
	detail := fmt.Sprintf("%s: %d RSA and %d other keys (%s).%s", where, rsa, other, what, truncated)
	if rsa > 0 {
		c := Classify(Asset{Source: source, Where: where, Algo: "RSA", Kind: Signature, Managed: managed})
		detail = fmt.Sprintf("%s: %d RSA and %d other keys (%s). %s", where, rsa, other, what, tail(c.Detail))
	}
	return Finding{"INFO", name, detail}
}

// tail drops the "where (algo, kind): " head of a classified detail.
func tail(d string) string {
	if _, rest, ok := strings.Cut(d, "): "); ok {
		return rest
	}
	return d
}

func kexFinding(k sshKex) Finding {
	if k.defaults == nil {
		return Finding{"INFO", "crypto-ssh-kex", "ssh is not available here; the key exchange it offers is not assessed."}
	}
	if len(k.defaults) > 0 && isPostQuantum(k.defaults[0]) {
		return Classify(Asset{Source: "ssh-kex", Where: "ssh default key exchange", Algo: k.defaults[0], Kind: KeyExchange, Managed: Self})
	}
	if best := k.bestHybrid(); best != "" {
		return Finding{"INFO", "crypto-ssh-kex", "this ssh supports " + best + " but not by default; the crypto-ssh-config line says what to write."}
	}
	return Finding{"INFO", "crypto-ssh-kex", "this ssh offers no post-quantum hybrid key exchange; update OpenSSH (9.0 and later use one by default). This is where harvest now, decrypt later is closed."}
}
