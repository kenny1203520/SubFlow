package domain

// ImportRecord remembers which file row produced a ledger record, so that
// importing the same file again does not create it a second time.
type ImportRecord struct {
	ID          string
	GroupID     string
	Fingerprint string
	Kind        string
	RecordID    string
}
