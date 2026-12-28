// Command forbidden-tokens keeps locally declared tokens out of this public
// repository. The list lives outside it: ~/.config/dotfiles/forbidden-tokens,
// the file that $DOTFILES_FORBIDDEN_TOKENS names, or, for a host without the
// file, the text in $DOTFILES_FORBIDDEN_TOKENS_TEXT.
//
// Without a list it finds nothing and passes, so it is no secret scanner for
// CI. The commit hooks and `just ci` pass --require-list and --min-tokens,
// which turn a missing or shortened list into a failure.
//
// Exit 0 means clean, 1 that something was found or the gate refused, and 2
// that the scan could not run.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/forbidden-tokens/internal/tokenscan"
)

const usage = `usage: forbidden-tokens MODE [flags] [FILE...]

  staged            the staged paths and added lines; refuses artifacts and binaries
  commit-msg FILE   the message about to be recorded
  branch            what every commit since the base adds, its message, author and committer
  tree              every tracked path and text file at HEAD
  file FILE...      whole files, such as a pull request body
`

var errNoBase = errors.New("there is no refs/remotes/origin/main to scan from (get it with: git fetch origin main:refs/remotes/origin/main, or pass --base REF)")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	mode := ""
	if len(args) > 0 {
		mode, args = args[0], args[1:]
	}
	var gate tokenscan.Gate
	flags := flag.NewFlagSet("forbidden-tokens", flag.ContinueOnError)
	// The error of the flag package shows what was typed, such as the name of a file.
	flags.SetOutput(io.Discard)
	flags.Usage = func() {
		flags.SetOutput(stderr)
		fmt.Fprint(stderr, usage+"\nflags:\n")
		flags.PrintDefaults()
	}
	flags.BoolVar(&gate.RequireList, "require-list", false, "fail when no token loads, instead of finding nothing")
	flags.IntVar(&gate.MinTokens, "min-tokens", 0, "fail when the list holds fewer than `N` tokens")
	base := flags.String("base", "", "branch: scan the commits that `REF` does not have, instead of those that refs/remotes/origin/main does not have")
	head := flags.String("head", "HEAD", "branch: scan up to `REF`, which need not be checked out")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		fmt.Fprintln(stderr, "check-forbidden-tokens: a flag is unknown, or its value is missing or wrong")
		return 2
	}

	if !tokenscan.Accepts(mode, flags.NArg()) {
		flags.Usage()
		return 2
	}

	source, tokens, err := loadList(stderr)
	if err != nil {
		fmt.Fprintf(stderr, "check-forbidden-tokens: %v\n", err)
		return 2
	}
	if refusal := gate.Refusal(source, tokens); refusal != "" {
		fmt.Fprintf(stderr, "check-forbidden-tokens: FAILED -- %s\n", refusal)
		return 1
	}

	result, err := scan(mode, *base, *head, gate.Bases(), flags.Args(), tokens)
	if err != nil {
		fmt.Fprintf(stderr, "check-forbidden-tokens: %v\n", err)
		return 2
	}
	if report := result.Report(); report != "" {
		fmt.Fprint(stderr, report)
		return 1
	}
	if len(tokens) == 0 {
		fmt.Fprintln(stdout, "check-forbidden-tokens: no forbidden token loaded ($DOTFILES_FORBIDDEN_TOKENS, $DOTFILES_FORBIDDEN_TOKENS_TEXT, or dotfiles/forbidden-tokens in $XDG_CONFIG_HOME or ~/.config); token scan skipped.")
		return 0
	}
	fmt.Fprintf(stdout, "check-forbidden-tokens: OK -- %s scan clean.\n", mode)
	return 0
}

// loadList reads the first list that exists. It returns the name of its source,
// or "" when there is none.
func loadList(stderr io.Writer) (string, tokenscan.Tokens, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	text, hasText := os.LookupEnv("DOTFILES_FORBIDDEN_TOKENS_TEXT")
	for _, source := range tokenscan.Sources(tokenscan.Settings{
		File: os.Getenv("DOTFILES_FORBIDDEN_TOKENS"), Text: text, HasText: hasText, XDGConfig: os.Getenv("XDG_CONFIG_HOME"), Home: home,
	}) {
		text, err := readSource(source, stderr)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		return source.Name, tokenscan.ParseTokens(text), err
	}
	return "", nil, nil
}

