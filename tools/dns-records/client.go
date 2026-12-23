package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"slices"
	"time"

	"github.com/hironow/dotfiles/tools/dns-records/internal/dnsreport"
	"github.com/hironow/dotfiles/tools/dns-records/internal/wire"
)

// client asks DNS servers over the network.
type client struct {
	system  []string
	timeout time.Duration
}

// systemServers reads the resolvers that the machine is set up with. The
// standard library knows them on every system but hands them out only here, to
// the function that would connect.
func systemServers() ([]string, error) {
	var servers []string
	resolver := net.Resolver{PreferGo: true, Dial: func(_ context.Context, _, address string) (net.Conn, error) {
		if !slices.Contains(servers, address) {
			servers = append(servers, address)
		}
		return nil, errors.New("only the address is wanted")
	}}
	_, err := resolver.LookupNS(context.Background(), "example.com.")
	if len(servers) == 0 {
		return nil, fmt.Errorf("this machine names no DNS server: %w", err)
	}
	return servers, nil
}

// Ask sends one question to its server, or to the system's resolvers.
func (c client) Ask(q dnsreport.Question) dnsreport.Answer {
	servers := c.system
	if q.Server != "" {
		servers = []string{net.JoinHostPort(q.Server, "53")}
	}
	query, err := wire.Query(uint16(rand.N(1<<16)), q.Name, q.Type) //nolint:gosec // G404, G115: a number below 1<<16 that only tells replies apart.
	if err != nil {
		return dnsreport.Answer{Failure: err.Error()}
	}
	// UDP loses packets, so every server gets a second chance.
	for _, address := range slices.Concat(servers, servers) {
		var answer dnsreport.Answer
		if answer, err = c.exchange(address, query); err == nil {
			return answer
		}
	}
	return dnsreport.Answer{Failure: err.Error()}
}

func (c client) exchange(address string, query []byte) (dnsreport.Answer, error) {
	answer, truncated, err := c.overUDP(address, query)
	if err == nil && truncated {
		return c.overTCP(address, query)
	}
	return answer, err
}

func (c client) dial(network, address string) (net.Conn, error) {
	conn, err := net.DialTimeout(network, address, c.timeout)
	if err != nil {
		return nil, err
	}
	return conn, conn.SetDeadline(time.Now().Add(c.timeout))
}

func (c client) overUDP(address string, query []byte) (dnsreport.Answer, bool, error) {
	conn, err := c.dial("udp", address)
	if err != nil {
		return dnsreport.Answer{}, false, err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write(query); err != nil {
		return dnsreport.Answer{}, false, err
	}
	buffer := make([]byte, wire.MaxUDP)
	for {
		n, err := conn.Read(buffer)
		if err != nil {
			return dnsreport.Answer{}, false, err
		}
		answer, truncated, err := wire.Answer(query, buffer[:n])
		if errors.Is(err, wire.ErrForeign) {
			continue // a late or forged packet; the deadline ends the wait
		}
		return answer, truncated, err
	}
}

func (c client) overTCP(address string, query []byte) (dnsreport.Answer, error) {
	conn, err := c.dial("tcp", address)
	if err != nil {
		return dnsreport.Answer{}, err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(query))), query...)); err != nil { //nolint:gosec // G115: a query is below 512 bytes.
		return dnsreport.Answer{}, err
	}
	var size uint16
	if err := binary.Read(conn, binary.BigEndian, &size); err != nil {
		return dnsreport.Answer{}, err
	}
	reply := make([]byte, size)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return dnsreport.Answer{}, err
	}
	answer, truncated, err := wire.Answer(query, reply)
	if err == nil && truncated {
		err = errors.New("the server cut the reply off over TCP too")
	}
	return answer, err
}
