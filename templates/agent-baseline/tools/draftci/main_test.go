package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflows(t *testing.T) {
	const pr = "on: {pull_request: {types: [opened, ready_for_review]}, push: null}\n"
	const guarded = "  parent:\n    if: github.event_name != 'pull_request' || github.event.pull_request.draft == false\n    runs-on: ubuntu-latest\n    steps: [{run: echo ok}]\n"
	const child = "  child:\n    needs: parent\n    uses: ./reusable.yaml\n"
	for _, tc := range []struct{ name, trigger, jobs, issue string }{
		{"parent skips child", pr, guarded + child, ""},
		{"transitive", pr, guarded + child + "  leaf: {needs: [child], uses: ./leaf.yaml}\n", ""},
		{"always child", pr, guarded + strings.Replace(child, "    needs:", "    if: always()\n    needs:", 1), "child"},
		{"cancelled child", pr, guarded + strings.Replace(child, "    needs:", "    if: ${{ !cancelled() }}\n    needs:", 1), "child"},
		{"quoted status is inert", pr, guarded + strings.Replace(child, "    needs:", "    if: contains('always()', 'always')\n    needs:", 1), ""},
		{"failure child", pr, guarded + strings.Replace(child, "    needs:", "    if: failure()\n    needs:", 1), "child"},
		{"always with guard", pr, guarded + strings.Replace(child, "    needs:", "    if: ${{ always() && (github.event_name != 'pull_request' || github.event.pull_request.draft == false) }}\n    needs:", 1), ""},
		{"or bypass", pr, strings.Replace(guarded, "draft == false", "draft == false || always()", 1), "parent"},
		{"literal", pr, strings.Replace(guarded, "github.event_name != 'pull_request' || github.event.pull_request.draft == false", "contains('github.event.pull_request.draft == false', 'draft')", 1), "parent"},
		{"fork alone", pr, strings.Replace(guarded, "github.event.pull_request.draft == false", "github.event.pull_request.head.repo.fork == false", 1), "parent"},
		{"plain event", "on: pull_request\n", guarded, "ready_for_review"},
		{"array event", "on: [push, pull_request]\n", guarded, "ready_for_review"},
		{"push", "on: push\n", child, ""},
		{"callee", "on: workflow_call\n", child, ""},
		{"labeled codeql", "on: {pull_request: {types: [labeled]}}\n", "  codeql: {steps: [{uses: github/codeql-action/analyze@v4}]}\n", ""},
		{"labeled other", "on: {pull_request: {types: [labeled]}}\n", child, "ready_for_review"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "pipeline.yml")
			if err := os.WriteFile(p, []byte(tc.trigger+"jobs:\n"+tc.jobs), 0o600); err != nil {
				t.Fatal(err)
			}
			err := checkFile(p)
			if tc.issue == "" && err != nil || tc.issue != "" && (err == nil || !strings.Contains(err.Error(), tc.issue)) {
				t.Fatalf("got %v; expected %q", err, tc.issue)
			}
		})
	}
}
