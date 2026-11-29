// Byte-slice entry points: SanitizeBytes and ContainsEmojiBytes, for callers
// that hold raw UTF-8 buffers (network payloads, file chunks) and want no
// string conversion on the common path.
//
// Both scan b in place first (indexEmojiBytes, and isNormalizedBytes when
// whitespace normalization is on); a buffer those find nothing to change in
// costs no allocation. Only a buffer that needs work is converted to a
// string and passed to the string implementation, so the two forms cannot
// drift apart.

package demojify

// SanitizeBytes is the []byte form of [Sanitize]: it applies opts to b and
// returns the result, which holds exactly the bytes Sanitize(string(b), opts)
// would return.
//
// When nothing changes, SanitizeBytes returns b itself, not a copy, so the
// result may alias b; otherwise it returns a newly allocated slice. b is
// never modified. A b that holds no emoji codepoint (and, with
// opts.NormalizeWhitespace, is already normalized) is recognized by a byte
// scan and returned without allocating, so a pipeline whose input is
// usually clean pays only that scan per buffer.
//
// SanitizeBytes is safe for concurrent use. Added in v1.3.0.
func SanitizeBytes(b []byte, opts Options) []byte {
	if (!opts.RemoveEmojis || indexEmojiBytes(b) < 0) &&
		(!opts.NormalizeWhitespace || isNormalizedBytes(b)) {
		return b
	}
	s := string(b)
	out := Sanitize(s, opts)
	if out == s {
		return b
	}
	return []byte(out)
}

// ContainsEmojiBytes is the []byte form of [ContainsEmojiWith]: it reports
// whether [Sanitize] with emoji removal and opts would remove at least one
// codepoint from b. With a zero Options it answers exactly as
// [ContainsEmoji]. It does not allocate when b holds no emoji codepoint, nor
// when opts can keep none (no ScriptAware, AllowedRanges or AllowedEmojis).
//
// ContainsEmojiBytes is safe for concurrent use. Added in v1.3.0.
func ContainsEmojiBytes(b []byte, opts Options) bool {
	if indexEmojiBytes(b) < 0 {
		return false
	}
	if !keepsSome(opts) {
		return true
	}
	return ContainsEmojiWith(string(b), opts)
}
