package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GitHub is where the skills CLI gets an owner/name source.
const GitHub = "https://github.com/"

// Git reads repositories with the git command, using the operator's own access.
type Git struct{ Base string }

// Objects fetches the commits and the trees of every branch and tag, but no
// file content, into a temporary folder. The trees name every file version.
func (g Git) Objects(ctx context.Context, repo string) (map[string]bool, error) {
	tmp, err := os.MkdirTemp("", "skills-doctor-")
	if err != nil {
		return nil, fmt.Errorf("temporary folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	dir := filepath.Join(tmp, "repo.git")
	if _, err := git(ctx, "clone", "--quiet", "--bare", "--template=", "--filter=blob:none", "--", g.Base+repo+".git", dir); err != nil {
		return nil, err
	}
	list, err := git(ctx, "-C", dir, "rev-list", "--objects", "--all", "--missing=print")
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for line := range strings.Lines(list) {
		id, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		ids[strings.TrimPrefix(id, "?")] = true // ? marks content that was not fetched
	}
	return ids, nil
}

// git runs one command that must not ask the operator anything.
func git(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // G204: fixed commands; the repository name is checked by LockEntry.Repository and stands behind "--".
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -oBatchMode=yes", "LC_ALL=C")
	return output(cmd)
}

// output runs cmd and returns its standard output; an error carries the last
// line the command wrote to its standard error.
func output(cmd *exec.Cmd) (string, error) {
	var out, problem bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problem
	if err := cmd.Run(); err != nil {
		return "", errors.New(cmd.Args[0] + ": " + reason(problem.String(), err))
	}
	return out.String(), nil
}

func reason(stderr string, err error) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last
	}
	return err.Error()
}
