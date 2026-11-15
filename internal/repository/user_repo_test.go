package repository

import "testing"

func TestNormalizeEmail(t *testing.T) {
	tests := []struct {
		name  string
		email string
		want  string
	}{
		{name: "already normalized", email: "user@example.com", want: "user@example.com"},
		{name: "upper case", email: "User@Example.COM", want: "user@example.com"},
		{name: "surrounding spaces", email: "  user@example.com\t\n", want: "user@example.com"},
		{name: "spaces and case", email: " USER@example.com ", want: "user@example.com"},
		{name: "empty", email: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeEmail(tt.email); got != tt.want {
				t.Errorf("normalizeEmail(%v) = %v, want %q", tt.email, got, tt.want)
			}
		})
	}
}
