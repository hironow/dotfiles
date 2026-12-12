// Command scan-iteration compares Semgrep results for one committed change.
package main

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	json "github.com/goccy/go-json/v2"
)

type targets struct {
	Root     string   `json:"root"`
	Category string   `json:"category"`
	Files    []string `json:"files"`
}

type snapshot struct {
	Rules   map[string]string         `json:"rules"`
	Version string                    `json:"version"`
	Counts  map[string]map[string]int `json:"counts"`
}

type baseline struct {
	Context      targets          `json:"context"`
	Head         string           `json:"head"`
	Scan         snapshot         `json:"scan"`
	PrimaryCount int              `json:"primary_count"`
	Findings     []map[string]any `json:"primary_findings"`
}

func command(root, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

func (t targets) checkFiles(base string) (string, error) {
	git := func(args ...string) (string, error) {
		b, err := command(t.Root, "git", append([]string{"--literal-pathspecs"}, args...)...)
		return strings.TrimSuffix(string(b), "\n"), err
	}
	prefix, err := git("rev-parse", "--show-prefix")
	if err != nil {
		return "", err
	}
	if prefix != "" {
		return "", errors.New("run in the repository root")
	}
	if _, err = git(append([]string{"ls-files", "--error-unmatch", "--"}, t.Files...)...); err != nil {
		return "", err
	}
	status, err := git("status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return "", err
	}
	if status != "" {
		return "", errors.New("expected a clean tracked worktree")
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil || base == "" {
		return head, err
	}
	if _, err = git("merge-base", "--is-ancestor", "--", base, head); err != nil {
		return "", err
	}
	changed, err := git("diff", "--no-renames", "--name-only", "-z", base, head, "--")
	if err != nil {
		return "", err
	}
	for file := range strings.SplitSeq(changed, "\x00") {
		if file != "" && !slices.Contains(t.Files, file) {
			return "", fmt.Errorf("changed file outside the baseline: %s", file)
		}
	}
	return head, nil
}

func recordRules(dir string, rules map[string]string) error {
	n := len(rules)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (filepath.Ext(path) != ".yaml" && filepath.Ext(path) != ".yml") {
			return nil
		}
		b, err := root.ReadFile(filepath.FromSlash(path))
		if err != nil {
			return err
		}
		rules[filepath.Join(filepath.Base(dir), path)] = fmt.Sprintf("%x", sha256.Sum256(b))
		return nil
	})
	if err == nil && len(rules) == n {
		return fmt.Errorf("empty category: %s", dir)
	}
	return err
}

func (b *baseline) scan(rules string) error {
	entries, err := os.ReadDir(rules)
	if err != nil {
		return err
	}
	t := b.Context
	b.Scan.Rules = make(map[string]string)
	b.Scan.Counts = make(map[string]map[string]int)
	for _, entry := range entries {
		cat := entry.Name()
		if !entry.IsDir() || cat == "tests" {
			continue
		}
		dir := filepath.Join(rules, cat)
		if err := recordRules(dir, b.Scan.Rules); err != nil {
			return err
		}
		data, err := command(t.Root, "semgrep", append([]string{"scan", "--strict", "--metrics=off", "--json", "--config", dir, "--"}, t.Files...)...)
		if err != nil {
			return err
		}
		var report struct {
			Version string           `json:"version"`
			Errors  []any            `json:"errors"`
			Results []map[string]any `json:"results"`
			Paths   struct {
				Scanned []string `json:"scanned"`
			} `json:"paths"`
		}
		if err := json.Unmarshal(data, &report); err != nil {
			return err
		}
		if report.Version == "" || report.Errors == nil || len(report.Errors) != 0 || report.Results == nil || len(report.Paths.Scanned) != len(t.Files) {
			return fmt.Errorf("incomplete %s scan", cat)
		}
		if b.Scan.Version != "" && b.Scan.Version != report.Version {
			return errors.New("scanner version changed")
		}
		b.Scan.Version = report.Version
		counts := make(map[string]int)
		for _, file := range t.Files {
			if !slices.Contains(report.Paths.Scanned, file) {
				return fmt.Errorf("%s did not scan %s", cat, file)
			}
			counts[file] = 0
		}
		for _, finding := range report.Results {
			file, _ := finding["path"].(string)
			if _, ok := counts[file]; !ok {
				return fmt.Errorf("unexpected result path %q", file)
			}
			counts[file]++
			if cat == t.Category && file == t.Files[0] {
				b.Findings = append(b.Findings, finding)
			}
		}
		b.Scan.Counts[cat] = counts
	}
	if b.Scan.Counts[t.Category] == nil {
		return fmt.Errorf("unknown category: %s", t.Category)
	}
	b.PrimaryCount = len(b.Findings)
	return nil
}

