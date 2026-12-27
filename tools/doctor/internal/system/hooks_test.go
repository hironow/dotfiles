package system_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// TestTheFakeAndTheRealHooksKeepOneContract runs one suite against both, with
// a program that tells what it was started with.
func TestTheFakeAndTheRealHooksKeepOneContract(t *testing.T) {
	t.Setenv(asProgram, "answer")
	t.Setenv("XDG_STATE_HOME", "the log of this machine")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pretended := fake.NewHooks()
	pretended.Install(self, func(call fake.HookCall) port.Output {
		return port.Output{
			Stdout: filepath.Base(call.Folder) + "|" + filepath.Base(call.State) + "|" + string(call.Input) + "|" + call.Args[0],
			Stderr: "a note", ExitCode: 2,
		}
	})
	for name, hooks := range map[string]port.Hooks{"fake": pretended, "real": system.Hooks{}} {
		t.Run(name, func(t *testing.T) {
			folder, remove, err := hooks.Scratch()
			if err != nil {
				t.Fatal(err)
			}
			base := filepath.Base(folder)
			want := port.Output{Stdout: base + "|" + base + "|a question|word", Stderr: "a note", ExitCode: 2}
			if out, err := hooks.Ask(t.Context(), folder, []byte("a question"), self, "word"); err != nil || out != want {
				t.Errorf("Ask() = %+v, %v; want %+v", out, err, want)
			}
			if out, err := hooks.Ask(t.Context(), folder, nil, filepath.Join(t.TempDir(), "gone")); err == nil {
				t.Errorf("a program that is not there answers %+v", out)
			}
			late, cancel := context.WithCancel(t.Context())
			cancel()
			if out, err := hooks.Ask(late, folder, nil, self, "word"); !errors.Is(err, context.Canceled) {
				t.Errorf("a question without time left = %+v, %v", out, err)
			}
			other, removeOther, err := hooks.Scratch()
			if err != nil || other == folder {
				t.Errorf("Scratch() = %q, %v; want another folder than %q", other, err, folder)
			}
			removeOther()
			remove()
			if out, err := hooks.Ask(t.Context(), folder, nil, self, "word"); err == nil {
				t.Errorf("a folder that was removed still runs a program: %+v", out)
			}
		})
	}
}

// A program takes only a full path as the place of its state.
func TestAScratchFolderIsNamedInFull(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, ".")
	}
	folder, remove, err := system.Hooks{}.Scratch()
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	if !filepath.IsAbs(folder) {
		t.Errorf("Scratch() = %q, want a full path", folder)
	}
}

func TestAScratchFolderIsEmptyAndGoesWithWhatIsInIt(t *testing.T) {
	t.Parallel()
	folder, remove, err := system.Hooks{}.Scratch()
	if err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
		t.Errorf("Scratch() holds %v, %v", entries, err)
	}
	if err := os.WriteFile(filepath.Join(folder, "log"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	remove()
	if _, err := os.Stat(folder); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder is still there: %v", err)
	}
}
