package telegram

import "testing"

func TestParseChatID(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{name: "positive", input: "123456789", want: 123456789},
		{name: "negative group", input: "-1001234567890", want: -1001234567890},
		{name: "trimmed whitespace", input: "  42  ", want: 42},
		{name: "trailing letters", input: "123abc", wantErr: true},
		{name: "empty", input: "", wantErr: true},
		{name: "whitespace only", input: "   ", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseChatID(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseChatID(%q) expected error, got %d", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseChatID(%q) unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("parseChatID(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestNewHTTPClient_SetsTimeout(t *testing.T) {
	c := newHTTPClient()
	if c == nil || c.Timeout <= 0 {
		t.Fatalf("expected positive HTTP timeout, got %+v", c)
	}
}
