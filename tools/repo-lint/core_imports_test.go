package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Inputs are ordinary unstaged files; no .git directory or yq is needed.
func TestCoreAPICommand(t *testing.T) {
	const rulesDir = "tools/repo-lint/internal/rules"
	const jsoncDir = "tools/repo-lint/internal/jsonc"
	const hclDir = "tools/repo-lint/internal/hclblocks"
	for _, tc := range []struct {
		name, dir, src, reason string
		code                   int
		file                   string
	}{
		{"renamed", rulesDir, `import h "html"; var v=h.UnescapeString("x")`, "", 0, ""},
		{"version alias", jsoncDir, `import v "go/version"; var x=v.IsValid("go1.27"); var y=v.Compare("go1.1","go1.2")`, "", 0, ""},
		{"unstaged rules", rulesDir, `import "html"; var v=html.EscapeString("x")`, "html.EscapeString", 1, ""},
		{"unstaged jsonc", jsoncDir, `import "html"; var v=html.EscapeString("x")`, "html.EscapeString", 1, ""},
		{"unstaged hclblocks", hclDir, `import "html"; var v=html.EscapeString("x")`, "html.EscapeString", 1, ""},
		{"escaped import", rulesDir, `import h "ht\x6dl"; var v=h.EscapeString("x")`, "html.EscapeString", 1, ""},
		{"function argument", rulesDir, `import h "html"; func f(){consume(h.UnescapeString)}`, "direct call", 1, ""},
		{"duplicate path", rulesDir, "import h \"html\"\nimport j `html`", "duplicate", 1, ""},
		{"duplicate alias", rulesDir, "import h \"html\"\nimport h \"go/version\"", "alias", 1, ""},
		{"dot", rulesDir, `import . "html"`, "named import", 1, ""},
		{"blank", rulesDir, `import _ "html"`, "named import", 1, ""},
		{"parse failure", rulesDir, `import (`, "new.go", 2, ""},
		{"missing directory", jsoncDir, "<missing>", "jsonc", 2, ""},
		{"empty directory", rulesDir, "<empty>", "no production", 2, ""},
		{"platform-suffixed production file", rulesDir, `import "html"; var v=html.EscapeString("x")`, "html.EscapeString", 1, "new_windows.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, dir := range []string{rulesDir, jsoncDir, hclDir} {
				src := ""
				if dir == tc.dir {
					src = tc.src
				}
				if src == "<missing>" {
					continue
				}
				path := filepath.Join(root, filepath.FromSlash(dir))
				if err := os.MkdirAll(path, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(path, "ignored_test.go"), []byte("not even valid Go"), 0o600); err != nil {
					t.Fatal(err)
				}
				if src != "<empty>" {
					name := "new.go"
					if tc.file != "" {
						name = tc.file
					}
					if err := os.WriteFile(filepath.Join(path, name), []byte("package fixture\n"+src+"\n"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			var out, stderr bytes.Buffer
			code := run([]string{"--root", root, "--check-core-imports"}, &out, &stderr, nil, nil)
			if code != tc.code || !strings.Contains(out.String()+stderr.String(), tc.reason) {
				t.Fatalf("got %d stdout=%q stderr=%q", code, out.String(), stderr.String())
			}
		})
	}
}
