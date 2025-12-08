package httpx

import (
	"errors"
	"strings"
	"testing"
)

func TestErrorType_String(t *testing.T) {
	tests := []struct {
		name     string
		errType  ErrorType
		expected string
	}{
		{"Parse", ErrorTypeParse, "Parse"},
		{"Validation", ErrorTypeValidation, "Validation"},
		{"Modification", ErrorTypeModification, "Modification"},
		{"Config", ErrorTypeConfig, "Config"},
		{"Unknown", ErrorType(999), "Unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.errType.String()
			if got != tt.expected {
				t.Errorf("ErrorType.String() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestHeaderError_Error(t *testing.T) {
	underlyingErr := errors.New("underlying error")

	tests := []struct {
		name     string
		err      *HeaderError
		contains []string // strings that should appear in error message
	}{
		{
			name: "simple error without field or wrapped",
			err: &HeaderError{
				Type:    ErrorTypeParse,
				Message: "malformed request",
			},
			contains: []string{"Parse error", "malformed request"},
		},
		{
			name: "error with field",
			err: &HeaderError{
				Type:    ErrorTypeValidation,
				Message: "invalid character",
				Field:   "X-Custom-Header",
			},
			contains: []string{"Validation error", "invalid character", "field: X-Custom-Header"},
		},
		{
			name: "error with wrapped error but no field",
			err: &HeaderError{
				Type:    ErrorTypeParse,
				Message: "failed to parse",
				Wrapped: underlyingErr,
			},
			contains: []string{"Parse error", "failed to parse", "underlying error"},
		},
		{
			name: "error with both field and wrapped error",
			err: &HeaderError{
				Type:    ErrorTypeValidation,
				Message: "CRLF injection detected",
				Field:   "Host",
				Wrapped: underlyingErr,
			},
			contains: []string{"Validation error", "CRLF injection detected", "field: Host", "underlying error"},
		},
		{
			name: "modification error",
			err: &HeaderError{
				Type:    ErrorTypeModification,
				Message: "failed to apply modification",
				Field:   "X-Forwarded-For",
			},
			contains: []string{"Modification error", "failed to apply modification", "field: X-Forwarded-For"},
		},
		{
			name: "config error",
			err: &HeaderError{
				Type:    ErrorTypeConfig,
				Message: "invalid configuration",
			},
			contains: []string{"Config error", "invalid configuration"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.err.Error()
			for _, want := range tt.contains {
				if !strings.Contains(got, want) {
					t.Errorf("HeaderError.Error() = %q, want to contain %q", got, want)
				}
			}
		})
	}
}

func TestHeaderError_Unwrap(t *testing.T) {
	underlyingErr := errors.New("underlying error")

	tests := []struct {
		name     string
		err      *HeaderError
		expected error
	}{
		{
			name: "with wrapped error",
			err: &HeaderError{
				Type:    ErrorTypeParse,
				Message: "test",
				Wrapped: underlyingErr,
			},
			expected: underlyingErr,
		},
		{
			name: "without wrapped error",
			err: &HeaderError{
				Type:    ErrorTypeParse,
				Message: "test",
			},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.err.Unwrap()
			if got != tt.expected {
				t.Errorf("HeaderError.Unwrap() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestHeaderError_ErrorsIs(t *testing.T) {
	underlyingErr := errors.New("underlying error")
	headerErr := &HeaderError{
		Type:    ErrorTypeParse,
		Message: "test",
		Wrapped: underlyingErr,
	}

	// Test that errors.Is works with our Unwrap implementation
	if !errors.Is(headerErr, underlyingErr) {
		t.Error("errors.Is should find the underlying error")
	}
}

func TestNewParseError(t *testing.T) {
	underlyingErr := errors.New("io error")
	err := NewParseError("malformed headers", underlyingErr)

	if err.Type != ErrorTypeParse {
		t.Errorf("NewParseError().Type = %v, want %v", err.Type, ErrorTypeParse)
	}
	if err.Message != "malformed headers" {
		t.Errorf("NewParseError().Message = %q, want %q", err.Message, "malformed headers")
	}
	if err.Wrapped != underlyingErr {
		t.Errorf("NewParseError().Wrapped = %v, want %v", err.Wrapped, underlyingErr)
	}
	if err.Field != "" {
		t.Errorf("NewParseError().Field = %q, want empty", err.Field)
	}
}

func TestNewValidationError(t *testing.T) {
	err := NewValidationError("invalid character", "X-Custom", nil)

	if err.Type != ErrorTypeValidation {
		t.Errorf("NewValidationError().Type = %v, want %v", err.Type, ErrorTypeValidation)
	}
	if err.Message != "invalid character" {
		t.Errorf("NewValidationError().Message = %q, want %q", err.Message, "invalid character")
	}
	if err.Field != "X-Custom" {
		t.Errorf("NewValidationError().Field = %q, want %q", err.Field, "X-Custom")
	}
	if err.Wrapped != nil {
		t.Errorf("NewValidationError().Wrapped = %v, want nil", err.Wrapped)
	}
}

func TestNewModificationError(t *testing.T) {
	underlyingErr := errors.New("operation failed")
	err := NewModificationError("failed to set header", "Host", underlyingErr)

	if err.Type != ErrorTypeModification {
		t.Errorf("NewModificationError().Type = %v, want %v", err.Type, ErrorTypeModification)
	}
	if err.Message != "failed to set header" {
		t.Errorf("NewModificationError().Message = %q, want %q", err.Message, "failed to set header")
	}
	if err.Field != "Host" {
		t.Errorf("NewModificationError().Field = %q, want %q", err.Field, "Host")
	}
	if err.Wrapped != underlyingErr {
		t.Errorf("NewModificationError().Wrapped = %v, want %v", err.Wrapped, underlyingErr)
	}
}

func TestNewConfigError(t *testing.T) {
	underlyingErr := errors.New("YAML parse error")
	err := NewConfigError("invalid header configuration", underlyingErr)

	if err.Type != ErrorTypeConfig {
		t.Errorf("NewConfigError().Type = %v, want %v", err.Type, ErrorTypeConfig)
	}
	if err.Message != "invalid header configuration" {
		t.Errorf("NewConfigError().Message = %q, want %q", err.Message, "invalid header configuration")
	}
	if err.Wrapped != underlyingErr {
		t.Errorf("NewConfigError().Wrapped = %v, want %v", err.Wrapped, underlyingErr)
	}
	if err.Field != "" {
		t.Errorf("NewConfigError().Field = %q, want empty", err.Field)
	}
}

func TestHeaderError_ImplementsErrorInterface(t *testing.T) {
	var _ error = &HeaderError{} // Compile-time check
	var _ error = (*HeaderError)(nil)

	// Runtime check
	err := NewParseError("test", nil)
	if err.Error() == "" {
		t.Error("HeaderError should return non-empty string from Error()")
	}
}
