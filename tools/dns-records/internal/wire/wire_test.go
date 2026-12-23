package wire

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/dns-records/internal/dnsreport"
	"golang.org/x/net/dns/dnsmessage"
)

func name(s string) dnsmessage.Name { return dnsmessage.MustNewName(s) }

// reply packs a server's reply to query, changed by edit.
func reply(t *testing.T, query []byte, edit func(*dnsmessage.Message), answers ...dnsmessage.ResourceBody) []byte {
	t.Helper()
	var m dnsmessage.Message
	if err := m.Unpack(query); err != nil {
		t.Fatal(err)
	}
	m.Response = true
	for _, body := range answers {
		m.Answers = append(m.Answers, dnsmessage.Resource{
			Header: dnsmessage.ResourceHeader{Name: name("example.com."), Class: dnsmessage.ClassINET, TTL: 300},
			Body:   body,
		})
	}
	if edit != nil {
		edit(&m)
	}
	packed, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return packed
}

func query(t *testing.T, kind string) []byte {
	t.Helper()
	q, err := Query(7, "example.com", kind)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestQuery(t *testing.T) {
	for _, asked := range []string{"example.com", "example.com."} {
		q, err := Query(4711, asked, "MX")
		if err != nil {
			t.Fatal(err)
		}
		var m dnsmessage.Message
		if err := m.Unpack(q); err != nil {
			t.Fatal(err)
		}
		if m.ID != 4711 || !m.RecursionDesired || m.Response || len(m.Questions) != 1 {
			t.Fatalf("got %+v", m)
		}
		if got := m.Questions[0]; got.Name.String() != "example.com." || got.Type != dnsmessage.TypeMX || got.Class != dnsmessage.ClassINET {
			t.Errorf("question %+v", got)
		}
		if len(m.Additionals) != 1 || m.Additionals[0].Header.Type != dnsmessage.TypeOPT || m.Additionals[0].Header.Class != 1232 {
			t.Errorf("want EDNS with 1232 bytes, got %+v", m.Additionals)
		}
	}
	for asked, kind := range map[string]string{strings.Repeat("a", 300): "A", "example.com": "BOGUS", "a..b": "A"} {
		if _, err := Query(1, asked, kind); err == nil {
			t.Errorf("%s %s must be refused", asked, kind)
		}
	}
}

func TestAnswerValues(t *testing.T) {
	for kind, tc := range map[string]struct {
		body dnsmessage.ResourceBody
		want string
	}{
		"A":     {&dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}}, "192.0.2.1"},
		"AAAA":  {&dnsmessage.AAAAResource{AAAA: [16]byte{0x20, 0x01, 0x0d, 0xb8, 15: 1}}, "2001:db8::1"},
		"CNAME": {&dnsmessage.CNAMEResource{CNAME: name("www.example.net.")}, "www.example.net."},
		"MX":    {&dnsmessage.MXResource{Pref: 10, MX: name("mail.example.com.")}, "10 mail.example.com."},
		"NS":    {&dnsmessage.NSResource{NS: name("a.example.net.")}, "a.example.net."},
		"TXT":   {&dnsmessage.TXTResource{TXT: []string{`v=spf1 "x" \ -all`, "tab\there\x7f\xe3", " ~"}}, `"v=spf1 \"x\" \\ -all" "tab\009here\127\227" " ~"`},
		"SOA": {
			&dnsmessage.SOAResource{NS: name("ns.example.com."), MBox: name("root.example.com."), Serial: 1, Refresh: 2, Retry: 3, Expire: 4, MinTTL: 5},
			"ns.example.com. root.example.com. 1 2 3 4 5",
		},
	} {
		q := query(t, kind)
		got, truncated, err := Answer(q, reply(t, q, nil, tc.body))
		if err != nil || truncated || got.Failure != "" || len(got.Records) != 1 {
			t.Fatalf("%s: %+v, truncated %v, %v", kind, got, truncated, err)
		}
		if want := (dnsreport.Record{Name: "example.com.", TTL: 300, Type: kind, Value: tc.want}); got.Records[0] != want {
			t.Errorf("%s: got %+v, want %+v", kind, got.Records[0], want)
		}
	}
}

func TestAnswerKeepsAChainAndSkipsOtherTypes(t *testing.T) {
	q := query(t, "A")
	got, _, err := Answer(q, reply(t, q, nil,
		&dnsmessage.CNAMEResource{CNAME: name("www.example.net.")},
		&dnsmessage.SRVResource{Target: name("srv.example.net.")},
		&dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}},
		&dnsmessage.AResource{A: [4]byte{192, 0, 2, 2}}))
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	for _, r := range got.Records {
		values = append(values, r.Type+" "+r.Value)
	}
	if want := "CNAME www.example.net.|A 192.0.2.1|A 192.0.2.2"; strings.Join(values, "|") != want {
		t.Errorf("got %q", values)
	}
}

func TestAnswerCodes(t *testing.T) {
	for code, want := range map[dnsmessage.RCode]string{
		dnsmessage.RCodeSuccess:       "",
		dnsmessage.RCodeNameError:     "",
		dnsmessage.RCodeServerFailure: "ServerFailure",
		dnsmessage.RCodeRefused:       dnsreport.Refused,
	} {
		q := query(t, "A")
		got, truncated, err := Answer(q, reply(t, q, func(m *dnsmessage.Message) { m.RCode = code }))
		if err != nil || truncated || got.Failure != want || len(got.Records) != 0 {
			t.Errorf("%v: %+v, truncated %v, %v", code, got, truncated, err)
		}
	}
}

func TestAnswerIsTruncated(t *testing.T) {
	q := query(t, "TXT")
	if _, truncated, err := Answer(q, reply(t, q, func(m *dnsmessage.Message) { m.Truncated = true })); err != nil || !truncated {
		t.Errorf("truncated %v, %v", truncated, err)
	}
}

func TestAnswerRefusesAForeignMessage(t *testing.T) {
	q := query(t, "A")
	for why, edit := range map[string]func(*dnsmessage.Message){
		"another id":       func(m *dnsmessage.Message) { m.ID++ },
		"a query":          func(m *dnsmessage.Message) { m.Response = false },
		"another name":     func(m *dnsmessage.Message) { m.Questions[0].Name = name("example.net.") },
		"another type":     func(m *dnsmessage.Message) { m.Questions[0].Type = dnsmessage.TypeAAAA },
		"no question":      func(m *dnsmessage.Message) { m.Questions = nil },
		"another question": func(m *dnsmessage.Message) { m.Questions = append(m.Questions, m.Questions[0]) },
	} {
		if got, _, err := Answer(q, reply(t, q, edit, &dnsmessage.AResource{})); err == nil {
			t.Errorf("%s: accepted %+v", why, got)
		}
	}
	upper := reply(t, q, func(m *dnsmessage.Message) { m.Questions[0].Name = name("EXAMPLE.com.") }, &dnsmessage.AResource{})
	if _, _, err := Answer(q, upper); err != nil {
		t.Errorf("names are not case-sensitive: %v", err)
	}
	whole := reply(t, q, nil, &dnsmessage.AResource{})
	for _, broken := range [][]byte{nil, whole[:5], whole[:20], whole[:len(whole)-14]} {
		if got, _, err := Answer(q, broken); err == nil {
			t.Errorf("accepted %d of %d bytes: %+v", len(broken), len(whole), got)
		}
	}
}
