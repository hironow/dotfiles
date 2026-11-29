package rules

import (
	"strings"
	"testing"

	"github.com/goccy/go-json"
)

const (
	fprMise = "24853EC9F655CE80B48E6C3A8B81C9D17413A06D"
	fprFlow = "968479A1AFF927E37D1A566BB5690EEEBB952194"
)

func anchorInputs(t *testing.T, files map[string]string) Inputs {
	t.Helper()
	var baseline any
	if err := json.Unmarshal([]byte(`{"anchors": [
		{"name": "mise release", "fingerprint": "`+fprMise+`", "pinnedIn": ["install.sh", ".cursor/install.sh"]},
		{"name": "GitHub web-flow", "fingerprint": "`+fprFlow+`", "pinnedIn": []}
	]}`), &baseline); err != nil {
		t.Fatal(err)
	}
	tracked := map[string]any{}
	for p, text := range files {
		tracked[p] = text
	}
	return Inputs{cryptoBaseline: baseline, trackedFiles: tracked}
}

func pinned() map[string]string {
	return map[string]string{
		"install.sh":         "import_key https://mise.jdx.dev/gpg-key.pub " + fprMise + " keyring\n",
		".cursor/install.sh": `if [ "${fpr}" != "` + fprMise + `" ]; then exit 1; fi` + "\n",
		"README.md":          "nothing pinned here\n",
	}
}

func cryptoFindings(t *testing.T, files map[string]string) []Finding {
	t.Helper()
	return cryptoAnchors().Check(anchorInputs(t, files))
}

func TestCryptoAnchorsAcceptsTheRecordedPins(t *testing.T) {
	if fs := cryptoFindings(t, pinned()); len(fs) != 0 {
		t.Errorf("recorded pins gave findings: %v", fs)
	}
}

func TestCryptoAnchorsFindsAPinThatWasRemoved(t *testing.T) {
	files := pinned()
	files[".cursor/install.sh"] = "apt-get install mise\n"
	fs := cryptoFindings(t, files)
	if len(fs) != 1 || fs[0].Path != ".cursor/install.sh" || !strings.Contains(fs[0].Message, fprMise) {
		t.Errorf("a removed pin is not reported at its file: %v", fs)
	}
	delete(files, ".cursor/install.sh")
	if fs := cryptoFindings(t, files); len(fs) != 1 || fs[0].Path != ".cursor/install.sh" {
		t.Errorf("a deleted file that should pin a key is not reported: %v", fs)
	}
}

func TestCryptoAnchorsFindsAnUnrecordedFingerprint(t *testing.T) {
	files := pinned()
	files["emulator/x/Dockerfile"] = "RUN gpg --recv-keys 0123456789ABCDEF0123456789ABCDEF01234567\n"
	fs := cryptoFindings(t, files)
	if len(fs) != 1 || fs[0].Path != "emulator/x/Dockerfile" || !strings.Contains(fs[0].Message, "0123456789ABCDEF0123456789ABCDEF01234567") {
		t.Errorf("a fingerprint in a file with no extension is not reported: %v", fs)
	}
}

func TestCryptoAnchorsFindsAKnownKeyPinnedInAnUnlistedFile(t *testing.T) {
	files := pinned()
	files["justfile"] = "verify:\n    gpg --verify --keyring " + fprMise + "\n"
	fs := cryptoFindings(t, files)
	if len(fs) != 1 || fs[0].Path != "justfile" || !strings.Contains(fs[0].Message, "pinnedIn") {
		t.Errorf("a known key pinned in a file the record does not list is not reported: %v", fs)
	}
}

func TestCryptoAnchorsIgnoresTestsRecordsAndTestData(t *testing.T) {
	files := pinned()
	for _, p := range []string{"tests/unit/test_x.py", "tools/a/b_test.go", "tools/a/testdata/x.json", "docs/adr/0001-x.md", "docs/changelogs.md", "tools/a/corpus.jsonl", cryptoBaseline} {
		files[p] = "0000000000000000000000000000000000000000 " + fprMise + "\n"
	}
	if fs := cryptoFindings(t, files); len(fs) != 0 {
		t.Errorf("tests, records or test data gave findings: %v", fs)
	}
}

func TestCryptoAnchorsIgnoresLowerCaseHashes(t *testing.T) {
	files := pinned()
	files["config.toml"] = "rev = \"0123456789abcdef0123456789abcdef01234567\"\n"
	if fs := cryptoFindings(t, files); len(fs) != 0 {
		t.Errorf("a lower-case commit hash was taken for a key fingerprint: %v", fs)
	}
}
