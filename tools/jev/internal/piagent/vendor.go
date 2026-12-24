package piagent

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// vendoredVersion matches the line that records which rtk a vendored extension
// came from.
func vendoredVersion() *regexp.Regexp {
	return regexp.MustCompile(`Vendored from rtk \d+\.\d+\.\d+`)
}

// VendoredVersion is the rtk version a vendored extension records, or an empty
// string when it records none.
func VendoredVersion(text string) string {
	found := regexp.MustCompile(`Vendored from rtk (\d+\.\d+\.\d+)`).FindStringSubmatch(text)
	if found == nil {
		return ""
	}
	return found[1]
}

// Vendored is the new vendored extension: our own header with the version
// moved on, and the upstream file below the sentinel, verbatim.
//
// The version line must be there exactly once. Writing a new body under a
// header that still names the old version would leave the record wrong, and
// nothing else would notice.
func Vendored(current, version, upstream string) (string, error) {
	header, _, found := strings.Cut(current, VendoredSentinel)
	if !found {
		return "", fmt.Errorf("the vendored file has no %q line",
			strings.TrimRight(VendoredSentinel, "\r\n"))
	}
	switch len(vendoredVersion().FindAllString(header, -1)) {
	case 1:
	case 0:
		return "", errors.New("the vendored file's header records no rtk version")
	default:
		return "", errors.New("the vendored file's header records more than one rtk version")
	}
	header = vendoredVersion().ReplaceAllString(header, "Vendored from rtk "+version)
	return header + VendoredSentinel + upstream, nil
}
