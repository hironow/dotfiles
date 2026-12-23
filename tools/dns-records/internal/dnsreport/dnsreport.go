// Package dnsreport judges DNS answers that were already fetched, and writes
// what a person reads.
package dnsreport

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Record is one answer, with its value written as dig writes it.
type Record struct {
	Name        string
	TTL         uint32
	Type, Value string
}

// Answer is what one server said about one type. Failure says why it gave no
// usable answer; without it, no record means that there is none.
type Answer struct {
	Records []Record
	Failure string
}

// Refused is the Failure of a server that answers, but not for this name. A
// nameserver says so about a zone that it does not hold.
const Refused = "Refused"

func (a Answer) values() []string {
	var out []string
	for _, r := range a.Records {
		out = append(out, r.Value)
	}
	slices.Sort(out)
	return out
}

// Question asks a server ("" is the system's resolver) for one type of record.
type Question struct{ Server, Name, Type string }

type server struct{ name, address string }

func comparedServers() []server {
	return []server{{"Google", "8.8.8.8"}, {"Cloudflare", "1.1.1.1"}, {"Quad9", "9.9.9.9"}}
}

func propagationServers() []server {
	return []server{{"Google", "8.8.8.8"}, {"Cloudflare", "1.1.1.1"}, {"OpenDNS", "208.67.222.222"}, {"Quad9", "9.9.9.9"}}
}

func lookupTypes() []string { return []string{"A", "AAAA", "CNAME", "MX", "TXT", "NS", "SOA"} }

func propagationTypes() []string { return []string{"A", "AAAA", "MX", "NS"} }

func migrationTypes() []string { return []string{"A", "AAAA", "CNAME", "MX", "TXT"} }

// LookupQuestions are the questions behind Lookup, which wants the answers in
// the same order. The other reports pair with their questions in the same way.
func LookupQuestions(domain string) []Question {
	var out []Question
	for _, kind := range lookupTypes() {
		out = append(out, Question{"", domain, kind})
	}
	return out
}

// ComparisonQuestions are the questions behind Comparison.
func ComparisonQuestions(domain string) []Question {
	var out []Question
	for _, s := range comparedServers() {
		out = append(out, Question{s.address, domain, "A"})
	}
	return append(out, LookupQuestions(domain)...)
}

// PropagationQuestions are the questions behind Propagation.
func PropagationQuestions(domain string) []Question {
	var out []Question
	for _, kind := range propagationTypes() {
		for _, s := range propagationServers() {
			out = append(out, Question{s.address, domain, kind})
		}
	}
	return out
}

// ZoneQuestions are the questions behind Nameservers.
func ZoneQuestions(domain, hint string) []Question {
	return []Question{{"", hint, "A"}, {hint, domain, "NS"}}
}

// MigrationQuestions are the questions behind Migration.
func MigrationQuestions(domain string, servers []string) []Question {
	var out []Question
	for _, kind := range migrationTypes() {
		out = append(out, Question{"", domain, kind})
		for _, s := range servers {
			out = append(out, Question{s, domain, kind})
		}
	}
	return out
}

// ErrUsage means that a mode or the number of its names is wrong.
var ErrUsage = errors.New("wrong mode or number of names")

