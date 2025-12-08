package httpx

import (
	"strings"
	"testing"
)

func TestValidateHeaderName(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantError bool
		errorMsg  string
	}{
		// Valid header names
		{"simple lowercase", "content-type", false, ""},
		{"simple uppercase", "CONTENT-TYPE", false, ""},
		{"mixed case", "Content-Type", false, ""},
		{"with numbers", "X-Request-ID", false, ""},
		{"with dash", "X-Forwarded-For", false, ""},
		{"with underscore", "X_Custom_Header", false, ""},
		{"with dot", "X.Custom.Header", false, ""},
		{"with all valid special chars", "!#$%&'*+-.0123456789ABCXYZ^_`abcxyz|~", false, ""},
		{"exclamation", "X-Custom!", false, ""},
		{"hash", "X-Custom#", false, ""},
		{"dollar", "X-Custom$", false, ""},
		{"percent", "X-Custom%", false, ""},
		{"ampersand", "X-Custom&", false, ""},
		{"single quote", "X-Custom'", false, ""},
		{"asterisk", "X-Custom*", false, ""},
		{"plus", "X-Custom+", false, ""},
		{"caret", "X-Custom^", false, ""},
		{"backtick", "X-Custom`", false, ""},
		{"pipe", "X-Custom|", false, ""},
		{"tilde", "X-Custom~", false, ""},

		// Invalid header names
		{"empty", "", true, "cannot be empty"},
		{"with space", "X Custom", true, "invalid character"},
		{"with colon", "X-Custom:", true, "invalid character"},
		{"with semicolon", "X-Custom;", true, "invalid character"},
		{"with comma", "X-Custom,", true, "invalid character"},
		{"with equals", "X-Custom=", true, "invalid character"},
		{"with opening paren", "X-Custom(", true, "invalid character"},
		{"with closing paren", "X-Custom)", true, "invalid character"},
		{"with opening bracket", "X-Custom[", true, "invalid character"},
		{"with closing bracket", "X-Custom]", true, "invalid character"},
		{"with opening brace", "X-Custom{", true, "invalid character"},
		{"with closing brace", "X-Custom}", true, "invalid character"},
		{"with slash", "X-Custom/", true, "invalid character"},
		{"with backslash", "X-Custom\\", true, "invalid character"},
		{"with question mark", "X-Custom?", true, "invalid character"},
		{"with at sign", "X-Custom@", true, "invalid character"},
		{"with less than", "X-Custom<", true, "invalid character"},
		{"with greater than", "X-Custom>", true, "invalid character"},
		{"with quote", "X-Custom\"", true, "invalid character"},
		{"with tab", "X-Custom\t", true, "invalid character"},
		{"with newline", "X-Custom\n", true, "invalid character"},
		{"with carriage return", "X-Custom\r", true, "invalid character"},
		{"with null byte", "X-Custom\x00", true, "invalid character"},
		{"starting with space", " X-Custom", true, "invalid character"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateHeaderName(tt.input)
			if tt.wantError {
				if err == nil {
					t.Errorf("ValidateHeaderName(%q) expected error, got nil", tt.input)
					return
				}
				// Check error type
				headerErr, ok := err.(*HeaderError)
				if !ok {
					t.Errorf("ValidateHeaderName(%q) error type = %T, want *HeaderError", tt.input, err)
					return
				}
				if headerErr.Type != ErrorTypeValidation {
					t.Errorf("ValidateHeaderName(%q) error type = %v, want %v", tt.input, headerErr.Type, ErrorTypeValidation)
				}
				if tt.errorMsg != "" && !strings.Contains(err.Error(), tt.errorMsg) {
					t.Errorf("ValidateHeaderName(%q) error = %q, want to contain %q", tt.input, err.Error(), tt.errorMsg)
				}
			} else {
				if err != nil {
					t.Errorf("ValidateHeaderName(%q) unexpected error: %v", tt.input, err)
				}
			}
		})
	}
}

