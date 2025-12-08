package httpx

import (
	"fmt"
	"strings"
)

// Logger interface for structured logging of header modifications.
// Implementations should provide observability for debugging header issues.
type Logger interface {
	// Debug logs debug-level messages with optional structured fields.
	Debug(msg string, fields map[string]interface{})
}

// ModifierConfig defines rules for modifying HTTP headers.
// Operations are applied in a specific order for predictable behavior:
//  1. Remove headers
//  2. Set headers (replace existing)
//  3. Add headers (append to existing)
//  4. Augment X-Forwarded-For (if enabled)
type ModifierConfig struct {
	// RemoveHeaders lists header names to remove from requests.
	// Names are case-insensitive. Example: ["Cookie", "X-Internal-Auth"]
	RemoveHeaders []string

	// SetHeaders maps header names to values that replace existing headers.
	// If header doesn't exist, it's added. Example: {"Host": "internal.example.com"}
	SetHeaders map[string]string

	// AddHeaders maps header names to values that are appended (can have multiple).
	// Preserves existing headers with same name. Example: {"X-Tag": ["prod", "v2"]}
	AddHeaders map[string][]string

	// AugmentXFF when true appends client IP to X-Forwarded-For header.
	// Applied after all other modifications.
	AugmentXFF bool

	// ValidateHeaderNames when true validates header names are RFC 7230 compliant.
	// Recommended: true for production to catch configuration errors.
	ValidateHeaderNames bool

	// ValidateHeaderValues when true validates values for CRLF injection and control chars.
	// Recommended: true for production (CRITICAL for security).
	ValidateHeaderValues bool

	// LogModifications when true logs all header changes for debugging.
	// Warning: Can be verbose, enable only for troubleshooting.
	LogModifications bool
}

// Modifier applies header modifications with validation and observability.
// Instances are reusable and thread-safe (no mutable state after construction).
type Modifier struct {
	config ModifierConfig
	logger Logger
}

// NewModifier creates a Modifier with the given configuration.
// Validates the configuration for conflicts and invalid settings.
// Returns error if configuration is invalid.
func NewModifier(config ModifierConfig, logger Logger) (*Modifier, error) {
	// Validate configuration conflicts
	if err := validateModifierConfig(config); err != nil {
		return nil, NewConfigError("invalid modifier configuration", err)
	}

	// If validation enabled, pre-validate all configured header names/values
	if config.ValidateHeaderNames {
		// Validate SetHeaders names
		for name := range config.SetHeaders {
			if err := ValidateHeaderName(name); err != nil {
				return nil, NewConfigError(fmt.Sprintf("invalid header name in SetHeaders: %q", name), err)
			}
		}
		// Validate AddHeaders names
		for name := range config.AddHeaders {
			if err := ValidateHeaderName(name); err != nil {
				return nil, NewConfigError(fmt.Sprintf("invalid header name in AddHeaders: %q", name), err)
			}
		}
	}

	if config.ValidateHeaderValues {
		// Validate SetHeaders values
		for name, value := range config.SetHeaders {
			if err := ValidateHeaderValue(value); err != nil {
				return nil, NewConfigError(fmt.Sprintf("invalid header value in SetHeaders[%q]", name), err)
			}
		}
		// Validate AddHeaders values
		for name, values := range config.AddHeaders {
			for _, value := range values {
				if err := ValidateHeaderValue(value); err != nil {
					return nil, NewConfigError(fmt.Sprintf("invalid header value in AddHeaders[%q]", name), err)
				}
			}
		}
	}

	// Use no-op logger if none provided
	if logger == nil {
		logger = &noopLogger{}
	}

	return &Modifier{
		config: config,
		logger: logger,
	}, nil
}

// Apply executes all configured modifications on the given headers.
// clientIP is used for X-Forwarded-For augmentation (empty string to skip).
// Returns error if modifications fail or validation fails.
//
// Modification order:
//  1. Remove headers (config.RemoveHeaders)
//  2. Set headers (config.SetHeaders)
//  3. Add headers (config.AddHeaders)
//  4. Augment X-Forwarded-For (config.AugmentXFF)
//  5. Validate all modified headers (if enabled)
//  6. Log modifications (if enabled)
func (m *Modifier) Apply(headers *ProxyHeaders, clientIP string) error {
	if headers == nil {
		return NewModificationError("headers cannot be nil", "", nil)
	}

	modifications := []string{} // Track changes for logging

	// Step 1: Remove headers
	for _, name := range m.config.RemoveHeaders {
		if headers.Get(name) != "" {
			headers.Del(name)
			modifications = append(modifications, fmt.Sprintf("removed %s", name))
		}
	}

	// Step 2: Set headers (replace existing)
	for name, value := range m.config.SetHeaders {
		oldValue := headers.Get(name)
		headers.Set(name, value)
		if oldValue != "" {
			modifications = append(modifications, fmt.Sprintf("set %s: %q -> %q", name, oldValue, value))
		} else {
			modifications = append(modifications, fmt.Sprintf("set %s: %q", name, value))
		}
	}

	// Step 3: Add headers (append, preserves existing)
	for name, values := range m.config.AddHeaders {
		for _, value := range values {
			headers.Add(name, value)
			modifications = append(modifications, fmt.Sprintf("added %s: %q", name, value))
		}
	}

	// Step 4: Augment X-Forwarded-For
	if m.config.AugmentXFF && clientIP != "" {
		oldXFF := headers.Get("X-Forwarded-For")
		headers.AugmentXFF(clientIP)
		newXFF := headers.Get("X-Forwarded-For")
		if oldXFF != newXFF {
			modifications = append(modifications, fmt.Sprintf("augmented X-Forwarded-For: %q -> %q", oldXFF, newXFF))
		}
	}

	// Step 5: Validate modified headers (if enabled)
	if m.config.ValidateHeaderNames || m.config.ValidateHeaderValues {
		for _, h := range headers.Headers {
			if m.config.ValidateHeaderNames {
				if err := ValidateHeaderName(h.Name); err != nil {
					return NewModificationError("header validation failed after modification", h.Name, err)
				}
			}
			if m.config.ValidateHeaderValues {
				if err := ValidateHeaderValue(h.Value); err != nil {
					return NewModificationError("header validation failed after modification", h.Name, err)
				}
			}
		}
	}

	// Step 6: Log modifications (if enabled)
	if m.config.LogModifications && len(modifications) > 0 {
		m.logger.Debug("header modifications applied", map[string]interface{}{
			"modifications": modifications,
			"count":         len(modifications),
		})
	}

	return nil
}

// validateModifierConfig checks for configuration conflicts and invalid settings.
func validateModifierConfig(config ModifierConfig) error {
	// Check for conflicts: cannot both Remove and Set the same header
	removeSet := make(map[string]bool)
	for _, name := range config.RemoveHeaders {
		removeSet[strings.ToLower(name)] = true
	}

	for name := range config.SetHeaders {
		if removeSet[strings.ToLower(name)] {
			return fmt.Errorf("conflict: header %q is both removed and set", name)
		}
	}

	for name := range config.AddHeaders {
		if removeSet[strings.ToLower(name)] {
			return fmt.Errorf("conflict: header %q is both removed and added", name)
		}
	}

	return nil
}

// noopLogger is a no-op logger that discards all log messages.
type noopLogger struct{}

func (l *noopLogger) Debug(msg string, fields map[string]interface{}) {
	// No-op: discard log messages
}
