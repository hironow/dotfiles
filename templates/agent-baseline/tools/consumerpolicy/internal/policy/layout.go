// Package policy checks checkout layout and resolved dependency data without I/O.
package policy

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

func CheckLayout(out string) error {
	entry := false
	var images []string
	for rec := range strings.SplitSeq(out, "\x00") {
		if rec == "" {
			continue
		}
		header, p, ok := strings.Cut(rec, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || fields[2] != "0" {
			return errors.New("invalid or unmerged index entry")
		}
		if fields[0] == "160000" {
			continue
		}
		name := strings.ToLower(path.Base(p))
		switch {
		case strings.HasSuffix(name, ".yml"):
			return fmt.Errorf("use .yaml instead of .yml: %q", p)
		case name == "docker-compose.yaml", name == "compose.yaml" && p != "compose.yaml":
			return fmt.Errorf("expected compose.yaml at the root: %q", p)
		case p == "justfile":
			entry = fields[0] == "100644" || fields[0] == "100755"
		case strings.TrimPrefix(name, ".") == "justfile" || strings.HasSuffix(name, ".just") && p != "glossary/mod.just":
			return fmt.Errorf("unexpected just entry: %q", p)
		case name == "dockerfile" || strings.HasSuffix(name, ".dockerfile"):
			images = append(images, p)
		}
	}
	if !entry {
		return errors.New("missing regular root justfile")
	}
	for _, p := range images {
		if len(images) == 1 && p == "Dockerfile" {
			continue
		}
		if len(images) > 1 && path.Dir(p) == "docker" && strings.HasSuffix(path.Base(p), ".Dockerfile") && path.Base(p) != ".Dockerfile" {
			continue
		}
		return fmt.Errorf("invalid Dockerfile layout: %q", p)
	}
	return nil
}
