// Package fake answers DNS questions from memory.
package fake

import "github.com/hironow/dotfiles/tools/dns-records/internal/dnsreport"

// Resolver holds the answers. A question without one has no record.
type Resolver map[dnsreport.Question]dnsreport.Answer

// Ask looks the question up.
func (r Resolver) Ask(q dnsreport.Question) dnsreport.Answer { return r[q] }
