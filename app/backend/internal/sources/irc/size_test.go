package irc

import "testing"

func TestParseSize(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"1.5 GiB", 1610612736, true},
		{"700MB", 700000000, true},
		{"1,234.5 MB", 1234500000, true},
		{"1048576", 1048576, true},
		{"1.5 gb", 1500000000, true},
		{"  2 TB ", 2000000000000, true},
		{"10 KiB", 10240, true},
		{"512 bytes", 512, true},
		{"0", 0, true},
		{"1,5 GB", 1500000000, true},
		{"1,5.5 GB", 0, false},
		{"1 PB", 1000000000000000, true},
		{"1 PiB", 1125899906842624, true},
		{"2 K", 2000, true},
		{"3 m", 3000000, true},
		{"1 KiB", 1024, true},
		{"1,23 MB", 1230000, true},
		{"12,3456 MB", 0, false},
		{"1.2.3 GB", 0, false},
		{"abc", 0, false},
		{"", 0, false},
		{"5 parsecs", 0, false},
		{"-5 MB", 0, false},
		{"99999999999999 TB", 9223372036854775807, true},
		{"1e3 MB", 0, false},
	}
	for _, tc := range tests {
		got, ok := ParseSize(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseSize(%q) = %d,%v want %d,%v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
