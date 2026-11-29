package doctor

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// CollectAgent lists the keys an ssh agent holds (ssh-add -L) that ~/.ssh
// does not: a key that only a password manager or the OS keychain holds has
// no file there. A key is named by its fingerprint; its comment, which may be
// an e-mail address, is never printed.
func CollectAgent(ctx context.Context, in host.Inspector) []Finding {
	const name = "crypto-ssh-agent"
	out, err := in.Run(ctx, host.SSHAgentList)
	switch {
	case errors.Is(err, host.ErrNoAgent):
		return []Finding{{"INFO", name, "no ssh agent answered (SSH_AUTH_SOCK, or the Windows OpenSSH agent); keys that only an agent holds (a password manager, the OS keychain) are not assessed."}}
	case errors.Is(err, host.ErrAgentEmpty):
		return []Finding{{"INFO", name, "the ssh agent listed no keys, or refused to list them (a locked agent); not assessed."}}
	case errors.Is(err, host.ErrNotFound):
		return []Finding{{"INFO", name, "ssh-add is not available; keys an ssh agent holds are not assessed."}}
	case err != nil:
		return []Finding{{"INFO", name, "ssh-add -L failed (" + reason(err) + "); keys an ssh agent holds are not assessed."}}
	}
	inDir := publicBlobs(in)
	var fs []Finding
	read, also := 0, 0
	for _, line := range strings.Split(out, "\n") {
		algo, bits, blob, ok := parseKey(line)
		if !ok {
			continue
		}
		read++
		if inDir[blob] {
			also++
			continue
		}
		fs = append(fs, Classify(Asset{Source: "ssh-agent", Where: "ssh agent key " + fingerprint(blob), Algo: algo, Bits: bits, Kind: Signature, Managed: Agent}))
	}
	if read == 0 {
		return []Finding{{"INFO", name, "the ssh agent answered with no key this doctor can read; not assessed."}}
	}
	if also > 0 {
		fs = append(fs, Finding{"INFO", name, fmt.Sprintf("%d of the keys the ssh agent holds are also in ~/.ssh and are reported there.", also)})
	}
	return fs
}

// publicBlobs is the key blob of every .pub in ~/.ssh.
func publicBlobs(in host.Inspector) map[string]bool {
	blobs := map[string]bool{}
	dir := path.Join(in.Home(), ".ssh")
	names, err := in.ReadDir(dir)
	if err != nil {
		return blobs
	}
	for _, n := range names {
		if !strings.HasSuffix(n, ".pub") {
			continue
		}
		b, err := in.ReadHead(path.Join(dir, n), host.MaxHead)
		if err != nil {
			continue
		}
		if _, _, blob, ok := parseKey(strings.SplitN(string(b), "\n", 2)[0]); ok && blob != "" {
			blobs[blob] = true
		}
	}
	return blobs
}

// fingerprint is the SHA256 fingerprint that ssh-keygen -l and ssh-add -l
// print, so the key can be found where the agent gets it.
func fingerprint(blob string) string {
	b, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return "(fingerprint not readable)"
	}
	sum := sha256.Sum256(b)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}
