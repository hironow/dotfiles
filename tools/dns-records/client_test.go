package main

import (
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/dns-records/internal/dnsreport"
	"golang.org/x/net/dns/dnsmessage"
)

// serve answers on one loopback port over UDP and TCP. respond gets the query,
// the network, and the number of queries before this one; it returns the
// packets to send.
func serve(t *testing.T, respond func(query dnsmessage.Message, network string, before int) []dnsmessage.Message) string {
	t.Helper()
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp", tcp.Addr().String())
	if err != nil {
		t.Skipf("the UDP port is taken: %v", err)
	}
	t.Cleanup(func() { _, _ = tcp.Close(), udp.Close() })
	reply := func(raw []byte, network string, before int, send func([]byte)) {
		var query dnsmessage.Message
		if err := query.Unpack(raw); err != nil {
			return
		}
		for _, m := range respond(query, network, before) {
			if packed, err := m.Pack(); err == nil {
				send(packed)
			}
		}
	}
	go func() {
		buffer := make([]byte, 4096)
		for before := 0; ; before++ {
			n, from, err := udp.ReadFrom(buffer)
			if err != nil {
				return
			}
			reply(buffer[:n], "udp", before, func(b []byte) { _, _ = udp.WriteTo(b, from) })
		}
	}()
	go func() {
		for before := 0; ; before++ {
			conn, err := tcp.Accept()
			if err != nil {
				return
			}
			var size uint16
			if binary.Read(conn, binary.BigEndian, &size) == nil {
				raw := make([]byte, size)
				if _, err := io.ReadFull(conn, raw); err == nil {
					reply(raw, "tcp", before, func(b []byte) {
						_ = binary.Write(conn, binary.BigEndian, uint16(len(b)))
						_, _ = conn.Write(b)
					})
				}
			}
			_ = conn.Close()
		}
	}()
	return tcp.Addr().String()
}

func with(query dnsmessage.Message, text string) dnsmessage.Message {
	query.Response = true
	query.Answers = []dnsmessage.Resource{{
		Header: dnsmessage.ResourceHeader{Name: query.Questions[0].Name, Class: dnsmessage.ClassINET, TTL: 60},
		Body:   &dnsmessage.TXTResource{TXT: []string{text}},
	}}
	return query
}

func ask(timeout time.Duration, servers ...string) string {
	answer := client{servers, timeout}.Ask(dnsreport.Question{Name: "example.com", Type: "TXT"})
	if answer.Failure != "" {
		return "failure: " + answer.Failure
	}
	var values []string
	for _, r := range answer.Records {
		values = append(values, r.Value)
	}
	return strings.Join(values, ",")
}

func TestAskOverUDP(t *testing.T) {
	server := serve(t, func(q dnsmessage.Message, network string, _ int) []dnsmessage.Message {
		foreign := with(q, "foreign")
		foreign.ID++
		return []dnsmessage.Message{foreign, with(q, network)}
	})
	if got := ask(5*time.Second, server); got != `"udp"` {
		t.Errorf("got %s", got)
	}
}

func TestAskAgainOverTCPWhenTruncated(t *testing.T) {
	server := serve(t, func(q dnsmessage.Message, network string, _ int) []dnsmessage.Message {
		m := with(q, network+strings.Repeat("x", 200))
		m.Truncated = network == "udp"
		return []dnsmessage.Message{m}
	})
	if got := ask(5*time.Second, server); !strings.HasPrefix(got, `"tcpx`) {
		t.Errorf("got %s", got)
	}
	cut := serve(t, func(q dnsmessage.Message, network string, _ int) []dnsmessage.Message {
		m := with(q, network)
		m.Truncated = true
		return []dnsmessage.Message{m}
	})
	if got := ask(5*time.Second, cut); !strings.Contains(got, "failure: the server cut the reply off") {
		t.Errorf("got %s", got)
	}
}

func TestAskTriesAgain(t *testing.T) {
	lossy := serve(t, func(q dnsmessage.Message, _ string, before int) []dnsmessage.Message {
		if before == 0 {
			return nil
		}
		return []dnsmessage.Message{with(q, "second")}
	})
	if got := ask(300*time.Millisecond, lossy); got != `"second"` {
		t.Errorf("after a lost packet: %s", got)
	}
	silent := serve(t, func(dnsmessage.Message, string, int) []dnsmessage.Message { return nil })
	other := serve(t, func(q dnsmessage.Message, _ string, _ int) []dnsmessage.Message {
		return []dnsmessage.Message{with(q, "other")}
	})
	if got := ask(300*time.Millisecond, silent, other); got != `"other"` {
		t.Errorf("with a silent first server: %s", got)
	}
	if got := ask(100*time.Millisecond, silent); !strings.HasPrefix(got, "failure: ") {
		t.Errorf("a silent server gave %s", got)
	}
}

func TestAskRefusesABadName(t *testing.T) {
	if got := (client{[]string{"127.0.0.1:1"}, time.Second}).Ask(dnsreport.Question{Name: "a..b", Type: "A"}); got.Failure == "" {
		t.Errorf("got %+v", got)
	}
}
