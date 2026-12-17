//go:build !windows && !plan9

// isLinkLoop for systems that report a link loop as ELOOP. Each system has its
// own error for it and the standard library has no common one.

package demojify

import (
	"errors"
	"syscall"
)

// isLinkLoop reports whether err means that a link leads back to itself.
func isLinkLoop(err error) bool {
	return errors.Is(err, syscall.ELOOP)
}
