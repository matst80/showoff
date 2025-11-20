package httpx

import (
	"strings"
)

// ValidateHeaderName validates that a header name is RFC 7230 compliant.
// RFC 7230 defines header names as tokens consisting of specific allowed characters.
//
// Valid characters: A-Z a-z 0-9 ! # $ % & ' * + - . ^ _ ` | ~
// Invalid: Control characters, spaces, separators like ():,;/<=>?@[\]{}
//
// Returns a ValidationError if the name is invalid.
func ValidateHeaderName(name string) error {
	if name == "" {
		return NewValidationError("header name cannot be empty", name, nil)
	}

	// Check each character is a valid token character per RFC 7230
	for i, ch := range name {
		if !isTokenChar(ch) {
			return NewValidationError(
				"header name contains invalid character",
				name,
				nil,
			)
		}
		// Additional check: first character position
		if i == 0 && !isTokenChar(ch) {
			return NewValidationError(
				"header name must start with valid token character",
				name,
				nil,
			)
		}
	}

	return nil
}

// ValidateHeaderValue validates that a header value is safe and RFC 7230 compliant.
// Specifically checks for CRLF injection attacks and validates allowed characters.
//
// RFC 7230 allows:
// - Visible ASCII characters (0x21-0x7E)
// - Horizontal tabs (0x09)
// - Spaces (0x20)
// - Obsolete text (0x80-0xFF) - high bytes for international characters
//
// Forbidden:
// - CR (0x0D) and LF (0x0A) to prevent header injection
// - Other control characters
//
// Returns a ValidationError if the value is invalid.
func ValidateHeaderValue(value string) error {
	// Empty values are allowed in HTTP
	if value == "" {
		return nil
	}

	// Check for CRLF injection - CRITICAL SECURITY CHECK
	if strings.ContainsAny(value, "\r\n") {
		return NewValidationError(
			"header value contains CRLF characters (potential injection attack)",
			"",
			nil,
		)
	}

	// Validate characters per RFC 7230
	for _, ch := range value {
		if !isValidHeaderValueChar(ch) {
			return NewValidationError(
				"header value contains invalid control character",
				"",
				nil,
			)
		}
	}

	return nil
}

// isTokenChar returns true if the rune is a valid RFC 7230 token character.
// Token chars: A-Z a-z 0-9 ! # $ % & ' * + - . ^ _ ` | ~
func isTokenChar(r rune) bool {
	// Letters and digits
	if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
		return true
	}

	// Special token characters
	switch r {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}

	return false
}

// isValidHeaderValueChar returns true if the rune is allowed in header values per RFC 7230.
// Allows: VCHAR (0x21-0x7E), SP (0x20), HTAB (0x09), obs-text (0x80-0xFF)
// Forbids: CR (0x0D), LF (0x0A), other control characters (0x00-0x08, 0x0B-0x0C, 0x0E-0x1F, 0x7F)
func isValidHeaderValueChar(r rune) bool {
	// Visible ASCII characters (VCHAR)
	if r >= 0x21 && r <= 0x7E {
		return true
	}

	// Space and horizontal tab
	if r == 0x20 || r == 0x09 {
		return true
	}

	// Obsolete text (high bytes for international characters)
	// RFC 7230 allows these for compatibility
	if r >= 0x80 && r <= 0xFF {
		return true
	}

	// Extended unicode (beyond 0xFF) - be permissive for modern use cases
	// Many modern servers accept UTF-8 in header values
	if r > 0xFF {
		return true
	}

	// All control characters forbidden (includes CR, LF)
	return false
}

// ValidateHeader validates both the name and value of a header.
// This is a convenience function that combines name and value validation.
// Returns the first validation error encountered, or nil if both are valid.
func ValidateHeader(name, value string) error {
	if err := ValidateHeaderName(name); err != nil {
		return err
	}
	if err := ValidateHeaderValue(value); err != nil {
		// Add field context to value errors
		if he, ok := err.(*HeaderError); ok {
			he.Field = name
			return he
		}
		return err
	}
	return nil
}
