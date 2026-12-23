package dnsreport

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func a(value string) Record { return Record{Name: "example.com.", TTL: 300, Type: "A", Value: value} }

func records(rs ...Record) Answer { return Answer{Records: rs} }

func has(t *testing.T, report string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}
}

func hasNot(t *testing.T, report string, nots ...string) {
	t.Helper()
	for _, not := range nots {
		if strings.Contains(report, not) {
			t.Errorf("the report holds %q:\n%s", not, report)
		}
	}
}

func TestTTL(t *testing.T) {
	for seconds, want := range map[uint32]string{0: "0s", 59: "59s", 60: "1m", 3599: "59m", 3600: "1h", 86399: "23h", 86400: "1d", 172800: "2d"} {
		if got := ttl(seconds); got != want {
			t.Errorf("%d seconds: %q, want %q", seconds, got, want)
		}
	}
}

func TestLookup(t *testing.T) {
	got := Style{}.Lookup("example.com", []Answer{
		records(a("192.0.2.1")),
		{},
		{Failure: "timeout"},
		records(Record{Name: "example.com.", TTL: 3600, Type: "MX", Value: "10 mail.example.com."}),
	})
	has(t, got,
		"DNS Records for: example.com\n",
		"A     | example.com                    | 5m     | 192.0.2.1\n",
		"MX    | example.com                    | 1h     | 10 mail.example.com.\n",
		"CNAME | (応答なし: timeout)\n",
		"TTL はキャッシュ保持時間です。")
	hasNot(t, got, "AAAA  |", "\033[")
}

func TestStyle(t *testing.T) {
	got := Style{Color: true}.Lookup("example.com", []Answer{records(a("192.0.2.1"))})
	has(t, got, "\033[0;32mexample.com\033[0m", "\033[0;34mA    \033[0m | ")
}