func TestValidateHeaderValue(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantError bool
		errorMsg  string
	}{
		// Valid header values
		{"empty", "", false, ""},
		{"simple text", "application/json", false, ""},
		{"with spaces", "text/html; charset=utf-8", false, ""},
		{"with numbers", "max-age=3600", false, ""},
		{"with special chars", "Bearer abc123!@#$%^&*()_+-=[]{}|;:,.<>?", false, ""},
		{"with tabs", "value\twith\ttabs", false, ""},
		{"multiple spaces", "value  with   spaces", false, ""},
		{"leading space", " value", false, ""},
		{"trailing space", "value ", false, ""},
		{"high bytes (latin-1)", "caf\xE9", false, ""}, // café in Latin-1
		{"all printable ascii", "!\"#$%&'()*+,-./0123456789:;<=>?@ABCXYZ[\\]^_`abcxyz{|}~", false, ""},
		{"unicode (UTF-8)", "日本語", false, ""}, // Japanese characters
		{"emoji", "🔒", false, ""},

		// Invalid header values - CRLF injection (CRITICAL SECURITY)
		{"with LF", "value\ninjection", true, "CRLF"},
		{"with CR", "value\rinjection", true, "CRLF"},
		{"with CRLF", "value\r\ninjection", true, "CRLF"},
		{"CRLF header injection", "value\r\nX-Injected: evil", true, "CRLF"},
		{"multiple CRLF", "value\r\n\r\nHTTP/1.1 200 OK", true, "CRLF"},
		{"LF only at start", "\nvalue", true, "CRLF"},
		{"CR only at start", "\rvalue", true, "CRLF"},
		{"LF only at end", "value\n", true, "CRLF"},
		{"CR only at end", "value\r", true, "CRLF"},

		// Invalid header values - control characters
		{"with null byte", "value\x00", true, "control character"},
		{"with bell", "value\x07", true, "control character"},
		{"with backspace", "value\x08", true, "control character"},
		{"with vertical tab", "value\x0B", true, "control character"},
		{"with form feed", "value\x0C", true, "control character"},
		{"with escape", "value\x1B", true, "control character"},
		{"with delete", "value\x7F", true, "control character"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateHeaderValue(tt.input)
			if tt.wantError {
				if err == nil {
					t.Errorf("ValidateHeaderValue(%q) expected error, got nil", tt.input)
					return
				}
				// Check error type
				headerErr, ok := err.(*HeaderError)
				if !ok {
					t.Errorf("ValidateHeaderValue(%q) error type = %T, want *HeaderError", tt.input, err)
					return
				}
				if headerErr.Type != ErrorTypeValidation {
					t.Errorf("ValidateHeaderValue(%q) error type = %v, want %v", tt.input, headerErr.Type, ErrorTypeValidation)
				}
				if tt.errorMsg != "" && !strings.Contains(err.Error(), tt.errorMsg) {
					t.Errorf("ValidateHeaderValue(%q) error = %q, want to contain %q", tt.input, err.Error(), tt.errorMsg)
				}
			} else {
				if err != nil {
					t.Errorf("ValidateHeaderValue(%q) unexpected error: %v", tt.input, err)
				}
			}
		})
	}
}

