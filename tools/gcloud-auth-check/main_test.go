package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/gcloud-auth-check/fake"
)

// home is a gcloud with both logins; its credentials file holds the JSON.
func home(t *testing.T, credentials string) fake.Gcloud {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "application_default_credentials.json"), []byte(credentials), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := json.Marshal(map[string]any{
		"basic":  map[string]any{"version": "500.0.0", "locale": []string{"ja_JP"}},
		"config": map[string]any{"paths": map[string]any{"global_config_dir": dir}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return fake.Gcloud{
		"info":                    string(info),
		"config list":             `{"core": {"account": "me@example.com", "project": "a-project"}}`,
		"auth list":               `[{"account": "me@example.com", "status": "ACTIVE"}]`,
		"auth print-access-token": "ya29.user-secret",
		"auth application-default print-access-token": "ya29.default-secret",
		"projects get-iam-policy a-project":           `{"bindings": [{"role": "roles/owner", "members": ["user:me@example.com"]}]}`,
	}
}

const userKey = `{"type": "authorized_user", "refresh_token": "1//refresh-secret", "quota_project_id": "a-project"}`

func check(google fake.Gcloud, named string, args ...string) (code int, stdout, stderr string) {
	var out, err strings.Builder
	code = run(args, google, named, &out, &err)
	return code, out.String(), err.String()
}

func TestWorkingLogins(t *testing.T) {
	code, stdout, stderr := check(home(t, userKey), "")
	if code != 0 || stderr != "" {
		t.Errorf("exit %d, stderr %q, stdout\n%s", code, stderr, stdout)
	}
	for _, want := range []string{"gcloud: 500.0.0\n", "User Login: OK", "ADC: OK", "Source: Default ADC file\n", "Quota Project: a-project\n", "roles/owner on project: a-project\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("no %q in\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "secret") {
		t.Errorf("a secret reached the report:\n%s", stdout)
	}
}

func TestProblems(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone.json")
	for name, tc := range map[string]struct {
		google fake.Gcloud
		lost   string
		named  string
		want   string
	}{
		"expired login":   {home(t, userKey), "auth print-access-token", "", "User Login: NEEDS LOGIN (token invalid/expired)"},
		"expired default": {home(t, userKey), "auth application-default print-access-token", "", "ADC: NEEDS LOGIN."},
		"no JSON":         {home(t, `{"type": "authorized_user", `), "", "", "ADC file is not valid JSON"},
		"no object":       {home(t, `["authorized_user"]`), "", "", "ADC file is not valid JSON"},
		"named, missing":  {home(t, userKey), "", missing, "points to a missing file: " + missing},
		"a directory":     {home(t, userKey), "", t.TempDir(), "ADC file is not readable"},
	} {
		delete(tc.google, tc.lost)
		code, stdout, _ := check(tc.google, tc.named)
		if code != 1 || !strings.Contains(stdout, tc.want) || !strings.Contains(stdout, "--- Warnings ---") {
			t.Errorf("%s: exit %d, stdout\n%s", name, code, stdout)
		}
		if strings.Contains(stdout, "missing refresh_token") {
			t.Errorf("%s: judged a file that was not read:\n%s", name, stdout)
		}
	}
}

func TestRolesThatCannotBeReadAreNoProblem(t *testing.T) {
	google := home(t, userKey)
	delete(google, "projects get-iam-policy a-project")
	if code, stdout, _ := check(google, ""); code != 0 || !strings.Contains(stdout, "could not be read") {
		t.Errorf("exit %d, stdout\n%s", code, stdout)
	}
}

func TestABroadFileIsNoticed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key.json")
	if err := os.WriteFile(path, []byte(userKey), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil { //nolint:gosec // G302: the broad file is what the check must notice
		t.Fatal(err)
	}
	_, stdout, _ := check(home(t, userKey), path)
	if noticed := strings.Contains(stdout, "permissions are broad (644)"); noticed == (runtime.GOOS == "windows") {
		t.Errorf("noticed %v; Windows has no permission bits, stdout\n%s", noticed, stdout)
	}
}

func TestACheckThatCannotRun(t *testing.T) {
	for _, command := range []string{"info", "config list", "auth list"} {
		google := home(t, userKey)
		delete(google, command)
		if code, stdout, stderr := check(google, ""); code != 2 || stdout != "" || !strings.Contains(stderr, "gcloud "+command) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", command, code, stdout, stderr)
		}
	}
	if code, _, stderr := check(home(t, userKey), "", "--json"); code != 2 || !strings.Contains(stderr, "usage: gcloud-auth-check") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}
