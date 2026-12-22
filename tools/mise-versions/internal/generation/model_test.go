package generation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string { t.Helper(); return filepath.Join("..", "..", "..", "..") }
func loadSourceDoc(t *testing.T, root string) *table {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, SourcePath))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ParseSource(string(text))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func loadHostDoc(t *testing.T, root string) *table {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, HostConfigPath))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ParseHost(string(text))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func (tbl *table) must(key string) *table {
	v, ok := tbl.get(key)
	if !ok || v.kind != kindTable {
		panic("not a table: " + key)
	}
	return v.table
}

func (tbl *table) mustStr(key string) string {
	v, ok := tbl.get(key)
	if !ok || v.kind != kindString {
		panic("not a string: " + key)
	}
	return v.str
}

func (tbl *table) mustList(key string) []string {
	v, ok := tbl.get(key)
	if !ok || v.kind != kindArray {
		panic("not an array: " + key)
	}
	return v.list
}

func cloneTable(src *table) *table {
	dst := newTable()
	for _, key := range src.keys {
		v := src.vals[key]
		if v.table != nil {
			v = tableValue(cloneTable(v.table))
		}
		dst.set(key, v)
	}
	return dst
}

func TestParseAcceptsTheShapesOurFilesUse(t *testing.T) {
	doc, err := parseTOML(`
# a comment
[settings.npm]
package_manager = "bun"   # trailing comment

[tools]
bun = "1.4.3"
"npm:cf" = "1.0.0-beta.18"
"github:google-antigravity/antigravity-cli" = { version = "1.4.2", rename_exe = "antigravity" }

[fetch]
mise_tools = ["uv", "just"]
"aqua:rossmacarthur/sheldon" = "0.8.5"
`)
	if err != nil {
		t.Fatalf("parseTOML: %v", err)
	}
	settings := doc.must("settings")
	if got := settings.must("npm").mustStr("package_manager"); got != "bun" {
		t.Errorf("settings.npm.package_manager = %q, want bun", got)
	}
	tools := doc.must("tools")
	if got := tools.mustStr(`npm:cf`); got != "1.0.0-beta.18" {
		t.Errorf("quoted key: got %q", got)
	}
	if got := tools.must("github:google-antigravity/antigravity-cli").mustStr("rename_exe"); got != "antigravity" {
		t.Errorf("inline table: got %q", got)
	}
	if got := doc.must("fetch").mustList("mise_tools"); len(got) != 2 || got[0] != "uv" || got[1] != "just" {
		t.Errorf("array: got %v", got)
	}
	// Insertion order is preserved: the renderer depends on it for byte equality.
	if want := []string{"bun", `npm:cf`, "github:google-antigravity/antigravity-cli"}; !sameStrings(tools.keys, want) {
		t.Errorf("keys = %v, want %v", tools.keys, want)
	}
}

func TestParseResolvesEscapes(t *testing.T) {
	doc, err := parseTOML("[tools]\nk = \"a\\\"b\\\\c\\nd\\te\\u0041\"\n")
	if err != nil {
		t.Fatalf("parseTOML: %v", err)
	}
	if got, want := doc.must("tools").mustStr("k"), "a\"b\\c\nd\teA"; got != want {
		t.Errorf("escapes: got %q, want %q", got, want)
	}
}

func TestParseBasicStringAllowsTabAndLargestScalar(t *testing.T) {
	doc, err := parseTOML("k = \"\t\\U0010FFFF\"")
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.mustStr("k"); got != "\t\U0010ffff" {
		t.Errorf("decoded k = %q", got)
	}
}

