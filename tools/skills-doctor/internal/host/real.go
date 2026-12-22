package host

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// maxLinks is how many links one path may have before it counts as a loop.
const maxLinks = 255

var (
	errShare = errors.New("leads to a network share")
	// ErrTooWide is why a folder is not walked.
	ErrTooWide = errors.New("leads to a filesystem root, the home folder or a network share")
)

// Real returns the path of name with every link in it resolved.
// filepath.EvalSymlinks is not enough: Go does not count a Windows junction as
// a symbolic link, and only looking at a network share connects to it. Real
// gives an error for a share and does not look.
func Real(name string) (string, error) {
	full, err := filepath.Abs(name)
	if err != nil {
		return "", fmt.Errorf("no absolute path: %w", err)
	}
	done, rest, err := split(full)
	if err != nil {
		return "", err
	}
	for links := 0; len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		if part == ".." {
			done = filepath.Dir(done)
			continue
		}
		next := filepath.Join(done, part)
		info, err := os.Lstat(next)
		if err != nil {
			return "", fmt.Errorf("follow a link: %w", err)
		}
		if info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
			done = next
			continue
		}
		target, err := os.Readlink(next)
		if err != nil {
			if info.Mode()&fs.ModeSymlink != 0 {
				return "", fmt.Errorf("follow a link: %w", err)
			}
			done = next // irregular and no junction: a file kept in the cloud, for one
			continue
		}
		if links++; links > maxLinks {
			return "", errors.New("too many links")
		}
		root, more, err := split(target)
		if err != nil {
			return "", err
		}
		switch {
		case root == "":
		case filepath.VolumeName(root) == "": // Windows: a root on the same drive
			done = filepath.VolumeName(done) + root
		default:
			done = root
		}
		rest = append(more, rest...)
	}
	real, err := filepath.EvalSymlinks(done) // no link is left; this spells a Windows path in full
	if err != nil {
		return "", fmt.Errorf("follow a link: %w", err)
	}
	return real, nil
}

// split cuts a path into its root, "" for a relative one, and its parts.
func split(name string) (root string, parts []string, err error) {
	if strings.HasPrefix(filepath.ToSlash(name), "//") {
		return "", nil, errShare
	}
	rest := name[len(filepath.VolumeName(name)):]
	if rest != "" && os.IsPathSeparator(rest[0]) {
		root = filepath.VolumeName(name) + string(filepath.Separator)
	}
	for part := range strings.SplitSeq(filepath.ToSlash(rest), "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	return root, parts, nil
}
