// Package precondition marks errors that the user has to fix, such as a wrong
// argument or an invalid config, to tell them from failures at run time.
package precondition

import "errors"

type marked struct{ error }

func (m marked) Unwrap() error { return m.error }

// New returns a marked sentinel error with the given text.
func New(text string) error {
	return &sentinel{text: text}
}

type sentinel struct{ text string }

func (s *sentinel) Error() string { return s.text }

// Mark wraps err so that Matches reports true for it.
func Mark(err error) error {
	return marked{err}
}

// Matches reports whether err or an error it wraps is marked.
func Matches(err error) bool {
	var (
		wrapped marked
		created *sentinel
	)

	return errors.As(err, &wrapped) || errors.As(err, &created)
}
