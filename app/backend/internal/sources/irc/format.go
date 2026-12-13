package irc

// StripFormatting removes mIRC style control codes so announce patterns see
// plain text. Colour codes swallow their digits, which would otherwise glue
// onto the next word.
func StripFormatting(s string) string {
	clean := true
	for i := 0; i < len(s); i++ {
		if isFormatByte(s[i]) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == 0x03:
			i = skipColour(s, i)
		case isFormatByte(c):
		default:
			out = append(out, c)
		}
	}
	return string(out)
}

func isFormatByte(c byte) bool {
	switch c {
	case 0x02, 0x03, 0x0F, 0x11, 0x16, 0x1D, 0x1E, 0x1F:
		return true
	}
	return false
}

// skipColour returns the index of the last byte of the colour code that
// starts at i: up to two foreground digits, then optionally a comma and up
// to two background digits. A background only follows a foreground, as in
// the usual mIRC grammar, so "\x03,5" removes just the control byte and the
// ",5" stays as text; otherwise a title could lose a leading ",5".
// A comma not followed by a digit is text too.
func skipColour(s string, i int) int {
	j := i + 1
	fg := j
	j = skipDigits(s, j, 2)
	if j > fg && j < len(s) && s[j] == ',' && j+1 < len(s) && isDigit(s[j+1]) {
		j = skipDigits(s, j+1, 2)
	}
	return j - 1
}

func skipDigits(s string, j, limit int) int {
	for n := 0; n < limit && j < len(s) && isDigit(s[j]); n++ {
		j++
	}
	return j
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
