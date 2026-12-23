package hclblocks

import (
	"strings"
	"testing"
)

func parse(t *testing.T, text string) Body {
	t.Helper()
	body, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return body
}

func TestParseReadsNestedBlocksAndTheirLabels(t *testing.T) {
	body := parse(t, `
resource "google_storage_bucket" "ops" {
  name = "exe-ops"
  lifecycle_rule {
    action { type = "Delete" }
    condition {
      age = 30
    }
  }
  lifecycle_rule {}
}
locals {}
data external "x" { }
`)
	if len(body.Blocks) != 3 {
		t.Fatalf("blocks = %+v, want resource, locals and data", body.Blocks)
	}
	bucket := body.Blocks[0]
	if bucket.Kind != "resource" || strings.Join(bucket.Labels, ",") != "google_storage_bucket,ops" {
		t.Errorf("first block = %s %q", bucket.Kind, bucket.Labels)
	}
	if got := strings.Join(body.Blocks[2].Labels, ","); got != "external,x" {
		t.Errorf("data labels = %q, want the bare and the quoted one", got)
	}
	rules := bucket.Body.Children("lifecycle_rule")
	if len(rules) != 2 || len(rules[0].Children("action")) != 1 || len(rules[1].Blocks) != 0 {
		t.Fatalf("lifecycle rules = %+v", rules)
	}
	if got := rules[0].Children("action")[0].Attributes["type"]; got != `"Delete"` {
		t.Errorf("type = %q, want the raw quoted string", got)
	}
	if got := bucket.Body.Children("action"); len(got) != 0 {
		t.Errorf("Children returned a grandchild: %+v", got)
	}
}

func TestParseReadsTheRawExpressionOfAnAttribute(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"literal", "a = true", "true"},
		{"no spaces", "a=1", "1"},
		{"before a line comment", "a = 1 # why", "1"},
		{"before a slash comment", "a = 1 // why", "1"},
		{"around a block comment", "a = 1 /* } */ + 2", "1  + 2"},
		{"division", "a = 4 / 2", "4 / 2"},
		{"less than", "a = b < c", "b < c"},
		{"a string keeps comment and brace marks", `a = "https://x # { } /* "`, `"https://x # { } /* "`},
		{"escaped quote", `a = "x\"}" `, `"x\"}"`},
		{"quotes nested in an interpolation", `a = "p-${lookup({ k = "}" }, "k")}-s"`, `"p-${lookup({ k = "}" }, "k")}-s"`},
		{"template directive", `a = "%{if x == "}"}y%{endif}"`, `"%{if x == "}"}y%{endif}"`},
		{"escaped template marks", `a = "$${ %%{"`, `"$${ %%{"`},
		{"object over lines", "a = {\n  b = 1 # c\n}", "{\n  b = 1 \n}"},
		{"list and call over lines", "a = join(\"-\", [\n  \"x\",\n])", "join(\"-\", [\n  \"x\",\n])"},
		{"heredoc", "a = <<-EOT\n  if { \"\n  # }\n  EOT\n", "<<-EOT\n  if { \"\n  # }\n  EOT"},
		{"heredoc without a dash", "a = <<EOT\n}\nEOT\n", "<<EOT\n}\nEOT"},
		{"heredoc at the end of the file", "a = <<EOT\n}\nEOT", "<<EOT\n}\nEOT"},
		{"the first of two", "a = 1\na = 2", "1"},
		{"a dashed name", "a-b = 2\na = 1", "1"},
		{"every kind of ASCII character in a name", "AZ-_09az = 2\na = 1", "1"},
		{"a name in another script", "名前ⅳか\u3099٣‿ = 2\na = 1", "1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := parse(t, c.text+"\nz = 9").Attributes; got["a"] != c.want || got["z"] != "9" {
				t.Errorf("attributes = %q, want a = %q and z = 9", got, c.want)
			}
		})
	}
}

func TestParseSkipsCommentsBetweenItems(t *testing.T) {
	body := parse(t, "# a }\n// b {\n/* c {\n d } */ x = 1 # e\n/**/ y {\n  # }\n}\n")
	if body.Attributes["x"] != "1" || len(body.Children("y")) != 1 {
		t.Errorf("body = %+v", body)
	}
}

func TestParseRefusesWhatItCannotRead(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"unclosed block", "a {\n  b = 1\n", "line 1: the block a is not closed"},
		{"stray close", "a = 1\n}\n", "line 2: unexpected }"},
		{"no equals sign or brace", "a \"b\"\nc = 1", "line 1: expected { after the labels of a"},
		{"no name", "a = 1\n= 2\n", "line 2: expected a name"},
		{"a name that starts with a digit", "1a = 2", "line 1: expected a name"},
		{"a name that starts with a combining mark", "\u3099a = 2", "line 1: expected a name"},
		{"a name with a symbol", "a€ = 2", "line 1: expected { after the labels of a"},
		{"label before an equals sign", "a \"b\" = 1", "line 1: expected { after the labels of a"},
		{"two items on a line", "a { b = 1 } c = 2", "line 1: expected the end of the line after the block a"},
		{"unclosed string", "x = 1\na = \"b\nc = 1\n", "line 2: the string is not closed"},
		{"string cut at the end", `a = "b`, "line 1: the string is not closed"},
		{"string ends in a backslash", `a = "b\`, "line 1: the string is not closed"},
		{"unclosed interpolation", `a = "${b"`, "line 1: the string is not closed"},
		{"interpolation cut at the end", `a = "${b`, "line 1: the string is not closed"},
		{"unclosed label", "a \"b {\n}", "line 1: the string is not closed"},
		{"unclosed comment", "a = 1\n/* b", "line 2: the comment is not closed"},
		{"comment opened by /*/ is not closed by it", "a = 1\n/*/ b", "line 2: the comment is not closed"},
		{"unclosed comment in an expression", "a = 1 /* b", "line 1: the comment is not closed"},
		{"unclosed heredoc", "a = <<EOT\nb\n", "line 1: the heredoc is not closed"},
		{"heredoc without a body", "a = <<EOT", "line 1: the heredoc is not closed"},
		{"unclosed list", "a = [\n1\n", "line 1: the expression is not closed"},
		{"wrong bracket", "a = [1}\n", "line 1: the expression is not closed"},
		{"no value", "a =\nb = 1", "line 1: a has no value"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(c.text)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Parse(%q) error = %v, want %q", c.text, err, c.want)
			}
		})
	}
}
