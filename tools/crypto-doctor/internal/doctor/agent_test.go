package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// ed25519Fingerprint is what `ssh-keygen -lf` prints for ed25519Pub.
const ed25519Fingerprint = "SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU"

func agentMachine(list string, err error) *fake.Inspector {
	return &fake.Inspector{
		OS: "linux", HomeDir: "/home/u",
		Files:   map[string]string{"/home/u/.ssh/id_ed25519.pub": ed25519Pub},
		Cmds:    map[host.Cmd]string{host.SSHAgentList: list},
		CmdErrs: map[host.Cmd]error{host.SSHAgentList: err},
	}
}

// Where an agent key comes from (~/.ssh, a password manager, the OS keychain)
// is not known, so a new key does not clear it from the agent: INFO, not WARN.
func TestAnAgentKeyIsInfoAndSaysWhereToReplaceIt(t *testing.T) {
	fs := CollectAgent(context.Background(), agentMachine(rsaPub(t, 3072)+"\n", nil))
	f := find(fs, "crypto-ssh-agent", "(RSA 3072, signature)")
	if f == nil || f.Level != "INFO" {
		t.Fatalf("an RSA key in the agent is not INFO with its size: %+v", fs)
	}
	for _, want := range []string{"SHA256:", "password manager", "ed25519"} {
		if !strings.Contains(f.Detail, want) {
			t.Errorf("the agent line lacks %q: %s", want, f.Detail)
		}
	}
	if strings.Contains(f.Detail, "someone@example.com") {
		t.Errorf("the agent line prints the key's comment: %s", f.Detail)
	}
}

func TestAnAgentKeyIsNamedByItsOpenSSHFingerprint(t *testing.T) {
	m := agentMachine(ed25519Pub+"\n", nil)
	m.Files = nil // not in ~/.ssh
	if f := find(CollectAgent(context.Background(), m), "crypto-ssh-agent", "key "+ed25519Fingerprint+" ("); f == nil || f.Level != "INFO" {
		t.Errorf("the agent key is not named by the fingerprint ssh-keygen prints")
	}
}

func TestAnAgentKeyThatIsAlsoInTheSSHDirectoryIsNotReportedTwice(t *testing.T) {
	fs := CollectAgent(context.Background(), agentMachine(ed25519Pub+"\n", nil))
	if f := find(fs, "crypto-ssh-agent", "Ed25519"); f != nil {
		t.Errorf("a key in ~/.ssh is reported again from the agent: %+v", f)
	}
	if f := find(fs, "crypto-ssh-agent", "also in ~/.ssh"); f == nil || f.Level != "INFO" {
		t.Errorf("the agent's copies of ~/.ssh keys are not counted: %+v", fs)
	}
}

// ssh-add -L exits 2 when it reaches no agent and 1 when the agent lists no
// key (or refuses to: a locked agent). Neither proves there is no key.
func TestAnAgentThatDoesNotListIsNotAssessed(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{host.ErrNoAgent, "no ssh agent answered"},
		{host.ErrAgentEmpty, "listed no keys, or refused to list them"},
		{host.ErrNotFound, "ssh-add is not available"},
		{errors.New("ssh-add timed out"), "ssh-add -L failed (ssh-add timed out)"},
	}
	for _, c := range cases {
		fs := CollectAgent(context.Background(), agentMachine("", c.err))
		if len(fs) != 1 || fs[0].Level != "INFO" || !strings.Contains(fs[0].Detail, c.want) || !strings.Contains(fs[0].Detail, "not assessed") {
			t.Errorf("%v: want one INFO line with %q and not assessed: %+v", c.err, c.want, fs)
		}
	}
}

func TestAnAgentAnswerWithNoKeyItCanReadIsNotAssessed(t *testing.T) {
	fs := CollectAgent(context.Background(), agentMachine("garbage\n", nil))
	if len(fs) != 1 || fs[0].Level != "INFO" || !strings.Contains(fs[0].Detail, "not assessed") {
		t.Errorf("an answer with no key is not one INFO not assessed line: %+v", fs)
	}
}
