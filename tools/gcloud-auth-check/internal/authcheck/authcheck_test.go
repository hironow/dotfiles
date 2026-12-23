package authcheck

import (
	"slices"
	"strings"
	"testing"
)

const (
	login        = "Run: gcloud auth login"
	defaultLogin = "Run: gcloud auth application-default login"
)

// working has both logins, and nothing to say about them.
func working() State {
	var s State
	s.Info.Basic.Version = "500.0.0"
	s.Accounts = []Account{{Account: "old@example.com"}, {Account: "me@example.com", Status: "ACTIVE"}}
	s.Settings.Core.Account = "me@example.com"
	s.Settings.Core.Project = "a-project"
	s.UserToken, s.DefaultToken = true, true
	s.File = File{Path: "/adc.json", State: Parsed, Key: Key{Type: "authorized_user", QuotaProject: "a-project", RefreshToken: true}}
	s.Policies = []Policy{{Project: "a-project", Read: true}}
	return s
}

func TestWorkingLogins(t *testing.T) {
	lines, ok := working().Report()
	want := []string{
		"gcloud: 500.0.0",
		"User Login: OK (active: me@example.com)",
		"ADC: OK (application-default credentials available)",
		"--- ADC Details ---",
		"Source: Default ADC file",
		"Path: /adc.json",
		"Type: authorized_user",
		"Quota Project: a-project",
		"Core Project: a-project",
	}
	if !ok || !slices.Equal(lines, want) {
		t.Errorf("ok %v\n%s", ok, strings.Join(lines, "\n"))
	}
}

func TestEveryDetail(t *testing.T) {
	s := working()
	s.FromEnv = true
	s.Settings.Billing.QuotaProject = "b-quota"
	s.File.Key = Key{
		Type: "external_account", ClientEmail: "robot@p.iam.gserviceaccount.com", Project: "b-project",
		QuotaProject: "c-project", Audience: "//iam/pool", ImpersonationURL: "https://iam/impersonate",
	}
	lines, ok := s.Report()
	if !ok {
		t.Error("a complete external account is fine")
	}
	for _, want := range []string{
		"Source: ENV (GOOGLE_APPLICATION_CREDENTIALS)", "Service Account: robot@p.iam.gserviceaccount.com",
		"Project ID: b-project", "Quota Project: c-project", "Audience: //iam/pool",
		"Impersonation URL: https://iam/impersonate", "Billing Quota Project: b-quota",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("no %q in\n%s", want, strings.Join(lines, "\n"))
		}
	}
}

func section(lines []string, title string) []string {
	i := slices.Index(lines, "--- "+title+" ---")
	if i < 0 {
		return nil
	}
	rest := lines[i+1:]
	if end := slices.IndexFunc(rest, func(l string) bool { return strings.HasPrefix(l, "--- ") }); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

func TestWarnings(t *testing.T) {
	for name, tc := range map[string]struct {
		change     func(*State)
		line       string
		warnings   []string
		suggestion string
	}{
		"no active account": {
			func(s *State) { s.Accounts, s.UserToken = s.Accounts[:1], false },
			"User Login: NEEDS LOGIN (no active account). " + login,
			[]string{"No active gcloud account is set"},
			login,
		},
		"expired login": {
			func(s *State) { s.UserToken = false },
			"User Login: NEEDS LOGIN (token invalid/expired). " + login,
			[]string{"Active gcloud account token invalid/expired: me@example.com"},
			login,
		},
		"another account": {
			func(s *State) { s.Settings.Core.Account = "old@example.com" },
			"User Login: OK (active: me@example.com)",
			[]string{"gcloud config account (old@example.com) differs from active account (me@example.com)"},
			"Run: gcloud config set account me@example.com",
		},
		"no default login": {
			func(s *State) { s.DefaultToken, s.File = false, File{Path: "/adc.json"} },
			"Source: none (no ADC file detected)",
			[]string{"Application Default Credentials (ADC) not usable"},
			defaultLogin,
		},
		"expired default login": {
			func(s *State) { s.DefaultToken = false },
			"ADC: NEEDS LOGIN. " + defaultLogin,
			[]string{"Application Default Credentials (ADC) not usable"},
			defaultLogin,
		},
		"named file rejected": {
			func(s *State) {
				s.DefaultToken, s.FromEnv = false, true
				s.File.Key = Key{Type: "service_account", PrivateKey: true}
			},
			"ADC: NEEDS LOGIN. " + defaultLogin,
			[]string{"Application Default Credentials (ADC) not usable"},
			"Verify credentials file and permissions at /adc.json",
		},
		"named file missing": {
			func(s *State) { s.FromEnv, s.File = true, File{Path: "/gone.json"} },
			"Path: /gone.json",
			[]string{"GOOGLE_APPLICATION_CREDENTIALS points to a missing file: /gone.json"},
			"Fix path or unset GOOGLE_APPLICATION_CREDENTIALS",
		},
		"file unreadable": {
			func(s *State) { s.File = File{Path: "/adc.json", State: Unreadable} },
			"Source: Default ADC file",
			[]string{"ADC file is not readable: /adc.json"},
			"",
		},
		"file no JSON": {
			func(s *State) { s.File = File{Path: "/adc.json", State: Invalid} },
			"Path: /adc.json",
			[]string{"ADC file is not valid JSON or could not be parsed: /adc.json"},
			"",
		},
		"no refresh token": {
			func(s *State) { s.File.Key.RefreshToken = false },
			"Type: authorized_user",
			[]string{"Authorized user ADC missing refresh_token (re-auth likely required)"},
			defaultLogin,
		},
		"no private key": {
			func(s *State) { s.File.Key = Key{Type: "service_account"} },
			"Type: service_account",
			[]string{"Service account ADC missing private_key (invalid credentials file)"},
			"",
		},
		"no audience": {
			func(s *State) { s.File.Key = Key{Type: "external_account"} },
			"Type: external_account",
			[]string{"External account ADC missing audience"},
			"",
		},
		"no quota project": {
			func(s *State) { s.File.Key.QuotaProject = "" },
			"Type: authorized_user",
			[]string{"ADC type is authorized_user with no quota project configured"},
			"Run: gcloud auth application-default set-quota-project a-project",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := working()
			tc.change(&s)
			lines, ok := s.Report()
			if ok || !slices.Contains(lines, tc.line) {
				t.Errorf("ok %v, wanted %q in\n%s", ok, tc.line, strings.Join(lines, "\n"))
			}
			var warnings, suggestions []string
			for _, w := range tc.warnings {
				warnings = append(warnings, "- "+w)
			}
			if tc.suggestion != "" {
				suggestions = []string{"- " + tc.suggestion}
			}
			if got := section(lines, "Warnings"); !slices.Equal(got, warnings) {
				t.Errorf("warnings %q", got)
			}
			if got := section(lines, "Suggestions"); !slices.Equal(got, suggestions) {
				t.Errorf("suggestions %q", got)
			}
		})
	}
}

