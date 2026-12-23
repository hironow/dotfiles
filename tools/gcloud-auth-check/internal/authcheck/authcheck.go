// Package authcheck decides whether gcloud's two logins work, the one of the
// CLI and the one that libraries use (ADC), and what to run when they do not.
package authcheck

import (
	"fmt"
	"slices"
	"strings"
)

// The answers hold only what the check reads.
type (
	// Info is what gcloud says about itself.
	Info struct {
		Basic struct {
			Version string `json:"version"`
		} `json:"basic"`
		Config struct {
			Paths struct {
				GlobalConfigDir string `json:"global_config_dir"`
			} `json:"paths"`
		} `json:"config"`
	}
	// Settings are the values of the active gcloud configuration.
	Settings struct {
		Core struct {
			Account string `json:"account"`
			Project string `json:"project"`
		} `json:"core"`
		Billing struct {
			QuotaProject string `json:"quota_project"`
		} `json:"billing"`
		Auth struct {
			Impersonate string `json:"impersonate_service_account"`
		} `json:"auth"`
	}
	// Account is one login that gcloud holds.
	Account struct {
		Account string `json:"account"`
		Status  string `json:"status"`
	}
	// Key is the credentials file. Its secrets are only looked for.
	Key struct {
		Type             string  `json:"type"`
		ClientEmail      string  `json:"client_email"`
		Project          string  `json:"project_id"`
		QuotaProject     string  `json:"quota_project_id"`
		Audience         string  `json:"audience"`
		ImpersonationURL string  `json:"service_account_impersonation_url"`
		RefreshToken     Present `json:"refresh_token"`
		PrivateKey       Present `json:"private_key"`
	}
	// Policy is a project's IAM policy. Read is false when gcloud gave none.
	Policy struct {
		Project  string    `json:"-"`
		Read     bool      `json:"-"`
		Bindings []Binding `json:"bindings"`
	}
	// Binding gives a role to its members.
	Binding struct {
		Role    string   `json:"role"`
		Members []string `json:"members"`
	}
)

// Present says that a value is there, without holding it.
type Present bool

// UnmarshalJSON drops the value.
func (p *Present) UnmarshalJSON(raw []byte) error {
	*p = string(raw) != `""` && string(raw) != "null"
	return nil
}

// FileState is how far reading the credentials file came.
type FileState int

// The states of a credentials file.
const (
	Missing FileState = iota
	Unreadable
	Invalid
	Parsed
)

// File is the credentials file of ADC. Mode holds its permission bits, or 0
// where they say nothing.
type File struct {
	Path  string
	State FileState
	Mode  uint32
	Key   Key
}

// State is everything that the check looked at. FromEnv says that
// GOOGLE_APPLICATION_CREDENTIALS names the file.
type State struct {
	Info         Info
	Settings     Settings
	Accounts     []Account
	UserToken    bool
	DefaultToken bool
	FromEnv      bool
	File         File
	Policies     []Policy
}

// InfoArgs ask gcloud about itself.
func InfoArgs() []string { return []string{"info", "--quiet", "--format=json"} }

// SettingsArgs read the active configuration.
func SettingsArgs() []string { return []string{"config", "list", "--quiet", "--format=json"} }

// AccountsArgs list the logins.
func AccountsArgs() []string { return []string{"auth", "list", "--quiet", "--format=json"} }

// UserTokenArgs succeed only when the login of the account still works.
func UserTokenArgs(account string) []string {
	return []string{"auth", "print-access-token", "--account", account, "--quiet"}
}

// DefaultTokenArgs succeed only when ADC works.
func DefaultTokenArgs() []string {
	return []string{"auth", "application-default", "print-access-token", "--quiet"}
}

// PolicyArgs read who may do what on a project.
func PolicyArgs(project string) []string {
	return []string{"projects", "get-iam-policy", project, "--quiet", "--format=json"}
}

// Active is the account that gcloud acts as, or "".
func (s State) Active() string {
	for _, a := range s.Accounts {
		if a.Status == "ACTIVE" {
			return a.Account
		}
	}
	return ""
}

