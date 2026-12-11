// Command mise-versions writes the image's frozen tool generation into the
// scripts that carry it.
//
// config/mise/image-tools.toml is the single source for the versions the
// devcontainer bakes into /etc/mise/config.toml, fetches as verified tarballs
// (mise itself among them, ADR 0068), and that install.sh uses on a bare Linux
// host before mise exists. This tool
// is the single writer: `sync` renders those versions into the generated
// regions, `check` reports drift (the gate wired into `just lint` and
// `just check`).
//
// Generated regions — everything else in both files is hand-written:
//
//	.devcontainer/features/dotfiles-tools/install.sh
//	    the body of `cat > /etc/mise/config.toml <<'EOF' ... EOF`
//	    UV_VERSION / JUST_VERSION   (verified tarballs; versions from [tools])
//	    SHELDON_VERSION             (tarball-only tool; version from [fetch])
//	    MISE_VERSION                (mise itself; version from [bootstrap].mise)
//	install.sh
//	    _mise_ver ([bootstrap].mise) / _just_ver ([tools].just)
//
// The same run keeps the source honest: every [tools] and [fetch] tool has to
// exist in config/mise/config.toml, and wherever the host pins an exact version
// the two must agree. [bootstrap].mise is compared with install.sh's _mise_ver
// and the feature's MISE_VERSION only — mise is not a mise tool, so the host
// config carries no entry for it.
// Nothing here touches the network.
//
// This is the second implementation; it replaced scripts/mise_versions.py
// (ADR 0060 recorded the Python exception, ADR 0061 the Go port). Go's standard
// library has no TOML reader and this repo's Go rules ask for the standard
// library first, so only the subset these two files use is parsed, and anything
// else is a hard error instead of a silent misread. The Python test suite
// stayed as an oracle: it reads the generated files back with tomllib.
package main

import (
	"errors"
	"fmt"
	"io"
	"mise-versions/internal/generation"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type renderedFile struct {
	rel  string
	text string
}

func rendered(root string) ([]renderedFile, error) {
	source := filepath.Join(root, generation.SourcePath)
	text, err := readText(source)
	if err != nil {
		return nil, err
	}
	doc, err := generation.ParseSource(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	input, err := readText(filepath.Join(root, generation.HostConfigPath))
	if err != nil {
		return nil, err
	}
	host, err := generation.ParseHost(input)
	if err != nil {
		return nil, err
	}
	if err := generation.Validate(doc, host); err != nil {
		return nil, err
	}
	feature, err := readText(filepath.Join(root, generation.FeatureInstallPath))
	if err != nil {
		return nil, err
	}
	bootstrap, err := readText(filepath.Join(root, generation.BootstrapInstallPath))
	if err != nil {
		return nil, err
	}
	renderedFeature, err := generation.RenderFeature(feature, doc)
	if err != nil {
		return nil, err
	}
	renderedBootstrap, err := generation.RenderBootstrap(bootstrap, doc)
	if err != nil {
		return nil, err
	}
	return []renderedFile{
		{generation.FeatureInstallPath, renderedFeature},
		{generation.BootstrapInstallPath, renderedBootstrap},
	}, nil
}

func readText(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the path comes from this repo's own layout
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func check(root string, stdout, stderr io.Writer) int {
	files, err := rendered(root)
	if err != nil {
		return report(stderr, err)
	}
	stale := 0
	for _, file := range files {
		actual, err := readText(filepath.Join(root, file.rel))
		if err != nil {
			return report(stderr, err)
		}
		if !generation.Drift(actual, file.text) {
			continue
		}
		stale++
		fmt.Fprintf(stdout, "%s: generated region differs from %s\n", file.rel, generation.SourcePath)
		fmt.Fprintf(stdout, "%s\n", generation.FirstDifference(actual, file.text))
	}
	if stale == 0 {
		fmt.Fprintln(stdout, "mise-versions: up to date")
		return 0
	}
	fmt.Fprintf(stderr, "\nmise-versions: %d generated file(s) drifted from %s. Run `just mise-versions-sync`.\n", stale, generation.SourcePath)
	return 1
}

func sync(root string, dry bool, stdout, stderr io.Writer) int {
	files, err := rendered(root)
	if err != nil {
		return report(stderr, err)
	}
	written := 0
	for _, file := range files {
		path := filepath.Join(root, file.rel)
		actual, err := readText(path)
		if err != nil {
			return report(stderr, err)
		}
		if !generation.Drift(actual, file.text) {
			continue
		}
		if dry {
			fmt.Fprintf(stdout, "would write %s\n", file.rel)
			written++
			continue
		}
		// newline handling: the bytes we render are already LF, and O_WRONLY
		// without translation keeps them LF on every host.
		if err := os.WriteFile(path, []byte(file.text), 0o644); err != nil { //nolint:gosec // tracked repo files
			return report(stderr, err)
		}
		fmt.Fprintf(stdout, "wrote %s\n", file.rel)
		written++
	}
	if written == 0 {
		fmt.Fprintln(stdout, "mise-versions: up to date")
		return 0
	}
	if !dry {
		fmt.Fprintf(stdout, "%d file(s) written\n", written)
	}
	return 0
}

func report(stderr io.Writer, err error) int {
	var problems generation.Problems
	if errors.As(err, &problems) {
		for _, problem := range problems.Items {
			fmt.Fprintf(stderr, "mise-versions: %s\n", problem)
		}
		return 1
	}
	fmt.Fprintf(stderr, "mise-versions: %v\n", err)
	return 1
}

// defaultRoot resolves the checkout from this source file, the same rule the
// Python implementation used (its script's parent). The working directory must
// not matter: `just lint` and `just check` run from the repo root, but a caller
// may be anywhere.
func defaultRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("cannot locate this source file to find the checkout")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..")), nil
}

func run(args []string, stdout, stderr io.Writer) int {
	command := ""
	dry := false
	root := ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--help" || args[i] == "-h":
			fmt.Fprintln(stdout, miseUsage)
			return 0
		case args[i] == "--dry-run":
			dry = true
		case args[i] == "sync" || args[i] == "check":
			if command != "" {
				return usage(stderr, fmt.Sprintf("unexpected argument %q", args[i]))
			}
			command = args[i]
		case args[i] == "--root":
			if i+1 >= len(args) || args[i+1] == "" {
				return usage(stderr, "--root needs a directory")
			}
			root = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--root="):
			root = strings.TrimPrefix(args[i], "--root=")
			if root == "" {
				return usage(stderr, "--root needs a directory")
			}
		default:
			return usage(stderr, fmt.Sprintf("unexpected argument %q", args[i]))
		}
	}
	if dry && command != "sync" {
		return usage(stderr, "--dry-run requires sync")
	}
	if command == "" {
		return usage(stderr, "expected `sync` or `check`")
	}
	if root == "" {
		resolved, err := defaultRoot()
		if err != nil {
			return report(stderr, err)
		}
		root = resolved
	}
	if command == "sync" {
		return sync(root, dry, stdout, stderr)
	}
	return check(root, stdout, stderr)
}

const miseUsage = "usage: mise-versions check [--root DIR] | sync [--root DIR] [--dry-run]\ncheck is read-only; sync --dry-run lists files without writing."

func usage(stderr io.Writer, message string) int {
	fmt.Fprintf(stderr, "mise-versions: %s\n%s\n", message, miseUsage)
	return 2
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
