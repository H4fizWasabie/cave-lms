package app

import "testing"

func TestManualICIsAStrictMyKadOrPassportNumber(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		ic   string
		want bool
	}{
		{"951206085555", true},
		{"000229085555", true},  // 29 Feb 2000 was real
		{"010229085555", false}, // 29 Feb 2001 was not
		{"960229085555", true},  // 29 Feb 1996 was real
		{"951306085555", false}, // month 13
		{"950006085555", false}, // month 00
		{"950431085555", false}, // 31 Apr
		{"951200085555", false}, // day 00
		{"951206005555", false}, // PB 00
		{"951206175555", false}, // PB 17
		{"951206965555", false}, // PB 96
		{"95120608555", false},  // 11 digits
		{"9512060855555", false},
		{"A1234567", true},
		{"A1234", false}, // 5 characters
		{"AB1234", true},
		{"A1234567890123456789", true},
		{"A12345678901234567890", false},
		{"12/34", false},
		{"", false},
	} {
		if got := manualIC(c.ic); got != c.want {
			t.Errorf("manualIC(%q) = %v, want %v", c.ic, got, c.want)
		}
	}
}
