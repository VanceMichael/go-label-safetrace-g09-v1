package worker

import "errors"

var (
	ErrInvalidTask   = errors.New("worker: invalid task")
	ErrDuplicateTask = errors.New("worker: duplicate task")
	ErrMissingTask   = errors.New("worker: missing task")
	ErrTaskRunning   = errors.New("worker: task already running")
)
