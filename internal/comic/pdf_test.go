package comic

import "testing"

func TestIsDINA4ClassPDFPresentation(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"print", true},
		{"PRINT", true},
		{" book ", true},
		{"book", true},
		{"none", false},
		{"", false},
		{"fullbleed", false},
	}
	for _, tt := range tests {
		if got := IsDINA4ClassPDFPresentation(tt.in); got != tt.want {
			t.Errorf("IsDINA4ClassPDFPresentation(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
