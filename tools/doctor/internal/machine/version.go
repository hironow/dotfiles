package machine

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Version is the version that a tool which worked says it has, or nothing.
func (a Answer) Version() string {
	return regexp.MustCompile(`\d+\.\d+\.\d+`).FindString(a.Said())
}

// CompareVersions is -1 when a is older than b, 0 when both are the same, and
// 1 when a is newer. Both hold nothing but numbers with dots between them.
func CompareVersions(a, b string) int { return slices.Compare(numbers(a), numbers(b)) }

func numbers(version string) []int {
	var numbers []int
	for part := range strings.SplitSeq(version, ".") {
		number, _ := strconv.Atoi(part) // the caller lets only digits through
		numbers = append(numbers, number)
	}
	return numbers
}
