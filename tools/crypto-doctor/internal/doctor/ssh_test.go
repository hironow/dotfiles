package doctor

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// sshString and sshMPInt build the wire format of an OpenSSH public key blob.
func sshString(b []byte) []byte {
	n := len(b)
	return append([]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}, b...)
}

func rsaPub(t *testing.T, bits int) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	n := key.N.Bytes()
	if n[0]&0x80 != 0 {
		n = append([]byte{0}, n...)
	}
	blob := append(sshString([]byte("ssh-rsa")), sshString([]byte{1, 0, 1})...)
	blob = append(blob, sshString(n)...)
	return "ssh-rsa " + base64.StdEncoding.EncodeToString(blob) + " someone@example.com"
}

const ed25519Pub = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl someone@example.com"

const canary = "CANARY-PRIVATE-KEY-BODY-DO-NOT-PRINT"

func privateHeaderFixture(kind string) string {
	return "-----BEGIN " + kind + " PRIVATE KEY-----"
}

func machine(t *testing.T) *fake.Inspector {
	return &fake.Inspector{
		OS: "linux", HomeDir: "/home/u",
		Files: map[string]string{
			"/home/u/.ssh/id_rsa.pub":      rsaPub(t, 2048),
			"/home/u/.ssh/id_rsa":          privateHeaderFixture("OPENSSH") + "\n" + canary + "\n",
			"/home/u/.ssh/id_ed25519.pub":  ed25519Pub,
			"/home/u/.ssh/id_ed25519":      privateHeaderFixture("OPENSSH") + "\n" + canary + "\n",
			"/home/u/.ssh/legacy":          privateHeaderFixture("RSA") + "\n" + canary + "\n",
			"/home/u/.ssh/config":          "Host *\n",
			"/home/u/.ssh/authorized_keys": rsaPub(t, 2048) + "\n" + ed25519Pub + "\n" + "command=\"x\" " + rsaPub(t, 2048) + "\n",
			"/home/u/.ssh/known_hosts":     "github.com " + rsaPub(t, 3072) + "\n|1|abc|def " + ed25519Pub + "\n",
		},
		Cmds: map[host.Cmd]string{host.SSHQueryKex: supported10, host.SSHDefaultKex: defaults10},
	}
}

func find(fs []Finding, name, contains string) *Finding {
	for i := range fs {
		if fs[i].Name == name && strings.Contains(fs[i].Detail, contains) {
			return &fs[i]
		}
	}
	return nil
}

func TestCollectSSHKeys(t *testing.T) {
	fs := CollectSSH(context.Background(), machine(t))
	if f := find(fs, "crypto-ssh-key", "~/.ssh/id_rsa.pub (RSA 2048"); f == nil || f.Level != "WARN" {
		t.Errorf("own RSA public key not reported as WARN with its size: %+v", fs)
	}
	if f := find(fs, "crypto-ssh-key", "~/.ssh/id_ed25519.pub (Ed25519"); f == nil || f.Level != "INFO" {
		t.Errorf("own ed25519 key not reported as INFO: %+v", fs)
	}
	if f := find(fs, "crypto-ssh-key", "~/.ssh/legacy (RSA"); f == nil || f.Level != "WARN" {
		t.Errorf("a PEM RSA private key without a .pub is not reported from its header: %+v", fs)
	}
	for _, f := range fs {
		if strings.Contains(f.Detail, "id_rsa (") || strings.Contains(f.Detail, "id_ed25519 (") {
			t.Errorf("a private key with a .pub is reported twice: %s", f)
		}
	}
}

func TestCollectSSHPrivateHeaders(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header string
		level  string
		detail string
	}{
		{"RSA with surrounding whitespace", " \t" + privateHeaderFixture("RSA") + "\r", "WARN", "(RSA,"},
		{"DSA", privateHeaderFixture("DSA"), "INFO", "(DSA,"},
		{"EC", privateHeaderFixture("EC"), "INFO", "(ECDSA,"},
		{"OpenSSH", privateHeaderFixture("OPENSSH"), "INFO", "its type is not read"},
		{"unsupported type", privateHeaderFixture("OTHER"), "", ""},
		{"malformed marker", strings.TrimSuffix(privateHeaderFixture("RSA"), "-"), "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := &fake.Inspector{OS: "linux", HomeDir: "/home/u", Files: map[string]string{
				"/home/u/.ssh/fixture": tc.header + "\n" + canary + "\n",
			}}
			finding := find(CollectSSH(context.Background(), in), "crypto-ssh-key", "~/.ssh/fixture")
			if tc.level == "" {
				if finding != nil {
					t.Fatal("an invalid or unsupported header produced a key finding")
				}
				return
			}
			if finding == nil || finding.Level != tc.level || !strings.Contains(finding.Detail, tc.detail) {
				t.Fatalf("expected level %s and detail containing %q", tc.level, tc.detail)
			}
			if strings.Contains(finding.String(), canary) {
				t.Fatal("a private key body reached the output")
			}
		})
	}
}

func TestCollectSSHAuthorizedAndKnownHosts(t *testing.T) {
	fs := CollectSSH(context.Background(), machine(t))
	if f := find(fs, "crypto-ssh-authorized", "2 RSA"); f == nil || f.Level != "INFO" {
		t.Errorf("authorized_keys RSA entries (one with options) not counted as INFO: %+v", fs)
	}
	if f := find(fs, "crypto-ssh-host", "1 RSA"); f == nil || f.Level != "INFO" {
		t.Errorf("known_hosts RSA host keys not counted as INFO: %+v", fs)
	}
}

func TestCollectSSHKexCapability(t *testing.T) {
	fs := CollectSSH(context.Background(), machine(t))
	if f := find(fs, "crypto-ssh-kex", "mlkem768x25519-sha256"); f == nil || f.Level != "OK" {
		t.Errorf("a client with a hybrid key exchange is not reported OK: %+v", fs)
	}
	m := machine(t)
	m.Cmds[host.SSHQueryKex] = supported84
	m.Cmds[host.SSHDefaultKex] = defaults84
	if f := find(CollectSSH(context.Background(), m), "crypto-ssh-kex", "no post-quantum"); f == nil || f.Level != "INFO" {
		t.Errorf("a client without a hybrid key exchange is not reported INFO")
	}
}

func TestCollectSSHNeverReadsAKeyBody(t *testing.T) {
	m := machine(t)
	fs := CollectSSH(context.Background(), m)
	for _, f := range fs {
		if strings.Contains(f.String(), canary) {
			t.Fatalf("a private key body reached the output: %s", f)
		}
	}
	for _, r := range m.Reads {
		// Only public keys, the key lists and the ssh_config files are read whole.
		whole := strings.HasSuffix(r.Path, ".pub") || strings.HasSuffix(r.Path, "authorized_keys") ||
			strings.HasSuffix(r.Path, "known_hosts") || r.Path == "/home/u/.ssh/config" || r.Path == "/etc/ssh/ssh_config"
		if !whole && r.Limit > 64 {
			t.Errorf("%s was read with a limit of %d: a private key is read for its header only", r.Path, r.Limit)
		}
	}
}

func TestCollectSSHWithoutADirectory(t *testing.T) {
	fs := CollectSSH(context.Background(), &fake.Inspector{OS: "linux", HomeDir: "/home/u"})
	if f := find(fs, "crypto-ssh", "no ~/.ssh"); f == nil || f.Level != "INFO" {
		t.Errorf("a machine without ~/.ssh is not reported as INFO: %+v", fs)
	}
}
