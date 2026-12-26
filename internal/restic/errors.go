package restic

import (
	"errors"
	"fmt"

	"github.com/lazybytez/conba/internal/support/precondition"
	"github.com/lazybytez/conba/internal/support/stringutil"
)

// Sentinel errors for classifiable restic failure conditions.
var (
	// ErrRepoNotInitialized indicates the configured restic repository
	// does not exist (or has not been initialised yet) at its location.
	ErrRepoNotInitialized = precondition.New("repository not initialized")

	// ErrRepoLocked indicates restic refused to run because another
	// process holds the repository lock.
	ErrRepoLocked = precondition.New("repository is locked")

	// ErrWrongPassword indicates the configured password does not open the
	// repository.
	ErrWrongPassword = precondition.New("wrong repository password")

	// ErrRepoFormatUnsupported indicates a repository in a format that this
	// restic does not know.
	ErrRepoFormatUnsupported = precondition.New(
		"the installed restic does not support the repository format")

	// ErrSourceUnreadable indicates a backup source path could not be read
	// (does not exist, permission denied) and the target should be skipped
	// rather than counted as a failure.
	ErrSourceUnreadable = errors.New("backup source unreadable")

	// ErrRepoAlreadyInitialized indicates an init attempt against a
	// repository that already exists, which Init treats as a no-op.
	ErrRepoAlreadyInitialized = errors.New("repository already initialized")
)

// Exit codes restic documents for specific failures.
const (
	resticExitNoRepository  = 10
	resticExitLocked        = 11
	resticExitWrongPassword = 12
)

// Known restic stderr patterns, for the failures restic has no exit code for
// and for older versions that always exit with code 1.
const (
	msgRepoNotFound  = "Is there a repository at the following location?"
	msgConfigMissing = "unable to open config file"
	msgRepoUnset     = "Please specify repository location"
	msgAlreadyLocked = "repository is already locked"
	msgWrongPassword = "wrong password or no key found"
	msgRepoFormat    = "unsupported repository version"
	msgAlreadyInit   = "already initialized"
	msgConfigExists  = "config file already exists"
)

// commandError describes a restic call that exited with a non-zero status. It
// matches ErrResticFailed and, when the cause is known, its sentinel error.
type commandError struct {
	command  string
	exitCode int
	stderr   string
}

func (e *commandError) Error() string {
	return fmt.Sprintf("%v: %s exited with code %d: %s",
		ErrResticFailed, e.command, e.exitCode, e.stderr)
}

func (e *commandError) Unwrap() []error {
	kind := classify(e.exitCode, e.stderr)
	if kind == nil {
		return []error{ErrResticFailed}
	}

	return []error{ErrResticFailed, kind}
}

// classify returns the sentinel error for a restic failure, or nil when the
// cause is not known.
func classify(exitCode int, stderr string) error {
	switch exitCode {
	case resticExitNoRepository:
		return ErrRepoNotInitialized
	case resticExitLocked:
		return ErrRepoLocked
	case resticExitWrongPassword:
		return ErrWrongPassword
	}

	switch {
	case stringutil.ContainsAny(stderr, msgAlreadyLocked):
		return ErrRepoLocked
	case stringutil.ContainsAny(stderr, msgWrongPassword):
		return ErrWrongPassword
	case stringutil.ContainsAny(stderr, msgRepoFormat):
		return ErrRepoFormatUnsupported
	case stringutil.ContainsAny(stderr, msgAlreadyInit, msgConfigExists):
		return ErrRepoAlreadyInitialized
	case stringutil.ContainsAny(stderr, msgRepoNotFound, msgConfigMissing, msgRepoUnset):
		return ErrRepoNotInitialized
	default:
		return nil
	}
}
