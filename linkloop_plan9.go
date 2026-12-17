// isLinkLoop for Plan 9, which has no symbolic links.

package demojify

// isLinkLoop reports whether err means that a link leads back to itself.
func isLinkLoop(error) bool {
	return false
}
