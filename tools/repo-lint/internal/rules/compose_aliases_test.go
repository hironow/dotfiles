package rules

import (
	"strings"
	"testing"
)

func TestComposeAliases(t *testing.T) {
	in := Inputs{justfilePath: "emu-api services='github':\n"}
	var lines strings.Builder
	lines.WriteString("```sh\nportless alias github 4100 --force\n")
	for name, ep := range newComposeUIs() {
		if in[ep.manifest] == nil {
			in[ep.manifest] = map[string]any{"services": map[string]any{}}
		}
		services := in[ep.manifest].(map[string]any)["services"].(map[string]any)
		if services[ep.service] == nil {
			services[ep.service] = map[string]any{"ports": []any{}}
		}
		svc := services[ep.service].(map[string]any)
		svc["ports"] = append(svc["ports"].([]any), "127.0.0.1:${HOST_PORT:-9000}:"+ep.target+"/tcp")
		lines.WriteString("portless alias " + name + " 9000 --force\n")
	}
	guide := lines.String() + "```\n"
	for _, tc := range []struct {
		name, guide string
		bad         bool
	}{{"published", guide, false}, {"target is not host", strings.Replace(guide, "mlflow 9000", "mlflow 5000", 1), true}, {"missing", strings.Replace(guide, "portless alias grafana", "# portless alias grafana", 1), true}, {"wire", strings.Replace(guide, "```sh\n", "```sh\nportless alias bolt 7687 --force\n", 1), true}, {"duplicate", strings.Replace(guide, "```sh\n", "```sh\nportless alias tempo 9000 --force\n", 1), true}, {"bash fence", strings.Replace(guide, "```sh\n", "```bash\n", 1), false}} {
		t.Run(tc.name, func(t *testing.T) {
			in[portlessGuide] = tc.guide
			if got := composeAliases().Check(in); (len(got) > 0) != tc.bad {
				t.Fatal(got)
			}
		})
	}
}
