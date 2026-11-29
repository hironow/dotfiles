package doctor

import (
	"context"
	"strings"
	"testing"
)

func TestRunStartsWithThePremiseAndEndsWithWhatIsNotCovered(t *testing.T) {
	fs := Run(context.Background(), machine(t), nil, Embedded().Checked)
	if len(fs) < 3 {
		t.Fatalf("too few findings: %+v", fs)
	}
	first := fs[0]
	if first.Name != "crypto-premise" || first.Level != "INFO" ||
		!strings.Contains(first.Detail, "ECC") || !strings.Contains(first.Detail, "quantum") ||
		!strings.Contains(first.Detail, "AES-256") {
		t.Errorf("the first line is not the premise about ECC, quantum and symmetric keys: %+v", first)
	}
	last := fs[len(fs)-1]
	if last.Name != "crypto-coverage" || last.Level != "INFO" || !strings.Contains(last.Detail, "not scanned") ||
		!strings.Contains(last.Detail, "Sigstore") || !strings.Contains(last.Detail, "Apple notarization") {
		t.Errorf("the last line does not say what was not scanned: %+v", last)
	}
}

func TestRunReportsEveryCollector(t *testing.T) {
	fs := Run(context.Background(), gpgMachine(), nil, Embedded().Checked)
	names := map[string]bool{}
	for _, f := range fs {
		names[f.Name] = true
	}
	for _, want := range []string{"crypto-ssh", "crypto-ssh-agent", "crypto-gpg-key", "crypto-gpg-other"} {
		if !names[want] && !names[want+"-kex"] {
			t.Errorf("no %s line in %+v", want, fs)
		}
	}
}

func TestReportExitCodes(t *testing.T) {
	cases := []struct {
		levels []string
		want   int
	}{
		{[]string{"OK", "INFO"}, 0},
		{[]string{"INFO", "WARN", "OK"}, 1},
		{[]string{"WARN", "ERR"}, 2},
	}
	for _, c := range cases {
		var fs []Finding
		for _, l := range c.levels {
			fs = append(fs, Finding{l, "crypto-x", "y"})
		}
		var b strings.Builder
		if got := Report(&b, fs); got != c.want {
			t.Errorf("%v = %d, want %d", c.levels, got, c.want)
		}
	}
}

func TestAFindingCannotForgeASecondLine(t *testing.T) {
	line := Finding{"INFO", "crypto-x", "a\nWARN crypto-forged - b"}.String()
	if strings.Contains(line, "\n") {
		t.Errorf("a newline in a detail forged a second line: %q", line)
	}
}
