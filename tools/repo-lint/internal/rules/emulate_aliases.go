package rules

import (
	"regexp"
	"strconv"
	"strings"
)

const portlessGuide = "docs/portless-urls.md"

func newServiceDefault() *regexp.Regexp {
	return regexp.MustCompile(`(?m)^emu-api[ \t]+services=['"]([a-z0-9,-]+)['"]:[ \t]*$`)
}

func newAliasCommand() *regexp.Regexp {
	return regexp.MustCompile(`^portless\s+alias\s+([a-z0-9-]+)\s+([0-9]+)\s+--force\s*$`)
}

func emulateAliases() Rule {
	aliasCommand := newAliasCommand()

	serviceDefault := newServiceDefault()

	emulateBase := regexp.MustCompile(`(?m)^\s*bunx\s+emulate@\S+\s+[^\n]*--port\s+([0-9]+)(?:\s|$)`)
	const id = "emu-api-portless-aliases"
	return Rule{ID: id, Why: "each default emulate service listens at the base port plus its service position", Inputs: []Input{
		{Path: justfilePath, Format: Text}, {Path: portlessGuide, Format: Text},
	}, check: func(in Inputs) []Finding {
		r := &report{rule: id, path: portlessGuide}
		just, _ := in[justfilePath].(string)
		services := serviceDefault.FindStringSubmatch(just)
		var body strings.Builder
		if services != nil {
			_, tail, _ := strings.Cut(just, services[0]+"\n")
			for line := range strings.SplitSeq(tail, "\n") {
				if line != "" && line[0] != ' ' && line[0] != '\t' {
					break
				}
				body.WriteString(line)
				body.WriteByte('\n')
			}
		}
		base := emulateBase.FindStringSubmatch(body.String())
		if services == nil || base == nil {
			r.addAt(justfilePath, "cannot resolve the emu-api default services or port")
			return r.out
		}
		start, err := strconv.Atoi(base[1])
		list := strings.Split(services[1], ",")
		if err != nil || start < 1 || start > 65536-len(list) {
			r.addAt(justfilePath, "invalid emu-api port range")
			return r.out
		}
		expected := map[string]int{}
		for i, service := range list {
			if _, dup := expected[service]; dup || service == "" {
				r.addAt(justfilePath, "duplicate or empty default service %q", service)
			}
			expected[service] = start + i
		}
		guide, _ := in[portlessGuide].(string)
		seen := map[string]bool{}
		fenced := false
		for line := range strings.SplitSeq(guide, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "```") {
				fenced = line == "```sh" || line == "```bash"
				continue
			}
			if !fenced {
				continue
			}
			code, _, _ := strings.Cut(line, "#")
			m := aliasCommand.FindStringSubmatch(strings.TrimSpace(code))
			if m == nil {
				continue
			}
			port, err := strconv.Atoi(m[2])
			want, known := expected[m[1]]
			if known {
				if err != nil || port != want || seen[m[1]] {
					r.add("alias %s must register port %d exactly once", m[1], want)
				}
				seen[m[1]] = true
			} else if port >= start && port-start < len(list) {
				r.add("unexpected alias %s in default emulate port range", m[1])
			}
		}
		for _, service := range list {
			if !seen[service] {
				r.add("missing default alias %s", service)
			}
		}
		return r.out
	}}
}
