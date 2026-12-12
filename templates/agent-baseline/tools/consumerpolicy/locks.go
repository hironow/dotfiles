package main

import (
	"agent-baseline/tools/consumerpolicy/internal/policy"
	"encoding/xml"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"regexp"
	"strings"
)

var oid = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

func lockFiles(root, rev string) (map[string]string, error) {
	if !oid.MatchString(rev) {
		return nil, errors.New("expected immutable commit ID")
	}
	raw, e := git(root, "ls-tree", "--full-tree", "-rz", rev+"^{commit}")
	if e != nil {
		return nil, e
	}
	out := map[string]string{}
	for r := range strings.SplitSeq(raw, "\x00") {
		h, p, ok := strings.Cut(r, "\t")
		if !ok || path.Base(p) != "uv.lock" {
			continue
		}
		f := strings.Fields(h)
		if len(f) != 3 || f[1] != "blob" || (f[0] != "100644" && f[0] != "100755") {
			return nil, fmt.Errorf("not a regular lock: %q", p)
		}
		out[p] = f[2]
	}
	return out, nil
}

// Project resolved edges (not prose mentioning a package) with their group and selectors.
const lockQuery = `{"lock":{"format":.version,"pkg":[(.package[]?, {"name":"@workspace", "dev-dependencies":.manifest.dependency-groups}) | {"name":.name,"version":.version,"source":(.source | to_json(0)),"markers":(.resolution-markers | to_json(0)),"edge":[(.dependencies[]? | {"name":.name,"kind":"runtime","spec":to_json(0)}), ((.optional-dependencies // {}) | to_entries | .[] | .key as $g | .value[] | {"name":.name,"kind":"extra","group":$g,"spec":to_json(0)}), ((.dev-dependencies // {}) | to_entries | .[] | .key as $g | .value[] | {"name":.name,"kind":"dev","group":$g,"spec":to_json(0)})]}]}}`

func readLock(root, blob string) (policy.Lock, error) {
	var l policy.Lock
	if blob == "" {
		return l, nil
	}
	raw, e := git(root, "cat-file", "blob", blob)
	if e != nil {
		return l, e
	}
	cmd := exec.Command("yq", "-p", "toml", "-o", "xml", lockQuery, "-")
	cmd.Stdin = strings.NewReader(raw)
	b, e := cmd.Output()
	if e != nil {
		return l, fmt.Errorf("decode TOML with mikefarah/yq v4: %w", e)
	}
	if e = xml.Unmarshal(b, &l); e != nil {
		return l, e
	}
	if l.Format != 1 {
		return l, errors.New("unknown uv.lock format")
	}
	return l, nil
}

func locks(root, base, head string) error {
	old, e := lockFiles(root, base)
	if e != nil {
		return e
	}
	next, e := lockFiles(root, head)
	if e != nil {
		return e
	}
	for p, blob := range next {
		l, e := readLock(root, blob)
		if e != nil {
			return fmt.Errorf("%q: %w", p, e)
		}
		plan, e := policy.PlanLock(l, old[p] == blob)
		if e != nil {
			return fmt.Errorf("%q: %w", p, e)
		}
		if !plan.NeedsBase() {
			continue
		}
		l, e = readLock(root, old[p])
		if e != nil {
			return e
		}
		if e := plan.Compare(l); e != nil {
			return fmt.Errorf("%q: %w", p, e)
		}
	}
	return nil
}
