package irc

import (
	"math"
	"math/big"
	"strings"
)

// Decimal units (KB, MB, GB, TB, PB and the bare letters) are powers of
// 1000 and the IEC spellings (KiB and so on) are powers of 1024, which is
// how most trackers and size filters read them.
var sizeUnits = map[string]int64{
	"": 1, "b": 1, "byte": 1, "bytes": 1,
	"k": 1e3, "kb": 1e3, "m": 1e6, "mb": 1e6, "g": 1e9, "gb": 1e9, "t": 1e12, "tb": 1e12, "pb": 1e15,
	"kib": 1 << 10, "mib": 1 << 20, "gib": 1 << 30, "tib": 1 << 40, "pib": 1 << 50,
}

// ParseSize reads a size such as "1.5 GiB", "700MB", "1,234.5 MB" or a bare
// byte count. It returns false for text it cannot read.
// The arithmetic is exact so large byte counts keep every digit, and a size
// beyond the int64 range saturates at math.MaxInt64 instead of failing.
func ParseSize(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && (isDigit(s[end]) || s[end] == '.' || s[end] == ',') {
		end++
	}
	num, unit := s[:end], asciiLower(strings.TrimSpace(s[end:]))
	mult, ok := sizeUnits[unit]
	if !ok || num == "" {
		return 0, false
	}
	num, ok = normalizeNumber(num)
	if !ok {
		return 0, false
	}
	r, ok := new(big.Rat).SetString(num)
	if !ok {
		return 0, false
	}
	r.Mul(r, new(big.Rat).SetInt64(mult))
	// Round half up: (2n + d) / 2d.
	n := new(big.Int).Lsh(r.Num(), 1)
	n.Add(n, r.Denom())
	n.Div(n, new(big.Int).Lsh(r.Denom(), 1))
	if !n.IsInt64() {
		return math.MaxInt64, true
	}
	return n.Int64(), true
}

// asciiLower lowers A-Z only. The general lower casing would read the
// Kelvin sign as a k and accept a unit nobody typed.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// normalizeNumber turns the digits of a size into plain decimal text.
// Commas are thousands separators, except that a single comma followed by
// one or two digits and no dot ("1,5") is a decimal comma. Anything else
// with a comma is refused rather than guessed.
func normalizeNumber(num string) (string, bool) {
	if !strings.Contains(num, ",") {
		return num, true
	}
	if i := strings.IndexByte(num, ','); strings.Count(num, ",") == 1 && !strings.Contains(num, ".") && len(num)-i-1 <= 2 && i > 0 && len(num)-i-1 > 0 {
		return num[:i] + "." + num[i+1:], true
	}
	whole, frac, _ := strings.Cut(num, ".")
	if strings.Contains(frac, ",") {
		return "", false
	}
	groups := strings.Split(whole, ",")
	if n := len(groups[0]); n < 1 || n > 3 {
		return "", false
	}
	for _, g := range groups[1:] {
		if len(g) != 3 {
			return "", false
		}
	}
	if frac != "" || strings.Contains(num, ".") {
		return strings.Join(groups, "") + "." + frac, true
	}
	return strings.Join(groups, ""), true
}
