package doctor

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
)

func TestConfigReaderAtIncludeDepthLimit(t *testing.T) {
	const file = "/fixture/config"
	m := &fake.Inspector{Files: map[string]string{file: "KexAlgorithms fixture"}}
	r := configReader{in: m, unread: map[int][]string{}}
	r.read(file, "/fixture", maxIncludeDepth)
	c := judgeLines(&r)
	if !c.hasGlobal || c.value != "fixture" || len(c.unread) != 0 {
		t.Fatalf("the last permitted include must still be assessed: %+v", c)
	}
}

func TestConfigReaderKeepsOnlySettings(t *testing.T) {
	const file = "/fixture/config"
	m := &fake.Inspector{Files: map[string]string{file: "\n# fixture note\nHost *\n"}}
	r := configReader{in: m, unread: map[int][]string{}}
	r.read(file, "/fixture", 0)
	if len(r.lines) != 1 || r.lines[0].key != "host" {
		t.Fatalf("want one setting, got %+v", r.lines)
	}
}

func TestSSHConfigWithoutHostExceptions(t *testing.T) {
	m := &fake.Inspector{HomeDir: "/fixture"}
	fs := sshConfigFindings(m, sshKex{defaults: []string{"mlkem768x25519-sha256"}})
	if len(fs) != 1 || fs[0].Level != "OK" {
		t.Fatalf("want just the global verdict: %+v", fs)
	}
}

func TestJudgeWithNoOfferedAlgorithms(t *testing.T) {
	k := sshKex{defaults: []string{"fixture"}}
	c := sshConfig{hasGlobal: true, value: "-fixture", from: "/fixture/config"}
	f := judge("fixture", c, k, "/fixture")
	if f.Level != "INFO" || !strings.Contains(f.Detail, "no post-quantum hybrid") {
		t.Fatalf("no algorithm remains to assess: %+v", f)
	}
}