func TestNoProject(t *testing.T) {
	s := working()
	s.Settings.Core.Project, s.File.Key.QuotaProject = "", ""
	lines, ok := s.Report()
	want := []string{"- Set quota project: gcloud auth application-default set-quota-project <PROJECT>", "- Run: gcloud config set project <PROJECT>"}
	if got := section(lines, "Suggestions"); ok || !slices.Equal(got, want) {
		t.Errorf("ok %v, suggestions %q", ok, got)
	}

	s.Settings.Billing.QuotaProject = "b-quota"
	lines, _ = s.Report()
	if got := section(lines, "Warnings"); !slices.Equal(got, []string{"- gcloud core/project is not set"}) {
		t.Errorf("the configured quota project is enough: %q", got)
	}
}

func TestASuggestionIsGivenOnce(t *testing.T) {
	s := working()
	s.DefaultToken, s.File.Key.RefreshToken = false, false
	lines, _ := s.Report()
	if got := section(lines, "Suggestions"); !slices.Equal(got, []string{"- " + defaultLogin}) {
		t.Errorf("suggestions %q", got)
	}
	if got := section(lines, "Warnings"); len(got) != 2 {
		t.Errorf("warnings %q", got)
	}
}

// A notice says what is worth knowing. It is nothing to fix.
func TestNotices(t *testing.T) {
	for want, change := range map[string]func(*State){
		"ADC file permissions are broad (644); consider restricting to owner-only":                                        func(s *State) { s.File.Mode = 0o644 },
		"ADC file permissions are broad (602); consider restricting to owner-only":                                        func(s *State) { s.File.Mode = 0o602 },
		"GOOGLE_APPLICATION_CREDENTIALS points to authorized_user; typically service_account is preferred for automation": func(s *State) { s.FromEnv = true },
		"ADC quota project (b-project) differs from core/project (a-project)":                                             func(s *State) { s.File.Key.QuotaProject = "b-project" },
		"gcloud is configured to impersonate service account: robot@example.com (CLI may differ from library ADC)":        func(s *State) { s.Settings.Auth.Impersonate = "robot@example.com" },
		"the roles of user:me@example.com on project a-project could not be read":                                         func(s *State) { s.Policies[0].Read = false },
	} {
		s := working()
		change(&s)
		lines, ok := s.Report()
		if got := section(lines, "Notices"); !ok || !slices.Equal(got, []string{"- " + want}) {
			t.Errorf("ok %v, notices %q, want %q", ok, got, want)
		}
	}

	s := working()
	s.File.Mode = 0o640
	if lines, _ := s.Report(); section(lines, "Notices") != nil {
		t.Error("a file for the owner's group only is not broad")
	}
}

