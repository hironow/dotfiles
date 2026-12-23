// Command dns-records shows a domain's DNS records and checks a move to other
// nameservers. It asks the servers itself, so it needs no dig.
//
// Exit 0 means that the report was made, whatever it says, 1 that it could not
// be made, and 2 a wrong argument.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/hironow/dotfiles/tools/dns-records/internal/dnsreport"
)

const usage = `usage: dns-records MODE DOMAIN [NAMESERVER]

  lookup DOMAIN                 every record, from the system's resolver
  compare DOMAIN                the A records of three public resolvers, and lookup
  propagation DOMAIN            four record types on four public resolvers
  migration DOMAIN NAMESERVER   the live records against every new nameserver

NAMESERVER is one of the new zone's servers, such as ns-cloud-a1.googledomains.com.
`

type resolver interface {
	Ask(q dnsreport.Question) dnsreport.Answer
}

func main() {
	system, err := systemServers()
	if err != nil {
		fmt.Fprintf(os.Stderr, "dns-records: %v\n", err)
		os.Exit(1)
	}
	info, err := os.Stdout.Stat()
	terminal := err == nil && info.Mode()&os.ModeCharDevice != 0
	style := dnsreport.Style{Color: terminal && os.Getenv("NO_COLOR") == ""}
	os.Exit(run(os.Args[1:], client{system, 3 * time.Second}, style, os.Stdout, os.Stderr))
}

func run(args []string, dns resolver, style dnsreport.Style, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("dns-records", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	mode := flags.Arg(0)
	names, err := dnsreport.Names(mode, flags.Args()[min(1, flags.NArg()):])
	if errors.Is(err, dnsreport.ErrUsage) {
		flags.Usage()
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "dns-records: %v\n", err)
		return 2
	}

	switch domain := names[0]; mode {
	case "lookup":
		fmt.Fprint(stdout, style.Lookup(domain, askAll(dns, dnsreport.LookupQuestions(domain))))
	case "compare":
		fmt.Fprint(stdout, style.Comparison(domain, askAll(dns, dnsreport.ComparisonQuestions(domain))))
	case "propagation":
		fmt.Fprint(stdout, style.Propagation(domain, askAll(dns, dnsreport.PropagationQuestions(domain))))
	case "migration":
		hint := names[1]
		servers, refusal := style.Nameservers(domain, hint, askAll(dns, dnsreport.ZoneQuestions(domain, hint)))
		if refusal != "" {
			fmt.Fprint(stderr, refusal)
			return 1
		}
		fmt.Fprint(stdout, style.Migration(domain, hint, servers, askAll(dns, dnsreport.MigrationQuestions(domain, servers))))
	}
	return 0
}

// askAll waits for every answer. A silent server then costs one wait, not one
// for every question.
func askAll(dns resolver, questions []dnsreport.Question) []dnsreport.Answer {
	answers := make([]dnsreport.Answer, len(questions))
	var group sync.WaitGroup
	for i, q := range questions {
		group.Go(func() { answers[i] = dns.Ask(q) })
	}
	group.Wait()
	return answers
}