func TestValidateHeader(t *testing.T) {
	tests := []struct {
		name      string
		hdrName   string
		hdrValue  string
		wantError bool
		wantField string // expected Field value in error
	}{
		// Valid headers
		{"valid simple", "Content-Type", "application/json", false, ""},
		{"valid with spaces", "User-Agent", "Mozilla/5.0 (Windows)", false, ""},
		{"valid empty value", "X-Custom", "", false, ""},

		// Invalid name
		{"invalid name - space", "X Custom", "value", true, "X Custom"},
		{"invalid name - empty", "", "value", true, ""},
		{"invalid name - colon", "X-Custom:", "value", true, "X-Custom:"},

		// Invalid value
		{"invalid value - CRLF", "X-Custom", "value\r\ninjection", true, "X-Custom"},
		{"invalid value - LF", "Host", "example.com\ninjected", true, "Host"},
		{"invalid value - null", "X-Custom", "value\x00", true, "X-Custom"},

		// Combined invalid (name checked first)
		{"both invalid - name fails first", "X Custom", "value\r\n", true, "X Custom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateHeader(tt.hdrName, tt.hdrValue)
			if tt.wantError {
				if err == nil {
					t.Errorf("ValidateHeader(%q, %q) expected error, got nil", tt.hdrName, tt.hdrValue)
					return
				}
				// Check error type
				headerErr, ok := err.(*HeaderError)
				if !ok {
					t.Errorf("ValidateHeader(%q, %q) error type = %T, want *HeaderError", tt.hdrName, tt.hdrValue, err)
					return
				}
				if headerErr.Type != ErrorTypeValidation {
					t.Errorf("ValidateHeader(%q, %q) error type = %v, want %v", tt.hdrName, tt.hdrValue, headerErr.Type, ErrorTypeValidation)
				}
				// Check field is set correctly
				if tt.wantField != "" && headerErr.Field != tt.wantField {
					t.Errorf("ValidateHeader(%q, %q) error.Field = %q, want %q", tt.hdrName, tt.hdrValue, headerErr.Field, tt.wantField)
				}
			} else {
				if err != nil {
					t.Errorf("ValidateHeader(%q, %q) unexpected error: %v", tt.hdrName, tt.hdrValue, err)
				}
			}
		})
	}
}

func TestIsTokenChar(t *testing.T) {
	// Test all valid token characters
	validChars := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!#$%&'*+-.^_`|~"
	for _, ch := range validChars {
		if !isTokenChar(ch) {
			t.Errorf("isTokenChar(%q) = false, want true", ch)
		}
	}

	// Test some invalid characters
	invalidChars := " \t\n\r():,;/<=>?@[\\]{}\"" // HTTP separators and control chars
	for _, ch := range invalidChars {
		if isTokenChar(ch) {
			t.Errorf("isTokenChar(%q) = true, want false", ch)
		}
	}
}

func TestIsValidHeaderValueChar(t *testing.T) {
	// Test visible ASCII (VCHAR)
	for r := rune(0x21); r <= 0x7E; r++ {
		if !isValidHeaderValueChar(r) {
			t.Errorf("isValidHeaderValueChar(%q/0x%02X) = false, want true (VCHAR)", r, r)
		}
	}

	// Test space and tab
	if !isValidHeaderValueChar(' ') {
		t.Error("isValidHeaderValueChar(' ') = false, want true")
	}
	if !isValidHeaderValueChar('\t') {
		t.Error("isValidHeaderValueChar('\\t') = false, want true")
	}

	// Test high bytes (obs-text 0x80-0xFF)
	for r := rune(0x80); r <= 0xFF; r++ {
		if !isValidHeaderValueChar(r) {
			t.Errorf("isValidHeaderValueChar(0x%02X) = false, want true (obs-text)", r)
		}
	}

	// Test unicode (beyond 0xFF) - should be allowed for modern use cases
	unicodeChars := []rune{'日', '本', '語', '🔒'}
	for _, r := range unicodeChars {
		if !isValidHeaderValueChar(r) {
			t.Errorf("isValidHeaderValueChar(%q/U+%04X) = false, want true (unicode)", r, r)
		}
	}

	// Test forbidden characters - control characters including CR and LF
	forbiddenChars := []rune{
		0x00, 0x01, 0x02, 0x07, 0x08, // null, control chars
		'\r', '\n',                   // CRLF - CRITICAL
		0x0B, 0x0C, 0x0E, 0x1F, 0x7F, // other control chars, DEL
	}
	for _, r := range forbiddenChars {
		if isValidHeaderValueChar(r) {
			t.Errorf("isValidHeaderValueChar(0x%02X) = true, want false (control char)", r)
		}
	}
}

// Benchmark tests to ensure validation is performant
func BenchmarkValidateHeaderName(b *testing.B) {
	name := "X-Forwarded-For"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ValidateHeaderName(name)
	}
}

func BenchmarkValidateHeaderValue(b *testing.B) {
	value := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ValidateHeaderValue(value)
	}
}

func BenchmarkValidateHeader(b *testing.B) {
	name := "User-Agent"
	value := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ValidateHeader(name, value)
	}
}
