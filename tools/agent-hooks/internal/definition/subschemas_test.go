package definition

import "testing"

func TestSubschemasFollowsEachLocalReferenceOnce(t *testing.T) {
	root := map[string]any{
		"$defs": map[string]any{"shared": map[string]any{"title": "shared"}},
		"allOf": []any{map[string]any{"$ref": "#/$defs/shared"}, map[string]any{"$ref": "#/$defs/shared"}},
	}
	visits := 0
	for _, schema := range subschemas(root, root) {
		if schema["title"] == "shared" {
			visits++
		}
	}
	if visits != 1 {
		t.Errorf("shared schema visited %d times, want once", visits)
	}
}
