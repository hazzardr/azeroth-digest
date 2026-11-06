package cli

import "testing"

func TestParseBaseURL(t *testing.T) {
	tests := []struct {
		raw, want string
		ok        bool
	}{
		{"", "http://localhost:8080", true},
		{"https://azdg.bricloud.net/", "https://azdg.bricloud.net", true},
		{"https://azdg.bricloud.net/app", "", false}, // routes live at the root
		{"ftp://azdg.bricloud.net", "", false},
		{"azdg.bricloud.net", "", false},
	}
	for _, tt := range tests {
		got, err := parseBaseURL(tt.raw, "8080")
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("parseBaseURL(%q) = %q, %v; want %q, ok=%v", tt.raw, got, err, tt.want, tt.ok)
		}
	}
}
