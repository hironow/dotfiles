package status

// Unread is a file of an install that is there and that the reader could not
// read, with the reason. A file that was never written is not one of these:
// its absence carries its own meaning, and a reader that mixes the two names
// the wrong cure.
type Unread struct {
	Path, Reason string
}

// Unreadable turns the files that could not be read into doubts. Each line
// names the file and the reason, because nothing else about that install is
// known.
func Unreadable(files []Unread) (lines []Line) {
	for _, file := range files {
		lines = append(lines, doubt("%s is there and could not be read: %s", file.Path, file.Reason))
	}
	return lines
}