func TestParseRejectsWhatWeDoNotSupport(t *testing.T) {
	for name, text := range map[string]string{
		"duplicate key":        "[tools]\nbun = \"1\"\nbun = \"2\"\n",
		"redefined table":      "[tools]\nbun = \"1\"\n[tools]\ngo = \"1\"\n",
		"invalid escape":       "[tools]\nk = \"a\\qb\"\n",
		"unterminated string":  "[tools]\nk = \"a\n",
		"unterminated array":   `tools = ["uv"`,
		"surrogate start":      `k = "\uD800"`,
		"surrogate end":        `k = "\uDFFF"`,
		"bare value":           "[tools]\nk = 1.4.3\n",
		"unknown value":        "[tools]\nk = true\n",
		"dotted key":           "[tools]\na.b = \"1\"\n",
		"array of non-strings": "[fetch]\nmise_tools = [1, 2]\n",
		"missing equals":       "[tools]\nbun \"1.4.3\"\n",
		"unknown table shape":  "[a.b.c]\nk = \"1\"\n",
	} {
		if _, err := parseTOML(text); err == nil {
			t.Errorf("%s: parseTOML accepted invalid input", name)
		}
	}
}

func TestParseRejectsMalformedTOML(t *testing.T) {
	for name, text := range map[string]string{
		"array hole":                  "[fetch]\nmise_tools = [\"uv\",,\"just\"]\n",
		"array leading comma":         "[fetch]\nmise_tools = [,\"uv\"]\n",
		"inline trailing comma":       "[tools]\nuv = { version = \"0.13.1\", }\n",
		"inline hole":                 "[tools]\nuv = { version = \"0.13.1\",, os = [\"linux\"] }\n",
		"inline redeclaration":        "[tools]\nuv = { version = \"0.13.1\" }\n[tools.uv]\n",
		"inline extension":            "[tools]\nuv = { version = \"0.13.1\" }\n[tools.uv]\nos = [\"linux\"]\n",
		"raw control":                 "[tools]\nk = \"a\x01b\"\n",
		"raw DEL":                     "[tools]\nk = \"a\x7fb\"\n",
		"invalid UTF-8":               "[tools]\nk = \"a\xffb\"\n",
		"invalid header":              "[settings.bad name]\nk = \"v\"\n",
		"normalized duplicate header": "[settings.npm]\na = \"b\"\n[ settings . npm ]\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseTOML(text); err == nil {
				t.Fatal("accepted malformed TOML")
			}
		})
	}
}

func TestTOMLWhitespace(t *testing.T) {
	for _, text := range []string{
		"[tools]\nnode\u00a0= \"24.22.0\"\n",
		"[tools]\nnode\v= \"24.22.0\"\n",
		"[tools]\nnode\f= \"24.22.0\"\n",
		"# forbidden control \x01\n",
		"# forbidden bare CR\r",
	} {
		if _, err := parseTOML(text); err == nil {
			t.Errorf("accepted invalid TOML: %q", text)
		}
	}
	if _, err := parseTOML("[tools]\r\nnode\t= \"24.22.0\"\r\n"); err != nil {
		t.Fatalf("valid CRLF or tab rejected: %v", err)
	}
}

func TestParseAllowsArrayTrailingCommaAndImplicitParent(t *testing.T) {
	if _, err := parseTOML("[settings.npm]\npackage_manager = \"bun\"\n[settings]\n[fetch]\nmise_tools = [\"uv\",]\n"); err != nil {
		t.Fatal(err)
	}
}

func TestHostRejectsToolsHeaderRedefinition(t *testing.T) {
	if _, err := ParseHost("[tools]\na=\"1.2.3\"\n[ tools ]\n"); err == nil {
		t.Fatal("repeated header")
	}
}

func TestLoadHostToolsSelectsOnlyToolsHeaders(t *testing.T) {
	for _, tc := range []struct {
		header string
		reject bool
	}{{`["settings"]`, false}, {`["tools"]`, true}} {
		tools, err := ParseHost("[tools]\na=\"1.2.3\"\n" + tc.header + "\nflag = true\n")
		if tc.reject {
			if err == nil {
				t.Fatal("accepted unsupported header")
			}
		} else if err != nil || tools.mustStr("a") != "1.2.3" {
			t.Fatalf("got %v", err)
		}
	}
}

// ---------- the renderer ----------

