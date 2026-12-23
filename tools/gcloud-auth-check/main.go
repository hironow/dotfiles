// Command gcloud-auth-check says whether gcloud's two logins work, the one of
// the CLI and the one that libraries use (ADC), and what to run if not. It
// changes nothing and prints no token.
//
// Exit 0 means that there is nothing to fix, 1 that there is, and 2 that the
// check could not run.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/gcloud-auth-check/internal/authcheck"
)

// cloud runs one read-only gcloud command and returns what it prints.
type cloud interface {
	Read(args []string) ([]byte, error)
}

// gcloud is the installed command. The time limit covers one command.
type gcloud struct{ limit time.Duration }

func (g gcloud) Read(args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), g.limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gcloud", args...) //nolint:gosec // G204: the core builds the list from gcloud's own settings
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("not found; install Google Cloud CLI: https://cloud.google.com/sdk/docs/install")
	}
	return out, err
}

func main() {
	os.Exit(run(os.Args[1:], gcloud{time.Minute}, os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"), os.Stdout, os.Stderr))
}

// run checks the credentials file that the environment names, or gcloud's own.
func run(args []string, google cloud, named string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "usage: gcloud-auth-check (it takes no argument)")
		return 2
	}
	state, err := look(google, named)
	if err != nil {
		fmt.Fprintf(stderr, "gcloud-auth-check: %v\n", err)
		return 2
	}
	lines, ok := state.Report()
	fmt.Fprintln(stdout, strings.Join(lines, "\n"))
	if !ok {
		return 1
	}
	return 0
}

func look(google cloud, named string) (authcheck.State, error) {
	state := authcheck.State{FromEnv: named != ""}
	for _, question := range []struct {
		args   []string
		answer any
	}{
		{authcheck.InfoArgs(), &state.Info},
		{authcheck.SettingsArgs(), &state.Settings},
		{authcheck.AccountsArgs(), &state.Accounts},
	} {
		if err := read(google, question.args, question.answer); err != nil {
			return state, err
		}
	}
	state.File = credentials(cmp.Or(named, filepath.Join(state.Info.Config.Paths.GlobalConfigDir, "application_default_credentials.json")))

	_, err := google.Read(authcheck.UserTokenArgs(state.Active()))
	state.UserToken = err == nil
	_, err = google.Read(authcheck.DefaultTokenArgs())
	state.DefaultToken = err == nil

	for _, project := range state.Projects() {
		policy := authcheck.Policy{Project: project}
		policy.Read = read(google, authcheck.PolicyArgs(project), &policy) == nil
		state.Policies = append(state.Policies, policy)
	}
	return state, nil
}

func read(google cloud, args []string, answer any) error {
	out, err := google.Read(args)
	if err == nil {
		err = json.Unmarshal(out, answer)
	}
	if err != nil {
		return fmt.Errorf("gcloud %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func credentials(path string) authcheck.File {
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the file of the user's own login
	if errors.Is(err, fs.ErrNotExist) {
		return authcheck.File{Path: path, State: authcheck.Missing}
	}
	if err != nil {
		return authcheck.File{Path: path, State: authcheck.Unreadable}
	}
	file := authcheck.File{Path: path, State: authcheck.Invalid}
	// Windows has no permission bits; Go makes some up.
	if info, err := os.Stat(path); err == nil && runtime.GOOS != "windows" { //nolint:gosec // G703: the file of the user's own login
		file.Mode = uint32(info.Mode().Perm())
	}
	var key authcheck.Key
	if err := json.Unmarshal(raw, &key); err == nil {
		file.State, file.Key = authcheck.Parsed, key
	}
	return file
}