func TestConsistency(t *testing.T) {
	one, two := records(a("192.0.2.1")), records(a("192.0.2.2"))
	for name, tc := range map[string]struct {
		answers []Answer
		want    consistency
	}{
		"all the same":                    {[]Answer{one, one, one}, synced},
		"no record anywhere":              {[]Answer{{}, {}}, synced},
		"the last one differs":            {[]Answer{one, one, two}, differing},
		"the first one has no record":     {[]Answer{{}, one, one}, differing},
		"another one has no record":       {[]Answer{one, {}, one}, differing},
		"the order of the values differs": {[]Answer{records(a("1"), a("2")), records(a("2"), a("1"))}, synced},
		"one value more":                  {[]Answer{records(a("1"), a("2")), records(a("1"))}, differing},
		"only the TTL differs":            {[]Answer{one, records(Record{Name: "example.com.", TTL: 1, Type: "A", Value: "192.0.2.1"})}, synced},
		"one gave no answer":              {[]Answer{one, {Failure: "timeout"}, one}, unknown},
		"the first gave no answer":        {[]Answer{{Failure: "timeout"}, one}, unknown},
		"a difference beats no answer":    {[]Answer{one, {Failure: "timeout"}, two}, differing},
	} {
		if got := compare(tc.answers); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestComparison(t *testing.T) {
	one, two := records(a("192.0.2.2"), a("192.0.2.1")), records(a("192.0.2.9"))
	for name, tc := range map[string]struct {
		answers []Answer
		want    string
	}{
		"same":      {[]Answer{one, one, one}, "OK: A records are consistent across all servers."},
		"different": {[]Answer{one, one, two}, "WARNING: A records differ between DNS servers!"},
		"no answer": {[]Answer{one, one, {Failure: "i/o timeout"}}, "UNKNOWN: a server gave no answer"},
	} {
		got := Style{}.Comparison("example.com", append(tc.answers, one))
		has(t, got, "DNS Comparison for: example.com\n", "  Google       (8.8.8.8): 192.0.2.1,192.0.2.2\n", tc.want, "Detailed Records (using system resolver)", "A     | example.com ")
		for _, other := range []string{"OK: A", "WARNING: A", "UNKNOWN: a"} {
			if !strings.HasPrefix(tc.want, other) && strings.Contains(got, other) {
				t.Errorf("%s: the report also says %q", name, other)
			}
		}
	}
	got := Style{}.Comparison("example.com", []Answer{one, {}, {Failure: "i/o timeout"}})
	has(t, got, "Cloudflare   (1.1.1.1): (no record)\n", "Quad9        (9.9.9.9): (応答なし: i/o timeout)\n")
}

func TestPropagation(t *testing.T) {
	one, two := records(a("192.0.2.1")), records(a("192.0.2.2"))
	same := []Answer{one, one, one, one}
	for name, tc := range map[string]struct {
		byType    [][]Answer
		has, lack []string
	}{
		"synced": {
			[][]Answer{same, same, same, same},
			[]string{"Status: SYNCED", "PROPAGATION COMPLETE", "伝播完了"},
			[]string{"Status: PROPAGATING", "IN PROGRESS", "Status: UNKNOWN"},
		},
		"one type differs": {
			[][]Answer{same, {one, one, one, two}, same, same},
			[]string{"Status: SYNCED", "Status: PROPAGATING", "PROPAGATION IN PROGRESS", "24時間待って"},
			[]string{"PROPAGATION COMPLETE", "伝播完了"},
		},
		"a server is silent": {
			[][]Answer{same, {one, {Failure: "refused"}, one, one}, same, same},
			[]string{"Status: UNKNOWN", "PROPAGATION UNKNOWN", "Cloudflare   (1.1.1.1): (応答なし: refused)"},
			[]string{"PROPAGATION COMPLETE", "IN PROGRESS", "伝播完了"},
		},
		"both": {
			[][]Answer{{one, {Failure: "refused"}, one, one}, {one, one, one, two}, same, same},
			[]string{"Status: UNKNOWN", "Status: PROPAGATING", "PROPAGATION IN PROGRESS"},
			[]string{"PROPAGATION COMPLETE", "PROPAGATION UNKNOWN"},
		},
	} {
		got := Style{}.Propagation("example.com", slices.Concat(tc.byType...))
		has(t, got, append(tc.has, "--- A Record ---", "--- NS Record ---", "DNS Propagation Check: example.com\n")...)
		for _, lack := range tc.lack {
			if strings.Contains(got, lack) {
				t.Errorf("%s: the report holds %q", name, lack)
			}
		}
	}
}

func TestNameservers(t *testing.T) {
	ns := func(value string) Record { return Record{Name: "example.com.", Type: "NS", Value: value} }
	servers, refusal := Style{}.Nameservers("example.com", "ns1.example.net", []Answer{records(a("192.0.2.53")), records(ns("b.example.net."), ns("a.example.net."))})
	if refusal != "" || !slices.Equal(servers, []string{"a.example.net.", "b.example.net."}) {
		t.Errorf("servers %q, refusal %q", servers, refusal)
	}
	const missing, noZone, open = "見つかりません", "ゾーンがまだ作成されていません", "確かめられません"
	for name, tc := range map[string]struct {
		address, zone Answer
		want, not     []string
	}{
		"an unknown server":    {Answer{}, Answer{}, []string{"ネームサーバー ns1.example.net が" + missing, "タイプミス"}, []string{noZone, open}},
		"no way to look it up": {Answer{Failure: "timeout"}, Answer{}, []string{"ネームサーバー ns1.example.net を" + open, "応答なし: timeout"}, []string{missing, noZone}},
		"no zone":              {records(a("192.0.2.53")), Answer{}, []string{"ns1.example.net に example.com のゾーンが" + missing, noZone, "just dns-lookup example.com"}, []string{open}},
		"a refused zone":       {records(a("192.0.2.53")), Answer{Failure: Refused}, []string{"example.com のゾーンが" + missing, noZone}, []string{open, "応答なし"}},
		"a silent server":      {records(a("192.0.2.53")), Answer{Failure: "timeout"}, []string{"ns1.example.net に example.com のゾーンがあるか" + open, "応答なし: timeout"}, []string{missing, noZone}},
	} {
		servers, refusal := Style{}.Nameservers("example.com", "ns1.example.net", []Answer{tc.address, tc.zone})
		if len(servers) != 0 {
			t.Errorf("%s: servers %q", name, servers)
		}
		has(t, refusal, tc.want...)
		hasNot(t, refusal, tc.not...)
	}
}

func TestMigration(t *testing.T) {
	one, two := records(a("192.0.2.1")), records(a("192.0.2.2"))
	servers := []string{"a.example.net.", "b.example.net."}
	row := func(live, a, b Answer) []Answer { return []Answer{live, a, b} }
	const (
		perfect  = "PERFECT: 移行準備完了"
		critical = "CRITICAL: レコード欠落を検出"
		warning  = "WARNING: 値の相違を検出"
		silent   = "UNKNOWN: 応答しないサーバーがあります"
		nothing  = "NOTHING TO COMPARE"
	)
	for name, tc := range map[string]struct {
		rows  [][]Answer
		line  string
		state string
		next  string
	}{
		"synced":                 {[][]Answer{row(one, one, one)}, "| SYNCED           | Match on all 2 servers\n", perfect, "移行を実行できます"},
		"synced, others empty":   {[][]Answer{row(Answer{}, one, one), row(one, one, one)}, "| SYNCED ", perfect, "移行を実行できます"},
		"missing on one":         {[][]Answer{row(one, one, Answer{})}, "| MISSING          | Missing on: b.example.net.\n", critical, "まだNSレコードを切り替えないでください"},
		"missing on both":        {[][]Answer{row(one, Answer{}, Answer{})}, "| Missing on: a.example.net. +others\n", critical, "まだNSレコードを切り替えないでください"},
		"values differ":          {[][]Answer{row(one, one, two)}, "| DIFF             | Values differ (IP change?)\n", warning, "値が異なる理由を確認"},
		"missing beats a diff":   {[][]Answer{row(one, two, Answer{})}, "| MISSING ", critical, "まだNSレコードを切り替えないでください"},
		"a diff in one row":      {[][]Answer{row(one, two, one), row(one, one, one)}, "| SYNCED ", warning, "値が異なる理由を確認"},
		"a silent target":        {[][]Answer{row(one, one, Answer{Failure: "timeout"})}, "| NO ANSWER        | b.example.net.: timeout\n", silent, "切り替えないでください"},
		"a silent live resolver": {[][]Answer{row(Answer{Failure: "servfail"}, one, one)}, "| NO ANSWER        | live: servfail\n", silent, "切り替えないでください"},
		"missing beats silence":  {[][]Answer{row(one, Answer{Failure: "timeout"}, Answer{})}, "| MISSING ", critical, "まだNSレコードを切り替えないでください"},
		"silence beats a diff":   {[][]Answer{row(one, two, Answer{Failure: "timeout"})}, "| NO ANSWER ", silent, "切り替えないでください"},
		"no live record at all":  {[][]Answer{row(Answer{}, one, one)}, "", nothing, "ドメイン名"},
	} {
		answers := slices.Concat(tc.rows...)
		answers = append(answers, make([]Answer, 5*3-len(answers))...)
		got := Style{}.Migration("example.com", "ns1.example.net", servers, answers)
		has(t, got, "Full Mesh DNS Migration Check: example.com\n", "Discovery Node: ns1.example.net\n", "Found 2 authoritative servers:\n    - a.example.net.\n", tc.line, tc.state, tc.next)
		for _, other := range []string{perfect, critical, warning, silent, nothing} {
			if other != tc.state && strings.Contains(got, other) {
				t.Errorf("%s: the report also says %q", name, other)
			}
		}
	}
}

func TestExcerpt(t *testing.T) {
	for in, want := range map[string]string{
		"192.0.2.1":             "192.0.2.1",
		strings.Repeat("x", 28): strings.Repeat("x", 28),
		strings.Repeat("x", 29): strings.Repeat("x", 28) + "...",
		strings.Repeat("あ", 29): strings.Repeat("あ", 28) + "...",
	} {
		if got := excerpt(in); got != want {
			t.Errorf("%q became %q", in, got)
		}
	}
}

func TestQuestions(t *testing.T) {
	const d = "example.com"
	lookup := []Question{{"", d, "A"}, {"", d, "AAAA"}, {"", d, "CNAME"}, {"", d, "MX"}, {"", d, "TXT"}, {"", d, "NS"}, {"", d, "SOA"}}
	if got := LookupQuestions(d); !slices.Equal(got, lookup) {
		t.Errorf("lookup: %q", got)
	}
	if got, want := ComparisonQuestions(d), append([]Question{{"8.8.8.8", d, "A"}, {"1.1.1.1", d, "A"}, {"9.9.9.9", d, "A"}}, lookup...); !slices.Equal(got, want) {
		t.Errorf("comparison: %q", got)
	}
	if got := PropagationQuestions(d); len(got) != 16 || got[2] != (Question{"208.67.222.222", d, "A"}) || got[4] != (Question{"8.8.8.8", d, "AAAA"}) || got[15] != (Question{"9.9.9.9", d, "NS"}) {
		t.Errorf("propagation: %q", got)
	}
	if got, want := ZoneQuestions(d, "ns1"), []Question{{"", "ns1", "A"}, {"ns1", d, "NS"}}; !slices.Equal(got, want) {
		t.Errorf("zone: %q", got)
	}
	if got := MigrationQuestions(d, []string{"a.", "b."}); len(got) != 15 || !slices.Equal(got[3:6], []Question{{"", d, "AAAA"}, {"a.", d, "AAAA"}, {"b.", d, "AAAA"}}) || got[12].Type != "TXT" {
		t.Errorf("migration: %q", got)
	}
}

func TestNames(t *testing.T) {
	for _, tc := range []struct {
		mode        string
		names, want []string
	}{
		{"lookup", []string{"example.com"}, []string{"example.com"}},
		{"compare", []string{"example.com"}, []string{"example.com"}},
		{"propagation", []string{"example.com"}, []string{"example.com"}},
		{"migration", []string{"example.com", "@ns1.example.net"}, []string{"example.com", "ns1.example.net"}},
	} {
		if got, err := Names(tc.mode, tc.names); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, %v", tc.mode, got, err)
		}
	}
	for _, tc := range []struct {
		mode  string
		names []string
	}{{"", nil}, {"dig", nil}, {"dig", []string{"example.com"}}, {"lookup", nil}, {"lookup", []string{"a", "b"}}, {"migration", []string{"a"}}} {
		if got, err := Names(tc.mode, tc.names); !errors.Is(err, ErrUsage) {
			t.Errorf("%s %q: %q, %v", tc.mode, tc.names, got, err)
		}
	}
	if got, err := Names("migration", []string{"example.com", "a b"}); err == nil || errors.Is(err, ErrUsage) {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestCheckDomain(t *testing.T) {
	label := strings.Repeat("a", 63)
	longest := strings.Join([]string{label, label, label, label[:61]}, ".")
	for _, ok := range []string{label + ".com", longest, longest + ".", "example.com", "example.com.", "_dmarc.example.com", "xn--wgv71a.jp", "localhost"} {
		if err := checkDomain(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", ".", "日本.jp", "-x.example.com", "@8.8.8.8", "a b.com", "a..b", "x" + strings.Repeat("a", 63) + ".com", longest + "a", "https://example.com/"} {
		if err := checkDomain(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}
