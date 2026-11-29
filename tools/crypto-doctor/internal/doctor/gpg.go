package doctor

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// gpgAlgo maps the public-key algorithm number of `gpg --with-colons`.
func gpgAlgo(n string) string {
	switch n {
	case "1", "2", "3":
		return "RSA"
	case "17":
		return "DSA"
	case "18":
		return "ECDH"
	case "19":
		return "ECDSA"
	case "22":
		return "EdDSA"
	}
	return "algorithm " + n
}

type gpgKey struct {
	keyID string
	algo  string
	bits  int
	caps  string
}

// CollectGPG assesses the GnuPG key that signs the commits, by the key id or
// the e-mail address in user.signingkey, and counts the keys of other people.
func CollectGPG(ctx context.Context, in host.Inspector) []Finding {
	format, _ := in.Run(ctx, host.GitGPGFormat)
	sign, _ := in.Run(ctx, host.GitGPGSign)
	signing := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(mustRun(ctx, in, host.GitSigningKey)), "0x"))
	var out []Finding
	if strings.TrimSpace(format) == "ssh" {
		out = append(out, Finding{"INFO", "crypto-gpg-sign", "git signs with an SSH key (gpg.format=ssh); see the crypto-ssh-key lines for it. The GnuPG keyring is not the signing key."})
		signing = ""
	} else if strings.TrimSpace(sign) == "true" {
		out = append(out, Finding{"INFO", "crypto-gpg-sign", "commit.gpgsign=true: commits are signed with a GnuPG key; the key is assessed below."})
	}
	ring, err := in.PublicKeyring(ctx)
	if err != nil {
		return append(out, Finding{"INFO", "crypto-gpg", "no GnuPG keyring on this machine (or gpg is not available); no GnuPG keys to assess."})
	}
	all := groups(ring)
	own := ownGroup(all, signing)
	rsaOther, other := 0, 0
	for _, g := range all {
		if (g.id == own && own != "") || len(g.keys) == 0 {
			continue
		}
		if g.keys[0].algo == "RSA" {
			rsaOther++
		} else {
			other++
		}
	}
	for _, g := range all {
		if g.id != own || own == "" {
			continue
		}
		for _, k := range g.keys {
			for _, kind := range kindsOf(k.caps) {
				out = append(out, Classify(Asset{Source: "gpg-key", Where: "key 0x" + k.keyID, Algo: k.algo, Bits: k.bits, Kind: kind, Managed: Self}))
			}
		}
	}
	if signing != "" && own == "" {
		out = append(out, Finding{"INFO", "crypto-gpg-key", "user.signingkey is set but no matching public key was found in the keyring; the signing key is not assessed."})
	}
	return append(out, Finding{"INFO", "crypto-gpg-other", fmt.Sprintf("%d RSA and %d other public keys of other people in the keyring: not yours to replace; they matter only if you send them encrypted mail or check their signatures.", rsaOther, other)})
}

func mustRun(ctx context.Context, in host.Inspector, c host.Cmd) string {
	s, _ := in.Run(ctx, c)
	return s
}

type group struct {
	id   string
	keys []gpgKey
	uids []string
}

// groups splits the colon records into one group per primary key.
func groups(text string) []group {
	var gs []group
	for _, line := range strings.Split(text, "\n") {
		f := strings.Split(line, ":")
		switch f[0] {
		case "pub":
			if len(f) < 12 {
				continue
			}
			gs = append(gs, group{id: strings.ToUpper(f[4])})
			addKey(&gs[len(gs)-1], f)
		case "sub":
			if len(gs) > 0 && len(f) >= 12 {
				addKey(&gs[len(gs)-1], f)
			}
		case "uid":
			if len(gs) > 0 && len(f) > 9 {
				gs[len(gs)-1].uids = append(gs[len(gs)-1].uids, f[9])
			}
		}
	}
	return gs
}

func addKey(g *group, f []string) {
	if f[1] != "-" && strings.ContainsAny(f[1], "reid") {
		return
	}
	bits, _ := strconv.Atoi(f[2]) // 0 when the length is not a number
	g.keys = append(g.keys, gpgKey{keyID: strings.ToUpper(f[4]), algo: gpgAlgo(f[3]), bits: bits, caps: f[11]})
}

// ownGroup returns the primary key id whose key id, or user id, matches
// user.signingkey. A short spec (under 8 characters) matches nothing.
func ownGroup(all []group, spec string) string {
	if len(spec) < 8 {
		return ""
	}
	want := strings.ToUpper(spec)
	for _, g := range all {
		for _, k := range g.keys {
			if strings.HasSuffix(k.keyID, want) {
				return g.id
			}
		}
		for _, u := range g.uids {
			if strings.Contains(strings.ToUpper(u), want) {
				return g.id
			}
		}
	}
	return ""
}

// kindsOf reads the capability letters of a key. Lower case letters are what
// this key itself can do; upper case letters are what the key and its subkeys
// can do together, so they are ignored (a primary key marked "scESC" signs and
// certifies; the capital E only says that a subkey encrypts). e is encryption;
// s, c and a (sign, certify, authenticate) are signature uses.
func kindsOf(caps string) []Kind {
	var own strings.Builder
	for _, r := range caps {
		if r >= 'a' && r <= 'z' {
			own.WriteRune(r)
		}
	}
	l := own.String()
	var ks []Kind
	if strings.Contains(l, "e") {
		ks = append(ks, Encryption)
	}
	if strings.ContainsAny(l, "sca") {
		ks = append(ks, Signature)
	}
	return ks
}