// Names accepts a mode's names: one domain, and a nameserver for a migration,
// which may carry dig's "@".
func Names(mode string, names []string) ([]string, error) {
	want := map[string]int{"lookup": 1, "compare": 1, "propagation": 1, "migration": 2}[mode]
	if len(names) == 0 || len(names) != want {
		return nil, ErrUsage
	}
	var out []string
	for _, name := range names {
		name = strings.TrimPrefix(name, "@")
		if err := checkDomain(name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, nil
}

// checkDomain accepts a name that can be asked for as it is written.
func checkDomain(name string) error {
	name = strings.TrimSuffix(name, ".")
	if len(name) > 253 {
		return errors.New("the name is longer than 253 characters")
	}
	for label := range strings.SplitSeq(name, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || strings.Trim(strings.ToLower(label), "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return fmt.Errorf("%q is not a domain name (write an international name as xn--...)", name)
		}
	}
	return nil
}

// consistency grows with what it says about the whole: silence outranks
// agreement, and a difference outranks both.
type consistency int

const (
	synced consistency = iota
	unknown
	differing
)

// compare looks at the values only. A server without an answer leaves the
// question open, unless the others differ already.
func compare(answers []Answer) consistency {
	var first []string
	seen, silent := false, false
	for _, a := range answers {
		switch {
		case a.Failure != "":
			silent = true
		case !seen:
			first, seen = a.values(), true
		case !slices.Equal(a.values(), first):
			return differing
		}
	}
	if silent {
		return unknown
	}
	return synced
}

// Style turns the ANSI colors on.
type Style struct{ Color bool }

const (
	red    = "0;31"
	green  = "0;32"
	yellow = "1;33"
	blue   = "0;34"
	cyan   = "0;36"
	bold   = "1"
)

func (s Style) paint(color, text string) string {
	if !s.Color {
		return text
	}
	return "\033[" + color + "m" + text + "\033[0m"
}

func (s Style) banner(width int, titles ...string) string {
	rule := s.paint(bold, strings.Repeat("=", width)) + "\n"
	return rule + strings.Join(titles, "\n") + "\n" + rule
}

func (s Style) heading(title string) string {
	return s.paint(bold, title) + "\n" + strings.Repeat("─", 40) + "\n"
}

func silence(why string) string { return "(応答なし: " + why + ")" }

func ttl(seconds uint32) string {
	switch {
	case seconds >= 86400:
		return fmt.Sprintf("%dd", seconds/86400)
	case seconds >= 3600:
		return fmt.Sprintf("%dh", seconds/3600)
	case seconds >= 60:
		return fmt.Sprintf("%dm", seconds/60)
	}
	return fmt.Sprintf("%ds", seconds)
}

// Lookup shows every record of a domain.
func (s Style) Lookup(domain string, answers []Answer) string {
	return s.banner(40, " DNS Records for: "+s.paint(green, domain)) + "\n" + s.table(answers) + s.guide()
}

func (s Style) table(answers []Answer) string {
	var out strings.Builder
	out.WriteString(s.paint(cyan, "TYPE ") + fmt.Sprintf(" | %-30s | %-6s | %s\n", "NAME", "TTL", "VALUE") + strings.Repeat("-", 72) + "\n")
	for i, kind := range lookupTypes()[:len(answers)] {
		if why := answers[i].Failure; why != "" {
			out.WriteString(s.paint(blue, fmt.Sprintf("%-5s", kind)) + " | " + s.paint(yellow, silence(why)) + "\n")
		}
		for _, r := range answers[i].Records {
			out.WriteString(s.paint(blue, fmt.Sprintf("%-5s", r.Type)) + fmt.Sprintf(" | %-30s | %-6s | %s\n", strings.TrimSuffix(r.Name, "."), ttl(r.TTL), r.Value))
		}
	}
	return out.String() + "\n"
}

func (s Style) guide() string {
	var out strings.Builder
	out.WriteString(s.heading("📖 レコードの読み方"))
	for _, row := range [][2]string{
		{"A", "サーバーの IPv4 アドレス（Webサイトの場所）"},
		{"AAAA", "サーバーの IPv6 アドレス（新しい形式のIP）"},
		{"CNAME", "別名（このドメインは実は○○を指している）"},
		{"MX", "メールサーバー（メールの届け先）"},
		{"TXT", "テキスト情報（認証・検証用、SPFなど）"},
		{"NS", "ネームサーバー（このドメインを管理しているDNS）"},
		{"SOA", "権威情報（ゾーンの管理者情報）"},
	} {
		out.WriteString("  " + s.paint(blue, fmt.Sprintf("%-5s", row[0])) + " : " + row[1] + "\n")
	}
	return out.String() + "\n" + s.heading("📊 TTL（Time To Live）について") + `  TTL はキャッシュ保持時間です。
  - 短い (5m以下): 頻繁に変更される設定、または移行中
  - 中程度 (1h): 一般的な設定
  - 長い (6h以上): 安定した設定、変更予定なし

`
}

// servers lists what each server answered, one line for each.
func (s Style) servers(servers []server, answers []Answer) string {
	var lines []string
	for i, server := range servers[:len(answers)] {
		value := strings.Join(answers[i].values(), ",")
		switch {
		case answers[i].Failure != "":
			value = s.paint(yellow, silence(answers[i].Failure))
		case value == "":
			value = s.paint(cyan, "(no record)")
		}
		lines = append(lines, fmt.Sprintf("  %-12s (%s): %s\n", server.name, server.address, value))
	}
	return strings.Join(lines, "")
}

// Comparison sets the A records of three public resolvers side by side, above
// the system resolver's own answers.
func (s Style) Comparison(domain string, answers []Answer) string {
	public, system := answers[:len(comparedServers())], answers[len(comparedServers()):]
	var verdict string
	switch compare(public) {
	case differing:
		verdict = s.paint(yellow, "WARNING: A records differ between DNS servers!") + "\nThis may indicate DNS propagation in progress.\n"
	case unknown:
		verdict = s.paint(yellow, "UNKNOWN: a server gave no answer") + "\nThe servers that answered agree.\n"
	case synced:
		verdict = s.paint(green, "OK: A records are consistent across all servers.") + "\n"
	}
	return s.banner(40, " DNS Comparison for: "+s.paint(green, domain)) + "\n" +
		s.paint(bold, "A Record Comparison:") + "\n" + s.servers(comparedServers(), public) + "\n" + verdict + "\n" +
		s.banner(40, " Detailed Records (using system resolver)") + "\n" + s.table(system) +
		s.heading("💡 比較結果の見方") +
		"  " + s.paint(green, "OK") + " : 全サーバーで同じ値 → 正常に伝播済み\n" +
		"  " + s.paint(yellow, "WARNING") + " : 値が異なる → DNS変更が伝播中、または設定ミス\n" +
		"  " + s.paint(yellow, "UNKNOWN") + " : 応答しないサーバーがある → 接続を確認して再実行\n" + `
  値が異なる場合、数時間〜48時間待つと同期されます。
  それでも異なる場合は、DNS設定を確認してください。

` + s.guide()
}

// Propagation compares each type on four public resolvers.
func (s Style) Propagation(domain string, answers []Answer) string {
	var out strings.Builder
	out.WriteString(s.banner(62, " DNS Propagation Check: "+s.paint(cyan, domain)) + "\n")
	total := synced
	for i, kind := range propagationTypes() {
		width := len(propagationServers())
		row := answers[i*width : (i+1)*width]
		out.WriteString(s.paint(bold, "--- "+kind+" Record ---") + "\n" + s.servers(propagationServers(), row))
		state := compare(row)
		total = max(total, state)
		switch state {
		case differing:
			out.WriteString("  " + s.paint(yellow, "Status: PROPAGATING") + "\n\n")
		case unknown:
			out.WriteString("  " + s.paint(yellow, "Status: UNKNOWN") + "\n\n")
		case synced:
			out.WriteString("  " + s.paint(green, "Status: SYNCED") + "\n\n")
		}
	}
	summary, next := s.paint(green, "✅ PROPAGATION COMPLETE")+"\n   全てのレコードが世界中のDNSサーバーで同期されています。\n",
		"  ✓ 伝播完了！特に対応は不要です。\n  ✓ Webサイトやメールが正常に動作するか確認してください。\n"
	switch total {
	case differing:
		summary = s.paint(yellow, "⏳ PROPAGATION IN PROGRESS") + "\n   一部のレコードがDNSサーバー間で異なっています。\n   これは正常です。DNS変更の反映には最大48時間かかります。\n"
		next = "  1. 数時間〜24時間待ってから再度このコマンドを実行\n  2. 48時間経っても同期しない場合は、DNS設定を確認\n  3. TTLが長い場合は、キャッシュが切れるまで時間がかかります\n"
	case unknown:
		summary = s.paint(yellow, "❓ PROPAGATION UNKNOWN") + "\n   応答しないサーバーがあるので、同期したとは言えません。\n"
		next = "  1. ネットワークの接続を確認\n  2. 再度このコマンドを実行\n"
	case synced:
	}
	return out.String() + s.paint(bold, strings.Repeat("=", 62)) + "\n" + s.paint(bold, "📝 Summary:") + "\n" + summary + "\n" +
		s.heading("💡 この結果の意味") +
		"  " + s.paint(green, "SYNCED") + "     : 全サーバーで同じ値。問題なし。\n" +
		"  " + s.paint(yellow, "PROPAGATING") + ": まだ伝播中。数時間後に再確認してください。\n" +
		"  " + s.paint(yellow, "UNKNOWN") + "    : 応答しないサーバーがある。再確認してください。\n\n" +
		s.heading("📋 次にやること") + next + "\n"
}

// Nameservers are the servers that the new zone names, or the reason why the
// migration cannot be checked.
func (s Style) Nameservers(domain, hint string, answers []Answer) (servers []string, refusal string) {
	address, zone := answers[0], answers[1]
	switch {
	case address.Failure != "":
		return nil, s.unsettled("ネームサーバー "+hint+" を確かめられません", address.Failure)
	case len(address.Records) == 0:
		return nil, s.paint(red, "エラー: ネームサーバー "+hint+" が見つかりません") + "\n\n" +
			s.heading("📋 確認してください") + `  1. ネームサーバー名が正しいか確認（タイプミス、または架空のサーバー名の可能性）
  2. 移行先のDNSプロバイダの管理画面で、正しいNS名を確認

  例：
    - Google Cloud DNS: ns-cloud-XX.googledomains.com
    - AWS Route53: ns-XXX.awsdns-XX.org
    - Cloudflare: XXX.ns.cloudflare.com
`
	case zone.Failure != "" && zone.Failure != Refused:
		return nil, s.unsettled(hint+" に "+domain+" のゾーンがあるか確かめられません", zone.Failure)
	case len(zone.Records) == 0:
		return nil, s.paint(red, "エラー: "+hint+" に "+domain+" のゾーンが見つかりません") + `

  ネームサーバー自体は存在しますが、
  このドメインのDNSゾーンがまだ作成されていません。

` + s.heading("📋 このコマンドを使うタイミング") + "  【移行の流れ】\n    1. 移行先のDNSプロバイダで " + domain + ` のゾーンを作成
    2. 現在のDNSレコードを移行先にコピー
    3. このコマンドで確認 ← 今ここで使う
    4. 問題なければレジストラでNSを切り替え

` + s.heading("📊 現在の "+domain+" の状態を確認するには") + "  just dns-lookup " + domain + "\n  just dns-propagation " + domain + "\n"
	}
	return zone.values(), ""
}

// unsettled refuses because a question got no answer, which says nothing about
// what the answer would be.
func (s Style) unsettled(problem, why string) string {
	return s.paint(red, "エラー: "+problem) + "\n  " + silence(why) + "\n\n" +
		s.heading("📋 確認してください") + `  1. ネットワークが DNS（port 53）への通信を止めていないか確認
  2. 指定した名前が、DNS のネームサーバーか確認
  3. 再度このコマンドを実行
`
}

// migration grows with what it says about the whole move.
type migration int

const (
	uncompared migration = iota
	matching
	changed
	unanswered
	missing
)

func excerpt(value string) string {
	if runes := []rune(value); len(runes) > 28 {
		return string(runes[:28]) + "..."
	}
	return value
}

// judge finds the worst state of one type and names the servers behind it.
func judge(live Answer, targets []Answer, servers []string) (migration, string) {
	if live.Failure != "" {
		return unanswered, "live: " + live.Failure
	}
	if len(live.Records) == 0 {
		return uncompared, ""
	}
	state, detail := matching, fmt.Sprintf("Match on all %d servers", len(servers))
	var without []string
	for i, target := range targets {
		switch {
		case target.Failure != "":
			state, detail = unanswered, servers[i]+": "+target.Failure
		case len(target.Records) == 0:
			without = append(without, servers[i])
		case state == matching && !slices.Equal(target.values(), live.values()):
			state, detail = changed, "Values differ (IP change?)"
		}
	}
	switch len(without) {
	case 0:
		return state, detail
	case 1:
		return missing, "Missing on: " + without[0]
	}
	return missing, "Missing on: " + without[0] + " +others"
}

// Migration compares the live records with every new nameserver.
func (s Style) Migration(domain, hint string, servers []string, answers []Answer) string {
	var out strings.Builder
	out.WriteString(s.banner(62, " Full Mesh DNS Migration Check: "+s.paint(cyan, domain), "    Discovery Node: "+hint))
	out.WriteString("   Found " + strconv.Itoa(len(servers)) + " authoritative servers:\n    - " + strings.Join(servers, "\n    - ") + "\n")
	rule := strings.Repeat("-", 82) + "\n"
	const columns = "%-6s | %-31s | %s | %s\n"
	out.WriteString(rule + fmt.Sprintf(columns, "TYPE", "LIVE VALUE (Excerpt)", fmt.Sprintf("%-16s", "STATUS"), "TARGET CONSISTENCY") + rule)
	worst := uncompared
	for i, kind := range migrationTypes() {
		row := answers[i*(1+len(servers)):][:1+len(servers)]
		state, detail := judge(row[0], row[1:], servers)
		worst = max(worst, state)
		var name, color string
		switch state {
		case uncompared:
			continue
		case matching:
			name, color = "SYNCED", green
		case changed:
			name, color = "DIFF", yellow
		case unanswered:
			name, color = "NO ANSWER", yellow
		case missing:
			name, color = "MISSING", red
		}
		line := fmt.Sprintf(columns, kind, excerpt(strings.Join(row[0].values(), ",")), s.paint(color, fmt.Sprintf("%-16s", name)), s.paint(color, detail))
		out.WriteString(line)
	}
	summary, next := s.conclusion(domain, worst)
	return out.String() + rule + s.paint(bold, "📝 Summary:") + "\n" + summary + "\n" +
		s.heading("💡 ステータスの意味") +
		"  " + s.paint(green, "SYNCED") + "    : 現在のDNSと移行先が完全一致。問題なし。\n" +
		"  " + s.paint(yellow, "DIFF") + "      : 値が異なる。意図的な変更なら問題なし。\n" +
		"  " + s.paint(yellow, "NO ANSWER") + " : 応答がなく、判断できない。\n" +
		"  " + s.paint(red, "MISSING") + "   : 移行先にレコードがない。危険。追加が必要。\n\n" +
		s.heading("📋 次にやること") + next + "\n"
}

func (s Style) conclusion(domain string, worst migration) (summary, next string) {
	switch worst {
	case missing:
		return s.paint(red, "🚫 CRITICAL: レコード欠落を検出") + "\n   現在のDNSにあるレコードが、移行先に存在しません。\n",
			"  " + s.paint(red, "⚠️  まだNSレコードを切り替えないでください！") + `

  1. 移行先のDNS管理画面を開く
  2. 上記の MISSING レコードを追加する
  3. このコマンドを再実行して確認
  4. 全て SYNCED になったら NS を切り替え可能
`
	case unanswered:
		return s.paint(yellow, "❓ UNKNOWN: 応答しないサーバーがあります") + "\n   確認できないレコードがあるので、準備完了とは言えません。\n",
			"  確認できるまで、NSレコードを切り替えないでください。\n  接続を確認してから、このコマンドを再実行してください。\n"
	case changed:
		return s.paint(yellow, "⚠️  WARNING: 値の相違を検出") + "\n   レコードは存在しますが、値が異なります。\n", `  値が異なる理由を確認してください：

  ● サーバー移行（IPアドレス変更）の場合 → 問題なし、想定通り
  ● DNS管理のみ移行（IP同じ）の場合 → タイプミスの可能性あり

  確認できたら、レジストラでNSレコードを切り替えてOKです。
  切り替え後は just dns-propagation ` + domain + ` で伝播状況を監視してください。
`
	case matching:
		return s.paint(green, "✅ PERFECT: 移行準備完了") + "\n   全てのレコードが移行先と一致しています。\n", `  全てのレコードが一致しています。移行を実行できます。

  1. ドメインレジストラの管理画面を開く
  2. NSレコードを新しいネームサーバーに変更
  3. 変更後、以下のコマンドで伝播を監視：
     just dns-propagation ` + domain + "\n"
	case uncompared:
	}
	return s.paint(yellow, "❓ NOTHING TO COMPARE") + "\n   現在のDNSに、比べるレコードがありません。\n",
		"  ドメイン名が正しいか確認してください。\n"
}