func TestPrincipal(t *testing.T) {
	for want, change := range map[string]func(*State){
		"user:me@example.com":                         func(*State) {},
		"user:old@example.com":                        func(s *State) { s.Settings.Core.Account = ""; s.Accounts = []Account{{"old@example.com", "ACTIVE"}} },
		"serviceAccount:r@p.iam.gserviceaccount.com":  func(s *State) { s.File.Key = Key{Type: "service_account", ClientEmail: "r@p.iam.gserviceaccount.com"} },
		"serviceAccount:ci@p.iam.gserviceaccount.com": func(s *State) { s.Settings.Core.Account = "ci@p.iam.gserviceaccount.com" },
		"": func(s *State) { s.Settings.Core.Account, s.Accounts = "", nil },
	} {
		s := working()
		change(&s)
		if got := s.Principal(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	s := working()
	s.File.Key.ClientEmail = "r@example.com"
	if got := s.Principal(); got != "user:me@example.com" {
		t.Errorf("only a service account key acts as its client_email: %q", got)
	}
}

func TestProjects(t *testing.T) {
	for _, tc := range []struct {
		core, quota, account string
		want                 []string
	}{
		{"a", "a", "me", []string{"a"}},
		{"a", "b", "me", []string{"a", "b"}},
		{"", "b", "me", []string{"b"}},
		{"a", "", "me", []string{"a"}},
		{"", "", "me", nil},
		{"a", "b", "", nil},
	} {
		var s State
		s.Settings.Core.Project, s.File.Key.QuotaProject, s.Settings.Core.Account = tc.core, tc.quota, tc.account
		if got := s.Projects(); !slices.Equal(got, tc.want) {
			t.Errorf("%+v: got %q", tc, got)
		}
	}
}

func TestPrivileges(t *testing.T) {
	s := working()
	me, other := []string{"user:me@example.com"}, []string{"user:you@example.com"}
	s.Policies = []Policy{
		{Project: "a-project", Read: true, Bindings: []Binding{
			{"roles/owner", me},
			{"roles/owner", me},
			{"roles/viewer", me},
			{"roles/billing.admin", other},
			{"roles/resourcemanager.projectIamAdmin", append(other, me...)},
		}},
		{Project: "b-project", Read: true, Bindings: []Binding{{"roles/iam.securityAdmin", me}, {"roles/iam.roleAdmin", me}, {"roles/billing.admin", me}}},
	}
	lines, ok := s.Report()
	want := []string{
		"Principal: user:me@example.com",
		"High-privilege role: roles/owner on project: a-project",
		"High-privilege role: roles/resourcemanager.projectIamAdmin on project: a-project",
		"High-privilege role: roles/iam.securityAdmin on project: b-project",
		"High-privilege role: roles/iam.roleAdmin on project: b-project",
		"High-privilege role: roles/billing.admin on project: b-project",
		"CAUTION: High-privilege role(s) detected. Perform operations carefully.",
	}
	if got := section(lines, "Privilege Check"); !ok || !slices.Equal(got, want) {
		t.Errorf("ok %v\n%s", ok, strings.Join(got, "\n"))
	}
}

// A secret is only looked for: the state must not carry its value.
func TestPresent(t *testing.T) {
	for in, want := range map[string]Present{`"1//secret"`: true, `""`: false, `null`: false} {
		got := !want
		if err := got.UnmarshalJSON([]byte(in)); err != nil || got != want {
			t.Errorf("%s: %v, %v", in, got, err)
		}
	}
}

// Nothing may prompt, and nothing may change a login.
func TestCommands(t *testing.T) {
	for _, args := range [][]string{InfoArgs(), SettingsArgs(), AccountsArgs(), UserTokenArgs("me"), DefaultTokenArgs(), PolicyArgs("p")} {
		if !slices.Contains(args, "--quiet") {
			t.Errorf("%q can prompt", args)
		}
	}
	if got := strings.Join(UserTokenArgs("me"), " "); got != "auth print-access-token --account me --quiet" {
		t.Error(got)
	}
	if got := strings.Join(PolicyArgs("p"), " "); got != "projects get-iam-policy p --quiet --format=json" {
		t.Error(got)
	}
}

func TestOneProjectAloneDiffersFromNothing(t *testing.T) {
	for _, change := range []func(*State){
		func(s *State) { s.Settings.Core.Project = "" },
		func(s *State) { s.File.Key.QuotaProject = "" },
	} {
		s := working()
		change(&s)
		if lines, _ := s.Report(); section(lines, "Notices") != nil {
			t.Errorf("notices %q", section(lines, "Notices"))
		}
	}
}