func TestRenderHeredocRoundTripsThroughOurParser(t *testing.T) {
	doc := loadSourceDoc(t, repoRoot(t))
	body, err := renderHeredocBody(doc)
	if err != nil {
		t.Fatalf("renderHeredocBody: %v", err)
	}
	got, err := parseTOML(body)
	if err != nil {
		t.Fatalf("the rendered body does not parse: %v", err)
	}
	if err := equalDocuments(doc, got, []string{"settings", "tools"}); err != nil {
		t.Errorf("rendered body differs from the source: %v", err)
	}
}

func TestRenderEscapesQuotesAndBackslashes(t *testing.T) {
	doc, err := parseTOML("[settings.npm]\npackage_manager = \"bun\"\n\n[tools]\n\"github:google-antigravity/antigravity-cli\" = { version = \"1.4.2\", rename_exe = \"a\\\"b\\\\c\\u007F\" }\n")
	if err != nil {
		t.Fatalf("parseTOML: %v", err)
	}
	body, err := renderHeredocBody(doc)
	if err != nil {
		t.Fatalf("renderHeredocBody: %v", err)
	}
	got, err := parseTOML(body)
	if err != nil {
		t.Fatalf("escaped output does not parse: %v", err)
	}
	want := "a\"b\\c\x7f"
	inner := got.must("tools").must("github:google-antigravity/antigravity-cli").mustStr("rename_exe")
	if inner != want {
		t.Errorf("round trip: got %q, want %q", inner, want)
	}
}

func TestEqualDocumentsReportsChangedNestedSetting(t *testing.T) {
	want, err := parseTOML(`[settings.npm]
package_manager = "bun"`)
	if err != nil {
		t.Fatal(err)
	}
	got := cloneTable(want)
	got.must("settings").must("npm").set("package_manager", strValue("other"))
	if err := equalDocuments(want, got, []string{"settings"}); err == nil || !strings.Contains(err.Error(), "settings.npm.package_manager") {
		t.Errorf("changed nested setting not reported: %v", err)
	}
}

// ---------- the invariants ----------

func TestValidateAcceptsTheCommittedSource(t *testing.T) {
	root := repoRoot(t)
	doc := loadSourceDoc(t, root)
	host := loadHostDoc(t, root)
	if problems := validate(doc, host); len(problems) != 0 {
		t.Errorf("committed source has problems: %v", problems)
	}
}

func TestValidateRequiresToolsTable(t *testing.T) {
	for _, tools := range []string{"", `tools = "1.2.3"`} {
		doc, err := parseTOML(tools + "\n[settings]\n[fetch]\n[bootstrap]\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := validate(doc, newTable()); !strings.Contains(strings.Join(got, "\n"), "[tools] is required") {
			t.Errorf("source with %q: problems = %v", tools, got)
		}
	}
}

func TestFetchToolsBorrowsNamedToolVersion(t *testing.T) {
	doc, err := parseTOML(`[tools]
uv = "1.2.3"
[fetch]
mise_tools = ["uv"]
sheldon = "4.5.6"`)
	if err != nil {
		t.Fatal(err)
	}
	got := fetchTools(doc)
	if got["uv"].str != "1.2.3" || got["sheldon"].str != "4.5.6" {
		t.Errorf("fetched versions = %v", got)
	}
}

func TestConcreteRefusesPartialBootstrapVersion(t *testing.T) {
	doc, err := parseTOML(`[bootstrap]
mise = "1.2"`)
	if err != nil {
		t.Fatal(err)
	}
	if pin, err := concrete(doc, "bootstrap", "mise"); err == nil {
		t.Errorf("accepted %q as a frozen version", pin)
	}
}

