package main

import (
	"strings"
	"testing"
)

func TestReadLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want string
		wantErr  bool
	}{
		{in: "secret password\n", want: "secret password"},
		{in: "secret password\r\n", want: "secret password"},
		{in: "no newline at end", want: "no newline at end"},
		{in: "first line\nsecond line\n", want: "first line"},
		{in: "  keeps spaces  \n", want: "  keeps spaces  "},
		{in: "", wantErr: true},
	}
	for _, tt := range tests {
		got, err := readLine(strings.NewReader(tt.in))
		if tt.wantErr {
			if err == nil {
				t.Errorf("readLine(%q) = %q, want an error", tt.in, got)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("readLine(%q) = %q, %v, want %q", tt.in, got, err, tt.want)
		}
	}
}
