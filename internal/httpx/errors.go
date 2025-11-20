package httpx

import "fmt"

// ErrorType categorizes header-related errors for consistent recovery strategies.
type ErrorType int

const (
	// ErrorTypeParse indicates malformed HTTP headers that cannot be parsed.
	// Recovery: Client closes connection, Server returns 400 Bad Request.
	ErrorTypeParse ErrorType = iota

	// ErrorTypeValidation indicates invalid header names or values (RFC 7230 violations).
	// Recovery: Client closes connection, Server returns 400 Bad Request.
	ErrorTypeValidation

	// ErrorTypeModification indicates a modification operation failed.
	// Recovery: Client forwards original headers (logged + counted), Server returns 500.
	ErrorTypeModification

	// ErrorTypeConfig indicates invalid configuration at startup.
	// Recovery: Fail at startup (both client and server).
	ErrorTypeConfig
)

// String returns a human-readable name for the error type.
func (t ErrorType) String() string {
	switch t {
	case ErrorTypeParse:
		return "Parse"
	case ErrorTypeValidation:
		return "Validation"
	case ErrorTypeModification:
		return "Modification"
	case ErrorTypeConfig:
		return "Config"
	default:
		return "Unknown"
	}
}

// HeaderError represents a typed error that occurred during header processing.
// It includes context about which header field caused the error and supports error wrapping.
type HeaderError struct {
	Type    ErrorType // Category of error for recovery strategy
	Message string    // Human-readable error description
	Field   string    // Header name that caused the error (empty if not field-specific)
	Wrapped error     // Underlying error (nil if none)
}

// Error implements the error interface, returning a formatted error message.
func (e *HeaderError) Error() string {
	if e.Field != "" {
		if e.Wrapped != nil {
			return fmt.Sprintf("%s error: %s (field: %s): %v", e.Type, e.Message, e.Field, e.Wrapped)
		}
		return fmt.Sprintf("%s error: %s (field: %s)", e.Type, e.Message, e.Field)
	}
	if e.Wrapped != nil {
		return fmt.Sprintf("%s error: %s: %v", e.Type, e.Message, e.Wrapped)
	}
	return fmt.Sprintf("%s error: %s", e.Type, e.Message)
}

// Unwrap returns the underlying error for use with errors.Is and errors.As.
func (e *HeaderError) Unwrap() error {
	return e.Wrapped
}

// NewParseError creates a parse error for malformed HTTP headers.
func NewParseError(message string, wrapped error) *HeaderError {
	return &HeaderError{
		Type:    ErrorTypeParse,
		Message: message,
		Wrapped: wrapped,
	}
}

// NewValidationError creates a validation error for RFC 7230 violations.
// field specifies which header caused the error (empty string if general).
func NewValidationError(message, field string, wrapped error) *HeaderError {
	return &HeaderError{
		Type:    ErrorTypeValidation,
		Message: message,
		Field:   field,
		Wrapped: wrapped,
	}
}

// NewModificationError creates a modification error for failed operations.
// field specifies which header caused the error (empty string if general).
func NewModificationError(message, field string, wrapped error) *HeaderError {
	return &HeaderError{
		Type:    ErrorTypeModification,
		Message: message,
		Field:   field,
		Wrapped: wrapped,
	}
}

// NewConfigError creates a configuration error for invalid startup config.
func NewConfigError(message string, wrapped error) *HeaderError {
	return &HeaderError{
		Type:    ErrorTypeConfig,
		Message: message,
		Wrapped: wrapped,
	}
}