func TestValidateRejects(t *testing.T) {
	root := repoRoot(t)
	base := loadSourceDoc(t, root)
	host := loadHostDoc(t, root)
	cases := map[string]struct {
		mutate func(*table)
		want   string
	}{
		"channel instead of a pin": {
			mutate: func(d *table) { d.must("tools").set(`npm:cf`, strValue("latest")) },
			want:   "full version",
		},
		"partial version": {
			mutate: func(d *table) { d.must("tools").set("node", strValue("24")) },
			want:   "full version",
		},
		"tool missing on the host": {
			mutate: func(d *table) { d.must("tools").set("not-a-tool", strValue("1.0.0")) },
			want:   "not declared",
		},
		"exact pin disagrees with the host": {
			mutate: func(d *table) { d.must("tools").set(`npm:@informalsystems/quint`, strValue("9.9.9")) },
			want:   "must agree",
		},
		"fetch names a tool that is not in [tools]": {
			mutate: func(d *table) { d.must("fetch").set("mise_tools", listValue("uv", "nope")) },
			want:   "mise_tools",
		},
		"bootstrap is partial": {
			mutate: func(d *table) { d.must("bootstrap").set("mise", strValue("1.2")) },
			want:   "[bootstrap].mise must be a full version",
		},
		"bootstrap is a channel": {
			mutate: func(d *table) { d.must("bootstrap").set("mise", strValue("latest")) },
			want:   "full version",
		},
	}
	for name, tc := range cases {
		doc := cloneTable(base)
		tc.mutate(doc)
		problems := validate(doc, host)
		if len(problems) == 0 {
			t.Errorf("%s: validate accepted it", name)
			continue
		}
		joined := strings.Join(problems, "; ")
		if !strings.Contains(joined, tc.want) {
			t.Errorf("%s: problems = %v, want a message containing %q", name, problems, tc.want)
		}
	}
}

func TestFirstDifferenceDescribesDrift(t *testing.T) {
	for _, tc := range []struct {
		disk, want string
		details    []string
	}{
		{"a\nb", "a\nc", []string{"line 2", `on disk: "b"`, `want: "c"`}},
		{"a", "a\nb", []string{"on disk 1 lines, want 2"}},
		{"a\nb", "a", []string{"on disk 2 lines, want 1"}},
	} {
		got := strings.Join(strings.Fields(FirstDifference(tc.disk, tc.want)), " ")
		for _, detail := range tc.details {
			if !strings.Contains(got, detail) {
				t.Errorf("FirstDifference(%q, %q) = %q, missing %q", tc.disk, tc.want, got, detail)
			}
		}
	}
}

func sameStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestDriftAndValidateWrappers(t *testing.T) {
	if !Drift("a", "b") || Drift("a", "a") {
		t.Fatal("drift is inequality")
	}
	doc := loadSourceDoc(t, repoRoot(t))
	host := loadHostDoc(t, repoRoot(t))
	if err := Validate(doc, host); err != nil {
		t.Fatalf("committed source: %v", err)
	}
	bad := cloneTable(doc)
	bad.must("tools").set(`npm:cf`, strValue("latest"))
	err := Validate(bad, host)
	if err == nil || !strings.Contains(err.Error(), SourcePath+": ") {
		t.Fatalf("wrapped problems: %v", err)
	}
}

func TestConcreteReadsFullPinsAndRejectsMissingPaths(t *testing.T) {
	doc, err := parseTOML("[bootstrap]\nmise = \"1.2.3\"\n[tools]\nuv = \"4.5.6\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if pin, err := concrete(doc, "bootstrap", "mise"); err != nil || pin != "1.2.3" {
		t.Fatalf("bootstrap: %q %v", pin, err)
	}
	if pin, err := concrete(doc, "tools", "uv"); err != nil || pin != "4.5.6" {
		t.Fatalf("tools.uv: %q %v", pin, err)
	}
	if _, err := concrete(doc, "tools", "nope"); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing key: %v", err)
	}
	if _, err := concrete(doc, "tools", "uv", "x"); err == nil || !strings.Contains(err.Error(), "not a table") {
		t.Fatalf("string in the middle: %v", err)
	}
}

