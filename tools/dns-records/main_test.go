package main

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/dns-records/fake"
	"github.com/hironow/dotfiles/tools/dns-records/internal/dnsreport"
)

func answer(kind string, values ...string) dnsreport.Answer {
	var out dnsreport.Answer
	for _, v := range values {
		out.Records = append(out.Records, dnsreport.Record{Name: "example.com.", TTL: 60, Type: kind, Value: v})
	}
	return out
}

func zone() fake.Resolver {
	const domain = "example.com"
	ip := answer("A", "192.0.2.1")
	return fake.Resolver{
		{Server: "", Name: domain, Type: "A"}:                 ip,
		{Server: "", Name: domain, Type: "SOA"}:               answer("SOA", "ns. root. 1 2 3 4 5"),
		{Server: "8.8.8.8", Name: domain, Type: "A"}:          ip,
		{Server: "1.1.1.1", Name: domain, Type: "A"}:          ip,
		{Server: "9.9.9.9", Name: domain, Type: "A"}:          answer("A", "192.0.2.9"),
		{Server: "208.67.222.222", Name: domain, Type: "A"}:   ip,
		{Server: "", Name: "ns1.example.net", Type: "A"}:      answer("A", "192.0.2.53"),
		{Server: "ns1.example.net", Name: domain, Type: "NS"}: answer("NS", "ns2.example.net.", "ns1.example.net."),
		{Server: "ns1.example.net.", Name: domain, Type: "A"}: ip,
	}
}

func TestModes(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"lookup", "example.com"}, []string{"A     | example.com ", "SOA   | example.com ", "192.0.2.1"}},
		{[]string{"compare", "example.com"}, []string{"Quad9        (9.9.9.9): 192.0.2.9", "WARNING: A records differ", "SOA   | example.com "}},
		{[]string{"propagation", "example.com"}, []string{"OpenDNS      (208.67.222.222): 192.0.2.1", "PROPAGATION IN PROGRESS", "--- NS Record ---"}},
		{[]string{"migration", "example.com", "@ns1.example.net"}, []string{"Found 2 authoritative servers", "Missing on: ns2.example.net.\n", "CRITICAL"}},
	} {
		var stdout, stderr strings.Builder
		if code := run(tc.args, zone(), dnsreport.Style{}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Errorf("%q: exit %d, stderr %q", tc.args, code, stderr.String())
		}
		for _, want := range tc.want {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("%q: stdout lacks %q:\n%s", tc.args, want, stdout.String())
			}
		}
	}
}

func TestMigrationNeedsAZone(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := run([]string{"migration", "example.com", "ns9.example.net"}, zone(), dnsreport.Style{}, &stdout, &stderr); code != 1 {
		t.Errorf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), "ns9.example.net が見つかりません") || stdout.Len() != 0 {
		t.Errorf("stdout %q, stderr %q", stdout.String(), stderr.String())
	}
}

func TestWrongArguments(t *testing.T) {
	for _, args := range [][]string{{}, {"lookup"}, {"lookup", "example.com", "example.net"}, {"migration", "example.com"}, {"dig", "example.com"}, {"lookup", "a b"}, {"--nope"}} {
		var stdout, stderr strings.Builder
		if code := run(args, zone(), dnsreport.Style{}, &stdout, &stderr); code != 2 || stderr.Len() == 0 || stdout.Len() != 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, stdout.String(), stderr.String())
		}
	}
	var stdout, stderr strings.Builder
	if code := run([]string{"--help"}, zone(), dnsreport.Style{}, &stdout, &stderr); code != 0 {
		t.Errorf("help exits %d", code)
	}
}
