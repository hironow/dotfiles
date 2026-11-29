package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goccy/go-json"
)

func TestRunCLIOnAnEmptyHome(t *testing.T) {
	var out bytes.Buffer
	if code := RunCLI(context.Background(), []string{"--home", t.TempDir()}, &out); code != 0 {
		t.Fatalf("exit %d on an empty home:\n%s", code, out.String())
	}
	if !strings.HasPrefix(out.String(), "INFO crypto-premise - ") {
		t.Errorf("output does not start with the premise:\n%s", out.String())
	}
}

func TestRunCLIJSONAndExitCode(t *testing.T) {
	home := t.TempDir()
	ssh := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(ssh, 0o700); err != nil {
		t.Fatal(err)
	}
	// A legacy PEM RSA private key header: own RSA key, so WARN and exit 1.
	if err := os.WriteFile(filepath.Join(ssh, "legacy"), []byte("-----BEGIN RSA PRIVATE KEY-----\nSECRET-CANARY\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code := RunCLI(context.Background(), []string{"--home", home, "--json"}, &out)
	if code != 1 {
		t.Fatalf("exit %d, want 1 for an own RSA key", code)
	}
	var fs []struct{ Level, Name, Detail string }
	if err := json.Unmarshal(out.Bytes(), &fs); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "SECRET-CANARY") {
		t.Errorf("a private key body reached the output")
	}
	var warn bool
	for _, f := range fs {
		warn = warn || (f.Level == "WARN" && strings.Contains(f.Detail, "~/.ssh/legacy"))
	}
	if !warn {
		t.Errorf("no WARN for ~/.ssh/legacy: %s", out.String())
	}
}

func TestRunCLIRejectsArguments(t *testing.T) {
	var out bytes.Buffer
	if code := RunCLI(context.Background(), []string{"extra"}, &out); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
}

func TestRunCLIHelpExplainsTheToolAndWritesNothing(t *testing.T) {
	var out bytes.Buffer
	if code := RunCLI(context.Background(), []string{"--help"}, &out); code != 0 {
		t.Fatalf("--help exit %d", code)
	}
	for _, want := range []string{"never writes", "WARN", "INFO", "--json", "harvest now, decrypt later", "ML-KEM"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("--help lacks %q:\n%s", want, out.String())
		}
	}
}
