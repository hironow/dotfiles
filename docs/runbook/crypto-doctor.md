# crypto-doctor

Lists what an RSA break, or a quantum computer, would do to the keys on this
machine, and what to replace them with. It reads and never writes.

```sh
just crypto-doctor-build
just crypto-doctor            # text, one line per finding
just crypto-doctor --json     # the same as JSON
just crypto-doctor --home DIR # scan another home directory
```

Exit code: 0 for OK and INFO, 1 when a WARN remains, 2 for ERR.

## Read the first line first

ECC alone does not survive a quantum computer. Shor's algorithm breaks RSA and
ECC (ECDSA, ECDH, Ed25519, X25519) alike. Moving off RSA to ECC helps only if
RSA alone is broken. Against a quantum computer the replacement is
post-quantum: ML-KEM (FIPS 203) for key exchange, ML-DSA (FIPS 204) and SLH-DSA
(FIPS 205) for signatures, in hybrid form while the world moves. AES-256 and
SHA-256 or larger are not affected. Key exchange and encryption come first
(harvest now, decrypt later); signatures can wait.

Every finding therefore gives two verdicts: classical break (RSA only) and
quantum break.

## Levels

- **WARN**: a key of yours, replaceable now, and the replacement clears the
  warning (an RSA key to ed25519).
- **INFO**: not yours to replace (keys of others, host keys, vendor keys), or
  nothing to replace it with yet (a signature has no deployable post-quantum
  form in SSH or GnuPG). It says what to track.
- **OK**: already post-quantum or hybrid (for example the key exchange `ssh`
  offers).

## What it reads (phase 1)

- `~/.ssh`: public keys (type and size), private key files by their first line
  only, `authorized_keys` and `known_hosts` (counts by type), and
  `ssh -Q kex` for a post-quantum hybrid key exchange.
- Git signing: `commit.gpgsign`, `gpg.format`, `user.signingkey`, and the GnuPG
  public keys behind them.

Not scanned yet: TLS endpoints and certificates, the OS trust store, the
Windows certificate store, the repository (Cloud KMS, apt keys, CI signing), and
tool versions. Absence of a WARN is not a clean bill of health.

## Why it cannot change your machine

- The code reads through one interface (`internal/host`) that has no write,
  delete, rename or network method.
- A private key is read for its first 64 bytes only. Nothing from a key body is
  printed. A test plants a marker in a key body and fails if it appears.
- The only commands it can run are `ssh -Q kex` and `git config --get` of three
  keys, with a fixed environment, a time limit and an output cap.
- `gpg` is never run on your `~/.gnupg`: even `gpg --list-keys` creates files and
  starts a daemon there. Only the public keyring file is copied to a private
  temporary directory, `gpg` runs there, and the directory is removed. Private
  keys are not copied.
- The replacements are printed as text. Nothing is run.
