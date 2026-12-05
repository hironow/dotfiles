package doctor

import (
	"strings"
	"testing"
)

func TestParseBaselineRequiresFeatureVersion(t *testing.T) {
	const data = `{
	 "checked": "2030-01-01", "reviewBy": "2030-03-01",
	 "policies": [
		{"name":"cnsa-1.0","statement":"fixture","checked":"2030-01-01","source":"fixture"},
		{"name":"chrome-p256-ca-distrust","statement":"fixture","checked":"2030-01-01","source":"fixture"}
	 ],
	 "tools": [
		{"tool":"openssh","since":"1","source":"fixture"},
		{"tool":"openssl","since":"1","source":"fixture"},
		{"tool":"go","feature":"fixture","source":"fixture"},
		{"tool":"gnupg","since":"1","source":"fixture"}
	 ]
	}`
	if _, err := parseBaseline([]byte(data)); err == nil || !strings.Contains(err.Error(), `"go"`) {
		t.Errorf("row without a feature version: want an error identifying go, got %v", err)
	}
}
