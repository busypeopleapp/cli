// Package exitcode lists the exit codes of bp, the same for every command.
package exitcode

import "net/http"

// The exit codes of bp. Scripts rely on them: never renumber one.
const (
	// OK is a success.
	OK = 0
	// Failure is any error without a code of its own.
	Failure = 1
	// Usage is a wrong command line: unknown flag, missing argument.
	Usage = 2
	// Unauthenticated is a missing or expired session.
	Unauthenticated = 3
	// NotFound is an object that does not exist.
	NotFound = 4
	// Forbidden is an action the session may not do.
	Forbidden = 5
	// Conflict is a change that conflicts with the server's state.
	Conflict = 6
	// ServerTooOld is a server older than what the command needs.
	ServerTooOld = 7
)

// Error is an error that exits with its own code. It satisfies
// urfave/cli's ExitCoder, so the root command keeps its code.
type Error struct {
	Code int
	Err  error
}

// New returns err with an exit code; nil when err is nil.
func New(code int, err error) error {
	if err == nil {
		return nil
	}
	return &Error{Code: code, Err: err}
}

// Error returns the message of the wrapped error.
func (e *Error) Error() string {
	return e.Err.Error()
}

// Unwrap returns the wrapped error.
func (e *Error) Unwrap() error {
	return e.Err
}

// ExitCode returns the exit code.
func (e *Error) ExitCode() int {
	return e.Code
}

// ForStatus returns the exit code of an HTTP status the server answered:
// 401 Unauthenticated, 403 Forbidden, 404 and 410 NotFound, 409 and 412
// Conflict, 426 ServerTooOld, OK for 2xx and 3xx, Error otherwise.
func ForStatus(status int) int {
	switch {
	case status == http.StatusUnauthorized:
		return Unauthenticated
	case status == http.StatusForbidden:
		return Forbidden
	case status == http.StatusNotFound, status == http.StatusGone:
		return NotFound
	case status == http.StatusConflict, status == http.StatusPreconditionFailed:
		return Conflict
	case status == http.StatusUpgradeRequired:
		return ServerTooOld
	case status >= 200 && status < 400:
		return OK
	default:
		return Failure
	}
}
