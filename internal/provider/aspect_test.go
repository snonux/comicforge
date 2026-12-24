package provider

import "testing"

func TestParseAspectRatio(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		in    string
		w, h  int
		valid bool
	}{
		{"16:9", 16, 9, true},
		{" 2:3\n", 2, 3, true},
		{"", 0, 0, false},
		{"16", 0, 0, false},
		{"16x9", 0, 0, false},
		{"0:9", 0, 0, false},
		{"16:-9", 0, 0, false},
		{"1:2:3", 0, 0, false},
		{"2 : 3", 0, 0, false}, // sent to the APIs as is, so it must already be exact
	} {
		w, h, err := ParseAspectRatio(tt.in)
		if w != tt.w || h != tt.h || (err == nil) != tt.valid {
			t.Errorf("ParseAspectRatio(%q) = %d, %d, %v; want %d, %d, valid = %t", tt.in, w, h, err, tt.w, tt.h, tt.valid)
		}
	}
}
