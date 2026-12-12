package shardcheck

// OutcomeElements preserves the presence of each result marker, including conflicting markers.
type OutcomeElements struct {
	Failure *struct{} `xml:"failure"`
	Error   *struct{} `xml:"error"`
	Skipped *struct{} `xml:"skipped"`
}

// Outcome keeps failure ahead of error, then skipped, independently of XML element order.
func (c OutcomeElements) Outcome() string {
	switch {
	case c.Failure != nil:
		return "failed"
	case c.Error != nil:
		return "error"
	case c.Skipped != nil:
		return "skipped"
	default:
		return "passed"
	}
}