func TestParseRejectsUnescapedControlsAndEndEscapes(t *testing.T) {
	for _, s := range []string{"\"a\x01b\"", "\"a\x7fb\""} {
		if _, _, err := parseBasicString(s, 1); err == nil || !strings.Contains(err.Error(), "control character in basic string") {
			t.Errorf("%q parsed: %v", s, err)
		}
	}
	if got, _, err := parseBasicString("\"a\tb\"", 1); err != nil || got != "a\tb" {
		t.Errorf("a literal tab is allowed: %q %v", got, err)
	}
	if got, _, err := parseBasicString("\"a\\u0041\"", 1); err != nil || got != "aA" {
		t.Errorf("escape at the end of the string: %q %v", got, err)
	}
	if _, err := parseTOML("x = \"\\u1234"); err == nil || !strings.Contains(err.Error(), "unterminated string") {
		t.Errorf("an unterminated string: %v", err)
	}
}

func TestParseRejectsUnsupportedTableHeaders(t *testing.T) {
	for _, text := range []string{"[ ]\nx = 1", "[a\"b]\nx = 1", "[a[b]\nx = 1"} {
		if _, err := parseTOML(text); err == nil || !strings.Contains(err.Error(), "unsupported table header") {
			t.Errorf("%q parsed: %v", text, err)
		}
	}
}

func TestTableTextAcceptsOnlyStrings(t *testing.T) {
	doc, err := parseTOML("x = [\"a\"]\n[tab]\ny = \"s\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.text("x"); ok {
		t.Error("an array is not a string")
	}
	if _, ok := doc.text("nope"); ok {
		t.Error("a missing key is not a string")
	}
	if _, ok := doc.text("tab"); ok {
		t.Error("a table is not a string")
	}
	tab, ok := doc.child("tab")
	if !ok {
		t.Fatal("the [tab] table is missing")
	}
	if got, ok := tab.text("y"); !ok || got != "s" {
		t.Errorf("a real string: %q %t", got, ok)
	}
}

func TestFetchToolsSurvivesAMissingToolsTable(t *testing.T) {
	doc, err := parseTOML("[fetch]\nmise_tools = [\"uv\"]\nsheldon = \"4.5.6\"\n")
	if err != nil {
		t.Fatal(err)
	}
	got := fetchTools(doc)
	if got["sheldon"].str != "4.5.6" {
		t.Errorf("fetched versions = %v", got)
	}
	if _, borrowed := got["uv"]; borrowed {
		t.Error("a borrowed name without [tools] is not fetched")
	}
}

func TestRenderFeatureAndBootstrapReproduceTheCommittedScripts(t *testing.T) {
	root := repoRoot(t)
	doc := loadSourceDoc(t, root)
	for _, tc := range []struct {
		name   string
		rel    string
		render func(string, *table) (string, error)
		consts []string
	}{
		{"feature", FeatureInstallPath, RenderFeature, []string{"UV_VERSION", "JUST_VERSION", "SHELDON_VERSION", "MISE_VERSION"}},
		{"bootstrap", BootstrapInstallPath, RenderBootstrap, []string{"_mise_ver", "_just_ver"}},
	} {
		text, err := os.ReadFile(filepath.Join(root, tc.rel))
		if err != nil {
			t.Fatal(err)
		}
		out, err := tc.render(string(text), doc)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if out != string(text) {
			t.Fatalf("%s: rendering drifted from the committed script:\n%s", tc.name, FirstDifference(string(text), out))
		}
		for _, c := range tc.consts {
			if !strings.Contains(out, c+"=\"") {
				t.Errorf("%s: %s is not pinned in the output", tc.name, c)
			}
		}
	}
	if _, err := RenderFeature("no heredoc here", doc); err == nil || !strings.Contains(err.Error(), "EOF") {
		t.Errorf("a script without the heredoc: %v", err)
	}
	if _, err := RenderBootstrap("text without the constants", doc); err == nil || !strings.Contains(err.Error(), "expected exactly one") {
		t.Errorf("a script without the pinned constants: %v", err)
	}
}
