package irc

import (
	"math"
	"strconv"
	"strings"
)

var sizeUnits = map[string]float64{
	"": 1, "b": 1, "byte": 1, "bytes": 1,
	"kb": 1 << 10, "kib": 1 << 10,
	"mb": 1 << 20, "mib": 1 << 20,
	"gb": 1 << 30, "gib": 1 << 30,
	"tb": 1 << 40, "tib": 1 << 40,
}

// ParseSize reads a size such as "1.5 GiB", "700MB", "1,234.5 MB" or a bare
// byte count. Every unit is 1024 based because trackers write KB and GB
// while meaning the binary size. It returns false for text it cannot read.
func ParseSize(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && (isDigit(s[end]) || s[end] == '.' || s[end] == ',') {
		end++
	}
	num, unit := s[:end], strings.ToLower(strings.TrimSpace(s[end:]))
	mult, ok := sizeUnits[unit]
	if !ok || num == "" || !validGrouping(num) {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(num, ",", ""), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return 0, false
	}
	v := math.Round(f * mult)
	if v >= math.MaxInt64 {
		return 0, false
	}
	return int64(v), true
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
