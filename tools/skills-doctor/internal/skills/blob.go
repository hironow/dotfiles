package skills

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // G505: git names a blob by its SHA-1.
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
)

// BlobIDs returns the names git could have for this content: the content as it
// is, and with LF for CRLF, which is what the repository holds when a checkout
// with core.autocrlf wrote the file.
func BlobIDs(data []byte) []string {
	ids := []string{blobID(data)}
	if lf := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")); len(lf) != len(data) {
		ids = append(ids, blobID(lf))
	}
	return ids
}

func blobID(data []byte) string {
	h := sha1.New() //nolint:gosec // G401: git names a blob by its SHA-1.
	h.Write([]byte("blob " + strconv.Itoa(len(data)) + "\x00"))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// writtenByUse are folders that using a skill creates in it.
var writtenByUse = map[string]bool{".git": true, "__pycache__": true, ".remember": true}

// Unpublished returns the files, by path relative to the skill, whose content
// is in none of the repositories. published holds the object ids of each.
func Unpublished(files map[string][]string, published []map[string]bool) []string {
	var out []string
	for name, ids := range files {
		if slices.ContainsFunc(strings.Split(name, "/"), func(s string) bool { return writtenByUse[s] }) {
			continue
		}
		known := slices.ContainsFunc(published, func(repo map[string]bool) bool {
			return slices.ContainsFunc(ids, func(id string) bool { return repo[id] })
		})
		if !known {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}
