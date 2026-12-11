package rules

import (
	"strings"
	"testing"
)

func TestADRInventory(t *testing.T) {
	const row = "| 0103 | [merge](./0103-merge.md) | Accepted |\n"
	const queue = "| ADR-0103 | [other](adr/0099-other.md) | [0103](adr/0103-merge.md) |"
	for _, tc := range []struct {
		name, index, queue string
		extra              []string
		bad                bool
	}{
		{"valid with historical gaps", row, queue, nil, false},
		{"missing index row", "", queue, nil, true},
		{"duplicate row", row + row, queue, nil, true},
		{"queue row in pending and log", row, "## Quick reference (pending approval)\n" + queue + "\n## Decision log\n" + queue, nil, true},
		{"post-adoption ADR needs a queue row", row, "## Decision log\n", nil, true},
		{"wrong index ID", strings.Replace(row, "0103 |", "0102 |", 1), queue, nil, true},
		{"untracked target", strings.Replace(row, "merge.md", "old.md", 1), queue, nil, true},
		{"wrong queue source", row, strings.Replace(queue, "adr/0103-merge.md", "adr/0099-other.md", 1), nil, true},
		{"duplicate file ID", row, queue, []string{"docs/adr/0103-also.md"}, true},
		{"invalid filename", row, queue, []string{"docs/adr/no-number.md"}, true},
		{"queue row without a link", row, "| ADR-0103 | no link |", nil, true},
		{"adoption boundary ADR needs a queue row", "| 0051 | [first](./0051-first.md) | Accepted |", "", []string{"docs/adr/0051-first.md"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := Inputs{adrIndex: "## Index\n| # | Title |\n| --- | --- |\n" + tc.index + "\n## Elsewhere\n" + row, decisionQueue: tc.queue, adrFiles: append([]string{adrIndex, "docs/adr/0103-merge.md"}, tc.extra...)}
			if got := adrInventory().Check(in); (len(got) > 0) != tc.bad {
				t.Fatalf("unexpected findings: %v", got)
			}
		})
	}
}

func TestQueueAdoptionBoundary(t *testing.T) {
	legacy := "docs/adr/0050-before.md"
	pdr := "docs/pdr/0001-product.md"
	in := Inputs{adrIndex: "## Index\n| 0050 | [old](./0050-before.md) | Accepted |\n", adrFiles: []string{legacy}, "docs/pdr/*.md": []string{pdr}, decisionQueue: ""}
	if got := adrInventory().Check(in); len(got) != 1 || !strings.Contains(got[0].Message, "PDR-0001") {
		t.Fatalf("legacy ADR is optional; PDR is not: %v", got)
	}
	in[decisionQueue] = "| PDR-0001 | [source](pdr/0001-product.md) |"
	if got := adrInventory().Check(in); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestEmulateAliases(t *testing.T) {
	const just = "emu-api services='github,google':\n    bunx emulate@0.8.0 --service '{{ services }}' --port 4100 --seed foo\n"
	const good = "portless alias google 4101 --force\nportless alias github 4100 --force # UI\nportless alias grafana 3000 --force\n"
	for _, tc := range []struct {
		name, recipe, commands string
		bad                    bool
	}{
		{"valid regardless of documentation order", just, good, false},
		{"service order changed", strings.Replace(just, "github,google", "google,github", 1), good, true},
		{"base changed", strings.Replace(just, "4100", "4200", 1), good, true},
		{"alias absent", just, strings.Replace(good, "portless alias google", "# portless alias google", 1), true},
		{"duplicate registration", just, good + "portless alias github 4100 --force", true},
		{"extra in range", just, good + "portless alias stray 4100 --force", true},
		{"tab indented body", strings.Replace(just, "    bunx", "\tbunx", 1), good, false},
		{"body without a port line", "emu-api services='github,google':\n    echo hi\n", good, true},
		{"base port zero", strings.Replace(just, "4100", "0", 1), "portless alias github 0 --force\nportless alias google 1 --force\n", true},
		{"base port one is in range", strings.Replace(just, "4100", "1", 1), "portless alias github 1 --force\nportless alias google 2 --force\n", false},
		{"last valid base port", strings.Replace(just, "4100", "65534", 1), "portless alias github 65534 --force\nportless alias google 65535 --force\n", false},
		{"duplicate default service", strings.Replace(just, "github,google", "github,github", 1), "portless alias github 4101 --force\n", true},
		{"bash fence", just, "```bash\n" + good + "\n```", false},
		{"alias just past the shared range", just, good + "portless alias stray 4102 --force", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := emulateAliases().Check(Inputs{justfilePath: tc.recipe, portlessGuide: "```sh\n" + tc.commands + "\n```"}); (len(got) > 0) != tc.bad {
				t.Fatalf("unexpected findings: %v", got)
			}
		})
	}
}

func TestADRInventoryRequiresAQueueRowAtTheAdoptionBoundary(t *testing.T) {
	in := Inputs{
		adrIndex:        "## Index\n| 0051 | [first](./0051-first.md) | Accepted |\n",
		adrFiles:        []string{adrIndex, "docs/adr/0051-first.md"},
		"docs/pdr/*.md": []string{},
		decisionQueue:   "## Decision log\n",
	}
	if got := adrInventory().Check(in); len(got) != 1 || !strings.Contains(got[0].Message, "ADR-0051") {
		t.Fatalf("adoption boundary ADR: %v", got)
	}
}
