package rules

import (
	"regexp"
	"strings"
)

type uiEndpoint struct{ manifest, service, target string }

// Eligibility is explicit: a published TCP port need not speak HTTP.
func newComposeUIs() map[string]uiEndpoint {
	return map[string]uiEndpoint{
		"firebase": {emuCompose, "firebase-emulator", "4000"}, "neo4j": {emuCompose, "neo4j", "7474"},
		"a2a-inspector": {emuCompose, "a2a-inspector", "8080"}, "mlflow": {emuCompose, "mlflow", "5000"},
		"qdrant": {emuCompose, "qdrant", "6333"}, "elasticsearch": {emuCompose, "elasticsearch", "9200"},
		"grafana": {telCompose, "lgtm", "3000"}, "tempo": {telCompose, "lgtm", "3200"},
		"prometheus": {telCompose, "lgtm", "9090"}, "pyroscope": {telCompose, "lgtm", "4040"},
	}
}

func endpointPorts(in Inputs, endpoint uiEndpoint) []string {
	uiPortMapping := regexp.MustCompile(`^127\.0\.0\.1:(?:\$\{[A-Z_][A-Z_0-9]*:-([0-9]+)\}|([0-9]+)):([0-9]+)(?:/tcp)?$`)

	m, _ := in[endpoint.manifest].(map[string]any)
	services, _ := m["services"].(map[string]any)
	service, _ := services[endpoint.service].(map[string]any)
	ports, _ := service["ports"].([]any)
	var published []string
	for _, port := range ports {
		s, _ := port.(string)
		p := uiPortMapping.FindStringSubmatch(s)
		if p != nil && p[3] == endpoint.target {
			published = append(published, p[1]+p[2])
		}
	}
	return published
}

func composeAliases() Rule {
	composeUIs := newComposeUIs()

	aliasCommand := newAliasCommand()

	serviceDefault := newServiceDefault()

	const id = "compose-portless-http-aliases"
	return Rule{ID: id, Why: "alias registrations name a declared HTTP endpoint at its published default host port", Inputs: []Input{{Path: emuCompose, Format: YAML}, {Path: telCompose, Format: YAML}, {Path: justfilePath, Format: Text}, {Path: portlessGuide, Format: Text}}, check: func(in Inputs) []Finding {
		r := &report{rule: id, path: portlessGuide}
		guide, _ := in[portlessGuide].(string)
		just, _ := in[justfilePath].(string)
		emulate := map[string]bool{}
		if s := serviceDefault.FindStringSubmatch(just); s != nil {
			for _, name := range strings.Split(s[1], ",") {
				emulate[name] = true
			}
		}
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
			if !strings.HasPrefix(strings.TrimSpace(code), "portless alias ") {
				continue
			}
			a := aliasCommand.FindStringSubmatch(strings.TrimSpace(code))
			if a == nil {
				r.add("invalid portless registration: %s", code)
				continue
			}
			ep, ok := composeUIs[a[1]]
			if !ok {
				if !emulate[a[1]] {
					r.add("not a declared HTTP alias: %s", a[1])
				}
				continue
			}
			ports := endpointPorts(in, ep)
			if seen[a[1]] || len(ports) != 1 || ports[0] != a[2] || emulate[a[1]] {
				r.add("alias %s must uniquely match published %s:%s", a[1], ep.service, ep.target)
			}
			seen[a[1]] = true
		}
		for name := range composeUIs {
			if !seen[name] {
				r.add("missing Compose alias %s", name)
			}
		}
		return r.out
	}}
}
