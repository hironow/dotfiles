// Package wire writes a DNS query and reads the reply to it.
package wire

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/hironow/dotfiles/tools/dns-records/internal/dnsreport"
	"golang.org/x/net/dns/dnsmessage"
)

// MaxUDP is the largest reply over UDP that every path carries unbroken.
const MaxUDP = 1232

// ErrForeign means that a message is no reply to the query.
var ErrForeign = errors.New("the message does not answer the query")

// Query packs one recursive question.
func Query(id uint16, name, kind string) ([]byte, error) {
	types := map[string]dnsmessage.Type{
		"A": dnsmessage.TypeA, "AAAA": dnsmessage.TypeAAAA, "CNAME": dnsmessage.TypeCNAME, "MX": dnsmessage.TypeMX,
		"TXT": dnsmessage.TypeTXT, "NS": dnsmessage.TypeNS, "SOA": dnsmessage.TypeSOA,
	}
	asked, ok := types[kind]
	if !ok {
		return nil, fmt.Errorf("no record type %q", kind)
	}
	full, err := dnsmessage.NewName(strings.TrimSuffix(name, ".") + ".")
	if err != nil {
		return nil, err
	}
	var edns dnsmessage.ResourceHeader
	if err := edns.SetEDNS0(MaxUDP, dnsmessage.RCodeSuccess, false); err != nil {
		return nil, err
	}
	query := dnsmessage.Message{
		Header:      dnsmessage.Header{ID: id, RecursionDesired: true},
		Questions:   []dnsmessage.Question{{Name: full, Type: asked, Class: dnsmessage.ClassINET}},
		Additionals: []dnsmessage.Resource{{Header: edns, Body: &dnsmessage.OPTResource{}}},
	}
	return query.Pack()
}

// Answer reads the reply to query. It is truncated when it did not fit and has
// to be asked for again over TCP.
func Answer(query, reply []byte) (answer dnsreport.Answer, truncated bool, err error) {
	var sent dnsmessage.Message
	if err := sent.Unpack(query); err != nil {
		return dnsreport.Answer{}, false, err
	}
	var parser dnsmessage.Parser
	header, err := parser.Start(reply)
	if err != nil {
		return dnsreport.Answer{}, false, err
	}
	questions, err := parser.AllQuestions()
	if err != nil {
		return dnsreport.Answer{}, false, err
	}
	if header.ID != sent.ID || !header.Response || len(questions) != 1 || !same(questions[0], sent.Questions[0]) {
		return dnsreport.Answer{}, false, ErrForeign
	}
	if header.Truncated {
		return dnsreport.Answer{}, true, nil
	}
	if header.RCode != dnsmessage.RCodeSuccess && header.RCode != dnsmessage.RCodeNameError {
		return dnsreport.Answer{Failure: strings.TrimPrefix(header.RCode.String(), "RCode")}, false, nil
	}
	for {
		h, err := parser.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			return answer, false, nil
		}
		if err != nil {
			return dnsreport.Answer{}, false, err
		}
		value, err := read(&parser, h.Type)
		if err != nil {
			return dnsreport.Answer{}, false, err
		}
		if value != "" {
			answer.Records = append(answer.Records, dnsreport.Record{
				Name: h.Name.String(), TTL: h.TTL, Type: strings.TrimPrefix(h.Type.String(), "Type"), Value: value,
			})
		}
	}
}

func same(a, b dnsmessage.Question) bool {
	return strings.EqualFold(a.Name.String(), b.Name.String()) && a.Type == b.Type
}

// read takes one value from the parser, or "" for a type that no report shows.
func read(parser *dnsmessage.Parser, kind dnsmessage.Type) (string, error) {
	switch kind {
	case dnsmessage.TypeA:
		r, err := parser.AResource()
		return netip.AddrFrom4(r.A).String(), err
	case dnsmessage.TypeAAAA:
		r, err := parser.AAAAResource()
		return netip.AddrFrom16(r.AAAA).String(), err
	case dnsmessage.TypeCNAME:
		r, err := parser.CNAMEResource()
		return r.CNAME.String(), err
	case dnsmessage.TypeMX:
		r, err := parser.MXResource()
		return fmt.Sprintf("%d %s", r.Pref, r.MX), err
	case dnsmessage.TypeNS:
		r, err := parser.NSResource()
		return r.NS.String(), err
	case dnsmessage.TypeTXT:
		r, err := parser.TXTResource()
		return quoted(r.TXT), err
	case dnsmessage.TypeSOA:
		r, err := parser.SOAResource()
		return fmt.Sprintf("%s %s %d %d %d %d %d", r.NS, r.MBox, r.Serial, r.Refresh, r.Retry, r.Expire, r.MinTTL), err
	default:
		return "", parser.SkipAnswer()
	}
}

// quoted writes the strings of a TXT record as a zone file does, so no control
// character reaches the terminal.
func quoted(texts []string) string {
	var out strings.Builder
	for i, text := range texts {
		if i > 0 {
			out.WriteByte(' ')
		}
		out.WriteByte('"')
		for _, c := range []byte(text) {
			switch {
			case c == '"' || c == '\\':
				out.WriteString("\\" + string(c))
			case c < ' ' || c > '~':
				decimal := fmt.Sprintf("\\%03d", c)
				out.WriteString(decimal)
			default:
				out.WriteByte(c)
			}
		}
		out.WriteByte('"')
	}
	return out.String()
}