// Principal is the IAM member that calls act as, or "".
func (s State) Principal() string {
	account := s.Settings.Core.Account
	if account == "" {
		account = s.Active()
	}
	if s.File.Key.Type == "service_account" && s.File.Key.ClientEmail != "" {
		account = s.File.Key.ClientEmail
	}
	switch {
	case account == "":
		return ""
	case strings.HasSuffix(account, ".gserviceaccount.com"):
		return "serviceAccount:" + account
	default:
		return "user:" + account
	}
}

// Projects are those whose roles are worth a look. Without a principal there
// is nobody to look for.
func (s State) Projects() []string {
	var projects []string
	for _, p := range []string{s.Settings.Core.Project, s.File.Key.QuotaProject} {
		if p != "" && s.Principal() != "" && !slices.Contains(projects, p) {
			projects = append(projects, p)
		}
	}
	return projects
}

// Report describes both logins. It is ok when there is nothing to fix.
func (s State) Report() (lines []string, ok bool) {
	lines = []string{"gcloud: " + s.Info.Basic.Version, s.userLogin(), s.defaultLogin(), "--- ADC Details ---"}
	lines = append(lines, s.details()...)
	findings := s.findings()
	var warnings, suggestions []string
	for _, f := range findings {
		warnings = append(warnings, f.warning)
		if f.suggestion != "" && !slices.Contains(suggestions, f.suggestion) {
			suggestions = append(suggestions, f.suggestion)
		}
	}
	lines = append(lines, s.privileges()...)
	lines = append(lines, bullets("Notices", s.notices())...)
	lines = append(lines, bullets("Warnings", warnings)...)
	lines = append(lines, bullets("Suggestions", suggestions)...)
	return lines, len(findings) == 0
}

func bullets(title string, items []string) []string {
	if len(items) == 0 {
		return nil
	}
	lines := []string{"--- " + title + " ---"}
	for _, item := range items {
		lines = append(lines, "- "+item)
	}
	return lines
}

const (
	runLogin        = "Run: gcloud auth login"
	runDefaultLogin = "Run: gcloud auth application-default login"
	authorizedUser  = "authorized_user"
)

func (s State) userLogin() string {
	switch {
	case s.Active() == "":
		return "User Login: NEEDS LOGIN (no active account). " + runLogin
	case !s.UserToken:
		return "User Login: NEEDS LOGIN (token invalid/expired). " + runLogin
	default:
		return "User Login: OK (active: " + s.Active() + ")"
	}
}

func (s State) defaultLogin() string {
	if s.DefaultToken {
		return "ADC: OK (application-default credentials available)"
	}
	return "ADC: NEEDS LOGIN. " + runDefaultLogin
}

func (s State) details() []string {
	var lines []string
	switch {
	case s.FromEnv:
		lines = append(lines, "Source: ENV (GOOGLE_APPLICATION_CREDENTIALS)", "Path: "+s.File.Path)
	case s.File.State == Missing:
		lines = append(lines, "Source: none (no ADC file detected)")
	default:
		lines = append(lines, "Source: Default ADC file", "Path: "+s.File.Path)
	}
	key := s.File.Key
	for _, detail := range []struct{ name, value string }{
		{"Type", key.Type},
		{"Service Account", key.ClientEmail},
		{"Project ID", key.Project},
		{"Quota Project", key.QuotaProject},
		{"Audience", key.Audience},
		{"Impersonation URL", key.ImpersonationURL},
		{"Core Project", s.Settings.Core.Project},
		{"Billing Quota Project", s.Settings.Billing.QuotaProject},
	} {
		if detail.value != "" {
			lines = append(lines, detail.name+": "+detail.value)
		}
	}
	return lines
}

// finding is something to fix. The suggestion is "" when only a person can say
// how.
type finding struct{ warning, suggestion string }

