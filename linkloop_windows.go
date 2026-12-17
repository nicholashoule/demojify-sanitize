// isLinkLoop for Windows, whose error for a link loop the standard library does
// not map to syscall.ELOOP.

package demojify

import (
	"errors"
	"syscall"
)

// errorCantResolveFilename is ERROR_CANT_RESOLVE_FILENAME.
const errorCantResolveFilename syscall.Errno = 1921

// isLinkLoop reports whether err means that a link leads back to itself.
func isLinkLoop(err error) bool {
	return errors.Is(err, errorCantResolveFilename)
}
