package observer

import "errors"

var (
	ErrInvalidWorkersCount = errors.New("workers count must be at least 1")
	ErrSubjectClosed       = errors.New("subject is closed")
)