func readSource(source tokenscan.Source, stderr io.Writer) (string, error) {
	if source.Path == "" {
		return source.Text, nil
	}
	// The path is the list itself when somebody put the text into the variable for the path.
	what := "the list of forbidden tokens (" + source.Name + ")"
	text, err := os.ReadFile(source.Path)
	if err != nil {
		return "", unread(what, err)
	}
	info, err := os.Stat(source.Path)
	if err != nil {
		return "", unread(what, err)
	}
	if warning := tokenscan.PermissionWarning(runtime.GOOS, source.Name, uint32(info.Mode().Perm())); warning != "" {
		fmt.Fprintf(stderr, "check-forbidden-tokens: %s\n", warning)
	}
	return string(text), nil
}

// unread says what cannot be read and why, without the path that an error of the
// os package shows.
func unread(what string, err error) error {
	if failed, ok := errors.AsType[*os.PathError](err); ok {
		return fmt.Errorf("cannot read %s: %w", what, failed.Err)
	}
	return errors.New("cannot read " + what)
}

func scan(mode, base, head string, bases, files []string, tokens tokenscan.Tokens) (tokenscan.Result, error) {
	switch mode {
	case "staged":
		return scanStaged(tokens)
	case "commit-msg":
		return scanMessage(files[0], tokens)
	case "branch":
		return scanBranch(base, head, bases, tokens)
	case "tree":
		return scanTree(tokens)
	}
	return scanFiles(files, tokens)
}

func scanStaged(tokens tokenscan.Tokens) (tokenscan.Result, error) {
	names, err := git(nil, "diff", "--cached", "--name-only", "-z", "--diff-filter=ACMR", "-M")
	if err != nil {
		return tokenscan.Result{}, err
	}
	numstat, err := git(nil, "diff", "--cached", "--numstat", "-z", "--diff-filter=ACMR", "-M")
	if err != nil {
		return tokenscan.Result{}, err
	}
	diff, err := output(slices.Concat([]string{"diff", "--cached"}, diffForm)...)
	if err != nil {
		return tokenscan.Result{}, err
	}
	change := tokenscan.StagedChange{Names: string(names), Numstat: string(numstat), Diff: diff}
	return tokens.Staged(change, os.Getenv("DOTFILES_ALLOW_BINARY") == "1")
}

func scanMessage(name string, tokens tokenscan.Tokens) (tokenscan.Result, error) {
	text, err := os.ReadFile(name) //nolint:gosec // G304: git names the file of its message.
	if err != nil {
		return tokenscan.Result{}, unread(tokens.Redact(name), err)
	}
	config, err := output("config", "--list", "-z")
	if err != nil {
		return tokenscan.Result{}, err
	}
	return tokens.Message(tokenscan.CommitMessage{Text: string(text), Editor: os.Getenv("GIT_EDITOR"), Config: config}), nil
}

func scanBranch(base, head string, usual []string, tokens tokenscan.Tokens) (tokenscan.Result, error) {
	to, err := commitID(head)
	if err != nil {
		return tokenscan.Result{}, fmt.Errorf("cannot find the last commit to scan (--head): %w", err)
	}
	from, err := branchBase(base, usual)
	if err != nil {
		return tokenscan.Result{}, err
	}
	log := func(args ...string) (string, error) {
		return output(slices.Concat([]string{"log", "--no-show-signature"}, args, []string{from + ".." + to})...)
	}
	// --text: a binary, or a file that .gitattributes takes out of the diffs, counts too.
	// The combined diff of a merge ignores it, and git 2.98.0 cuts a line there at a NUL.
	changes, err := log(slices.Concat([]string{"--format=commit %H %P", "--raw", "--patch", "--diff-merges=separate", "--text", "-M"}, diffForm)...)
	if err != nil {
		return tokenscan.Result{}, err
	}
	messages, err := log("-z", "--no-patch", "--format=%H%n%an <%ae>%n%cn <%ce>%n%B")
	if err != nil {
		return tokenscan.Result{}, err
	}
	cut, err := shallow()
	if err != nil {
		return tokenscan.Result{}, err
	}
	return tokens.Branch(tokenscan.BranchLog{Changes: changes, Messages: messages, Shallow: cut})
}

