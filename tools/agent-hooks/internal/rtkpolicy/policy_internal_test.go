package rtkpolicy

import "testing"

func TestWindowsPathWithSlashesConvertsOnlyDriveRootedPaths(t *testing.T) {
	cases := map[string]string{
		`C:\`:             `C:/`,
		`C:/folder\file`:  `C:/folder/file`,
		`C:relative\file`: `C:relative\file`,
		`7:\folder\file`:  `7:\folder\file`,
	}
	for path, want := range cases {
		if got := windowsPathWithSlashes(path); got != want {
			t.Errorf("windowsPathWithSlashes(%q) = %q; want %q", path, got, want)
		}
	}
}