func (s State) findings() []finding {
	var found []finding
	add := func(problem bool, warning, suggestion string) {
		if problem {
			found = append(found, finding{warning, suggestion})
		}
	}
	active, configured, project := s.Active(), s.Settings.Core.Account, s.Settings.Core.Project
	add(active == "", "No active gcloud account is set", runLogin)
	add(active != "" && !s.UserToken, "Active gcloud account token invalid/expired: "+active, runLogin)
	add(active != "" && configured != "" && active != configured,
		fmt.Sprintf("gcloud config account (%s) differs from active account (%s)", configured, active),
		"Run: gcloud config set account "+active)

	add(s.FromEnv && s.File.State == Missing, "GOOGLE_APPLICATION_CREDENTIALS points to a missing file: "+s.File.Path,
		"Fix path or unset GOOGLE_APPLICATION_CREDENTIALS")
	repair := runDefaultLogin
	if s.FromEnv {
		repair = "Verify credentials file and permissions at " + s.File.Path
	}
	add(!s.DefaultToken, "Application Default Credentials (ADC) not usable", repair)
	add(s.File.State == Unreadable, "ADC file is not readable: "+s.File.Path, "")
	add(s.File.State == Invalid, "ADC file is not valid JSON or could not be parsed: "+s.File.Path, "")

	key := s.File.Key
	add(key.Type == authorizedUser && !bool(key.RefreshToken), "Authorized user ADC missing refresh_token (re-auth likely required)", runDefaultLogin)
	add(key.Type == "service_account" && !bool(key.PrivateKey), "Service account ADC missing private_key (invalid credentials file)", "")
	add(key.Type == "external_account" && key.Audience == "", "External account ADC missing audience", "")

	setQuota := "Run: gcloud auth application-default set-quota-project " + project
	if project == "" {
		setQuota = "Set quota project: gcloud auth application-default set-quota-project <PROJECT>"
	}
	add(key.Type == authorizedUser && key.QuotaProject == "" && s.Settings.Billing.QuotaProject == "",
		"ADC type is authorized_user with no quota project configured", setQuota)
	add(project == "", "gcloud core/project is not set", "Run: gcloud config set project <PROJECT>")
	return found
}

// notices are worth knowing, and nothing to fix.
func (s State) notices() []string {
	var notices []string
	project, quota := s.Settings.Core.Project, s.File.Key.QuotaProject
	if s.File.Mode&0o006 != 0 {
		notices = append(notices, fmt.Sprintf("ADC file permissions are broad (%o); consider restricting to owner-only", s.File.Mode))
	}
	if s.FromEnv && s.File.Key.Type == authorizedUser {
		notices = append(notices, "GOOGLE_APPLICATION_CREDENTIALS points to authorized_user; typically service_account is preferred for automation")
	}
	if project != "" && quota != "" && project != quota {
		notices = append(notices, fmt.Sprintf("ADC quota project (%s) differs from core/project (%s)", quota, project))
	}
	if robot := s.Settings.Auth.Impersonate; robot != "" {
		notices = append(notices, fmt.Sprintf("gcloud is configured to impersonate service account: %s (CLI may differ from library ADC)", robot))
	}
	for _, policy := range s.Policies {
		if !policy.Read {
			notices = append(notices, fmt.Sprintf("the roles of %s on project %s could not be read", s.Principal(), policy.Project))
		}
	}
	return notices
}

func highPrivilege(role string) bool {
	switch role {
	case "roles/owner", "roles/resourcemanager.projectIamAdmin", "roles/iam.securityAdmin", "roles/iam.roleAdmin", "roles/billing.admin":
		return true
	}
	return false
}

// privileges names the roles with which a mistake costs the most.
func (s State) privileges() []string {
	var roles []string
	for _, policy := range s.Policies {
		for _, b := range policy.Bindings {
			line := fmt.Sprintf("High-privilege role: %s on project: %s", b.Role, policy.Project)
			if highPrivilege(b.Role) && slices.Contains(b.Members, s.Principal()) && !slices.Contains(roles, line) {
				roles = append(roles, line)
			}
		}
	}
	if len(roles) == 0 {
		return nil
	}
	return slices.Concat([]string{"--- Privilege Check ---", "Principal: " + s.Principal()}, roles,
		[]string{"CAUTION: High-privilege role(s) detected. Perform operations carefully."})
}
