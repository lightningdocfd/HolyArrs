package irc

import (
	"math"
	"math/big"
	"strings"
)

var sizeUnits = map[string]int64{
	"": 1, "b": 1, "byte": 1, "bytes": 1,
	"kb": 1 << 10, "kib": 1 << 10,
	"mb": 1 << 20, "mib": 1 << 20,
	"gb": 1 << 30, "gib": 1 << 30,
	"tb": 1 << 40, "tib": 1 << 40,
}

// ParseSize reads a size such as "1.5 GiB", "700MB", "1,234.5 MB" or a bare
// byte count. Every unit is 1024 based because trackers write KB and GB
// while meaning the binary size. It returns false for text it cannot read.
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
	if !ok || num == "" || !validGrouping(num) {
		return 0, false
	}
	r, ok := new(big.Rat).SetString(strings.ReplaceAll(num, ",", ""))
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

// validGrouping accepts commas only as thousands separators in the whole
// part, so "1,5" is refused instead of silently read as fifteen.
func validGrouping(num string) bool {
	whole, _, _ := strings.Cut(num, ".")
	if strings.Contains(num[len(whole):], ",") {
		return false
	}
	if !strings.Contains(whole, ",") {
		return true
	}
	groups := strings.Split(whole, ",")
	if n := len(groups[0]); n < 1 || n > 3 {
		return false
	}
	for _, g := range groups[1:] {
		if len(g) != 3 {
			return false
		}
	}
	return true
}