func compare(old, now baseline) (map[string]any, error) {
	if !maps.Equal(old.Scan.Rules, now.Scan.Rules) || old.Scan.Version != now.Scan.Version {
		return nil, errors.New("rules or scanner version changed")
	}
	var regressions [][2]string
	for _, cat := range slices.Sorted(maps.Keys(now.Scan.Counts)) {
		for _, file := range now.Context.Files {
			prev, ok := old.Scan.Counts[cat][file]
			if !ok || prev < 0 {
				return nil, errors.New("invalid baseline counts")
			}
			if now.Scan.Counts[cat][file] > prev {
				regressions = append(regressions, [2]string{cat, file})
			}
		}
	}
	before := old.Scan.Counts[now.Context.Category][now.Context.Files[0]]
	decision := "assess-simplification"
	if len(regressions) > 0 {
		decision = "revert"
	} else if now.PrimaryCount < before {
		decision = "keep"
	}
	return map[string]any{"decision": decision, "before": before, "after": now.PrimaryCount, "regressions": regressions}, nil
}

func run() (any, error) {
	root := flag.String("root", "", "consumer repository root")
	rules := flag.String("rules", "", "rule directory relative to the consumer root or absolute")
	before := flag.String("before", "", "baseline to compare against")
	flag.Parse()
	if *root == "" || *rules == "" || flag.NArg() < 2 {
		return nil, errors.New("expected --root DIR --rules DIR [--before FILE] CATEGORY FILE [FILE...]")
	}
	dir, err := filepath.Abs(*root)
	if err != nil {
		return nil, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	resolve := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dir, p)
	}
	t := targets{Root: dir, Category: flag.Arg(0)}
	for _, arg := range flag.Args()[1:] {
		path, err := filepath.EvalSymlinks(resolve(arg))
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		file, err := filepath.Rel(dir, path)
		file = filepath.ToSlash(file)
		if err != nil || !filepath.IsLocal(file) || !info.Mode().IsRegular() || slices.Contains(t.Files, file) {
			return nil, fmt.Errorf("expected distinct repository files: %s", arg)
		}
		t.Files = append(t.Files, file)
	}
	var old baseline
	if *before != "" {
		data, err := os.ReadFile(resolve(*before))
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &old); err != nil {
			return nil, err
		}
		if old.Head == "" || strings.HasPrefix(old.Head, "-") || old.Context.Root != dir || old.Context.Category != t.Category || !slices.Equal(t.Files, old.Context.Files) {
			return nil, errors.New("scan targets differ from baseline")
		}
	}
	head, err := t.checkFiles(old.Head)
	if err != nil {
		return nil, err
	}
	now := baseline{Context: t, Head: head}
	if err := now.scan(resolve(*rules)); err != nil {
		return nil, err
	}
	if *before == "" {
		return now, nil
	}
	return compare(old, now)
}

func main() {
	result, err := run()
	if err == nil {
		err = json.MarshalWrite(os.Stdout, result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "scan unavailable:", err)
		os.Exit(1)
	}
}
