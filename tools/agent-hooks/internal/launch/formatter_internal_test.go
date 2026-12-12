package launch

import (
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/ir"
)

type formatterProbe struct {
	Machine
	files []string
}

func (m *formatterProbe) IsRegularFile(path string) bool {
	m.files = append(m.files, path)
	return false
}

func TestFormatterProbesOnlySupportedFiles(t *testing.T) {
	m := &formatterProbe{}
	for _, path := range []string{"notes.md", "main.go"} {
		formatterHook(ir.Call{Fields: map[string]ir.Value{
			ir.FieldFilePath: {Text: path, IsString: true},
		}}, m)
	}
	if len(m.files) != 1 || m.files[0] != "main.go" {
		t.Fatalf("regular-file probes: %v", m.files)
	}
}
