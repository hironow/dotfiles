package launch

import (
	"strings"
	"testing"
)

func TestOnlyBatchFilesGoThroughCmd(t *testing.T) {
	for path, want := range map[string]bool{
		`C:\shims\claude.cmd`: true,
		`C:\shims\CLAUDE.CMD`: true,
		`C:\shims\claude.bat`: true,
		`C:\bin\claude.exe`:   false,
		`C:\bin\cmd`:          false,
		`/usr/bin/claude`:     false,
	} {
		if got := IsBatchFile(path); got != want {
			t.Errorf("IsBatchFile(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestAShimIsNamedAfterItsProgram(t *testing.T) {
	for path, want := range map[string]string{
		`C:\shims\claude.cmd`: "claude",
		`C:/shims/pi.CMD`:     "pi",
		`codex.v2.cmd`:        "codex.v2",
	} {
		if got := ShimName(path); got != want {
			t.Errorf("ShimName(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestTheProgramBehindAShimIsTheNativeOne(t *testing.T) {
	const shim = `C:\shims\claude.cmd`
	for name, answer := range map[string]string{
		"as mise prints it": "C:\\bin\\claude.exe\r\n",
		"in capitals":       `C:\bin\claude.EXE`,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := BehindShim(shim, answer)
			if err != nil || got != strings.TrimSpace(answer) {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
	for name, answer := range map[string]string{
		"mise knows nothing": "",
		"another shim":       `C:\bin\claude.cmd`,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := BehindShim(shim, answer)
			if err == nil || got != "" {
				t.Fatalf("got %q, want an error", got)
			}
			if !strings.Contains(err.Error(), shim) || !strings.Contains(err.Error(), "install claude with mise") {
				t.Fatalf("err = %v, want the file and what to do", err)
			}
		})
	}
}