// shallow is the ids of the commits whose parents a shallow clone lacks.
func shallow() (string, error) {
	name, err := output("rev-parse", "--git-path", "shallow")
	if err != nil {
		return "", err
	}
	ids, err := os.ReadFile(strings.TrimSuffix(name, "\n")) //nolint:gosec // G304: git names its own file.
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", unread("git's list of the commits where a shallow clone ends", err)
	}
	return string(ids), nil
}

// branchBase is the commit to scan from. A named base must exist: a typo must
// not read as a clean branch.
func branchBase(named string, usual []string) (string, error) {
	if named != "" {
		id, err := commitID(named)
		if err != nil {
			return "", fmt.Errorf("cannot find the commit to scan from (--base): %w", err)
		}
		return id, nil
	}
	for _, ref := range usual {
		// show-ref takes a name only as it is; rev-parse also tries it below refs/tags and refs/heads.
		// An error means that the ref is not there: git itself works, or the head had no id.
		if id, err := output("show-ref", "--verify", "--hash", "--", ref); err == nil {
			return strings.TrimSpace(id), nil
		}
	}
	return "", errNoBase
}

func commitID(ref string) (string, error) {
	out, err := output("rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	return strings.TrimSpace(out), err
}

func scanTree(tokens tokenscan.Tokens) (tokenscan.Result, error) {
	listing, err := git(nil, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
	if err != nil {
		return tokenscan.Result{}, err
	}
	blobs, err := tokenscan.Blobs(string(listing))
	if err != nil {
		return tokenscan.Result{}, err
	}
	// Ids go in, not paths: a path can hold a line end.
	var ids bytes.Buffer
	for _, blob := range blobs {
		ids.WriteString(blob.ID + "\n")
	}
	batch, err := git(&ids, "cat-file", "--batch", "--buffer")
	if err != nil {
		return tokenscan.Result{}, err
	}
	return tokens.Tree(blobs, batch)
}

func scanFiles(files []string, tokens tokenscan.Tokens) (tokenscan.Result, error) {
	var out tokenscan.Result
	for _, name := range files {
		text, err := os.ReadFile(name)
		if err != nil {
			return tokenscan.Result{}, unread(tokens.Redact(name), err)
		}
		out.Findings = append(out.Findings, tokens.File(name, string(text)).Findings...)
	}
	return out, nil
}

// diffForm asks for a diff in the one form that the core reads, whatever the
// caller's git config says.
var diffForm = []string{
	"--unified=0", "--inter-hunk-context=0", "--no-color", "--no-ext-diff", "--no-textconv", "--no-relative",
	"--src-prefix=a/", "--dst-prefix=b/", "--submodule=short", "--ignore-submodules=none",
}

func output(args ...string) (string, error) {
	out, err := git(nil, args...)
	return string(out), err
}

// git reads what a push would send, whatever is replaced or converted here.
func git(stdin io.Reader, args ...string) ([]byte, error) {
	form := []string{"--no-replace-objects", "-c", "core.quotePath=false", "-c", "log.showRoot=true", "-c", "i18n.logOutputEncoding=UTF-8"}
	cmd := exec.Command("git", append(form, args...)...) //nolint:gosec // G204: constants; a named base goes behind --end-of-options.
	cmd.Stdin = stdin
	out, err := cmd.Output()
	if err != nil {
		// What git says can hold a name in a form that a mask misses. The code is -1 when git did not start.
		return nil, fmt.Errorf("git %s failed with exit code %d (its own message is not shown, since it can hold a listed word)", args[0], cmd.ProcessState.ExitCode())
	}
	return out, nil
}
