package schedule

// SourceError names the configured cinema whose data made a connector fail: a
// single unreadable cinema fails the whole snapshot of its connector.
type SourceError struct {
	// Key is the sync source key of the cinema.
	Key string
	Err error
}

func (e *SourceError) Error() string { return e.Err.Error() }
func (e *SourceError) Unwrap() error { return e.Err }
