package httpx

import (
	"strings"
	"testing"
)

// mockLogger captures log messages for testing
type mockLogger struct {
	messages []string
	fields   []map[string]interface{}
}

func (l *mockLogger) Debug(msg string, fields map[string]interface{}) {
	l.messages = append(l.messages, msg)
	l.fields = append(l.fields, fields)
}

func TestNewModifier_ValidConfig(t *testing.T) {
	config := ModifierConfig{
		RemoveHeaders:        []string{"Cookie"},
		SetHeaders:           map[string]string{"Host": "example.com"},
		AddHeaders:           map[string][]string{"X-Custom": {"value1"}},
		ValidateHeaderNames:  true,
		ValidateHeaderValues: true,
	}

	modifier, err := NewModifier(config, nil)
	if err != nil {
		t.Errorf("NewModifier() unexpected error: %v", err)
	}
	if modifier == nil {
		t.Error("NewModifier() returned nil modifier")
	}
}

func TestNewModifier_ConfigConflicts(t *testing.T) {
	tests := []struct {
		name      string
		config    ModifierConfig
		errorMsg  string
	}{
		{
			name: "remove and set same header",
			config: ModifierConfig{
				RemoveHeaders: []string{"Host"},
				SetHeaders:    map[string]string{"Host": "example.com"},
			},
			errorMsg: "conflict",
		},
		{
			name: "remove and add same header",
			config: ModifierConfig{
				RemoveHeaders: []string{"X-Custom"},
				AddHeaders:    map[string][]string{"X-Custom": {"value"}},
			},
			errorMsg: "conflict",
		},
		{
			name: "case insensitive conflict",
			config: ModifierConfig{
				RemoveHeaders: []string{"host"},
				SetHeaders:    map[string]string{"HOST": "example.com"},
			},
			errorMsg: "conflict",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewModifier(tt.config, nil)
			if err == nil {
				t.Error("NewModifier() expected error, got nil")
				return
			}
			if !strings.Contains(err.Error(), tt.errorMsg) {
				t.Errorf("NewModifier() error = %q, want to contain %q", err.Error(), tt.errorMsg)
			}
			// Check it's a ConfigError
			headerErr, ok := err.(*HeaderError)
			if !ok {
				t.Errorf("NewModifier() error type = %T, want *HeaderError", err)
			} else if headerErr.Type != ErrorTypeConfig {
				t.Errorf("NewModifier() error type = %v, want %v", headerErr.Type, ErrorTypeConfig)
			}
		})
	}
}

func TestNewModifier_InvalidHeaderNames(t *testing.T) {
	tests := []struct {
		name   string
		config ModifierConfig
	}{
		{
			name: "invalid SetHeaders name",
			config: ModifierConfig{
				SetHeaders:          map[string]string{"Invalid Name": "value"},
				ValidateHeaderNames: true,
			},
		},
		{
			name: "invalid AddHeaders name",
			config: ModifierConfig{
				AddHeaders:          map[string][]string{"Invalid:Name": {"value"}},
				ValidateHeaderNames: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewModifier(tt.config, nil)
			if err == nil {
				t.Error("NewModifier() expected error for invalid header name, got nil")
				return
			}
			headerErr, ok := err.(*HeaderError)
			if !ok || headerErr.Type != ErrorTypeConfig {
				t.Errorf("NewModifier() error type = %v, want ConfigError", headerErr)
			}
		})
	}
}

func TestNewModifier_InvalidHeaderValues(t *testing.T) {
	tests := []struct {
		name   string
		config ModifierConfig
	}{
		{
			name: "CRLF in SetHeaders value",
			config: ModifierConfig{
				SetHeaders:           map[string]string{"X-Custom": "value\r\ninjection"},
				ValidateHeaderValues: true,
			},
		},
		{
			name: "CRLF in AddHeaders value",
			config: ModifierConfig{
				AddHeaders:           map[string][]string{"X-Custom": {"value\ninjection"}},
				ValidateHeaderValues: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewModifier(tt.config, nil)
			if err == nil {
				t.Error("NewModifier() expected error for invalid header value, got nil")
				return
			}
			if !strings.Contains(err.Error(), "CRLF") {
				t.Errorf("NewModifier() error = %q, want to contain 'CRLF'", err.Error())
			}
		})
	}
}

func TestModifier_Apply_RemoveHeaders(t *testing.T) {
	config := ModifierConfig{
		RemoveHeaders: []string{"Cookie", "X-Internal"},
	}
	modifier, _ := NewModifier(config, nil)

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Host", Value: "example.com"},
			{Name: "Cookie", Value: "session=abc123"},
			{Name: "X-Internal", Value: "secret"},
			{Name: "User-Agent", Value: "test"},
		},
	}

	err := modifier.Apply(headers, "")
	if err != nil {
		t.Errorf("Apply() unexpected error: %v", err)
	}

	// Cookie should be removed
	if headers.Get("Cookie") != "" {
		t.Error("Apply() Cookie header should be removed")
	}

	// X-Internal should be removed
	if headers.Get("X-Internal") != "" {
		t.Error("Apply() X-Internal header should be removed")
	}

	// Others should remain
	if headers.Get("Host") != "example.com" {
		t.Error("Apply() Host header should be preserved")
	}
	if headers.Get("User-Agent") != "test" {
		t.Error("Apply() User-Agent header should be preserved")
	}
}

func TestModifier_Apply_SetHeaders(t *testing.T) {
	config := ModifierConfig{
		SetHeaders: map[string]string{
			"Host":     "internal.example.com",
			"X-Custom": "new-value",
		},
	}
	modifier, _ := NewModifier(config, nil)

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Host", Value: "original.com"},
			{Name: "User-Agent", Value: "test"},
		},
	}

	err := modifier.Apply(headers, "")
	if err != nil {
		t.Errorf("Apply() unexpected error: %v", err)
	}

	// Host should be replaced
	if headers.Get("Host") != "internal.example.com" {
		t.Errorf("Apply() Host = %q, want %q", headers.Get("Host"), "internal.example.com")
	}

	// X-Custom should be added (didn't exist before)
	if headers.Get("X-Custom") != "new-value" {
		t.Errorf("Apply() X-Custom = %q, want %q", headers.Get("X-Custom"), "new-value")
	}

	// User-Agent should be preserved
	if headers.Get("User-Agent") != "test" {
		t.Error("Apply() User-Agent should be preserved")
	}
}

func TestModifier_Apply_AddHeaders(t *testing.T) {
	config := ModifierConfig{
		AddHeaders: map[string][]string{
			"X-Tag":    {"prod", "v2"},
			"X-Custom": {"value1"},
		},
	}
	modifier, _ := NewModifier(config, nil)

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Host", Value: "example.com"},
			{Name: "X-Custom", Value: "existing"},
		},
	}

	err := modifier.Apply(headers, "")
	if err != nil {
		t.Errorf("Apply() unexpected error: %v", err)
	}

	// Count headers with name X-Tag (should have 2)
	tagCount := 0
	for _, h := range headers.Headers {
		if strings.ToLower(h.Name) == "x-tag" {
			tagCount++
		}
	}
	if tagCount != 2 {
		t.Errorf("Apply() X-Tag count = %d, want 2", tagCount)
	}

	// X-Custom should have both existing and new value (2 headers)
	customCount := 0
	for _, h := range headers.Headers {
		if strings.ToLower(h.Name) == "x-custom" {
			customCount++
		}
	}
	if customCount != 2 {
		t.Errorf("Apply() X-Custom count = %d, want 2 (existing + added)", customCount)
	}
}

func TestModifier_Apply_AugmentXFF(t *testing.T) {
	tests := []struct {
		name          string
		existingXFF   string
		clientIP      string
		wantContains  string
	}{
		{"add new XFF", "", "192.168.1.1", "192.168.1.1"},
		{"append to existing", "10.0.0.1", "192.168.1.1", "10.0.0.1, 192.168.1.1"},
		{"empty client IP", "10.0.0.1", "", "10.0.0.1"}, // should not change
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := ModifierConfig{
				AugmentXFF: true,
			}
			modifier, _ := NewModifier(config, nil)

			headers := &ProxyHeaders{
				Method:  "GET",
				URI:     "/",
				Proto:   "HTTP/1.1",
				Headers: []Header{},
			}

			if tt.existingXFF != "" {
				headers.Headers = append(headers.Headers, Header{
					Name:  "X-Forwarded-For",
					Value: tt.existingXFF,
				})
			}

			err := modifier.Apply(headers, tt.clientIP)
			if err != nil {
				t.Errorf("Apply() unexpected error: %v", err)
			}

			xff := headers.Get("X-Forwarded-For")
			if !strings.Contains(xff, tt.wantContains) {
				t.Errorf("Apply() XFF = %q, want to contain %q", xff, tt.wantContains)
			}
		})
	}
}

func TestModifier_Apply_OperationOrder(t *testing.T) {
	// Test that operations are applied in correct order:
	// 1. Remove, 2. Set, 3. Add, 4. AugmentXFF

	config := ModifierConfig{
		RemoveHeaders: []string{"Cookie"},
		SetHeaders:    map[string]string{"Host": "new.example.com"},
		AddHeaders:    map[string][]string{"X-Custom": {"added"}},
		AugmentXFF:    true,
	}
	modifier, _ := NewModifier(config, nil)

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Host", Value: "old.example.com"},
			{Name: "Cookie", Value: "session=123"},
			{Name: "X-Forwarded-For", Value: "10.0.0.1"},
		},
	}

	err := modifier.Apply(headers, "192.168.1.1")
	if err != nil {
		t.Errorf("Apply() unexpected error: %v", err)
	}

	// Cookie removed
	if headers.Get("Cookie") != "" {
		t.Error("Cookie should be removed")
	}

	// Host set
	if headers.Get("Host") != "new.example.com" {
		t.Error("Host should be set to new value")
	}

	// X-Custom added
	if headers.Get("X-Custom") != "added" {
		t.Error("X-Custom should be added")
	}

	// XFF augmented
	xff := headers.Get("X-Forwarded-For")
	if !strings.Contains(xff, "192.168.1.1") {
		t.Errorf("XFF should contain client IP, got %q", xff)
	}
}

func TestModifier_Apply_Validation(t *testing.T) {
	// Even though config is valid, if headers end up invalid after modification, should error
	config := ModifierConfig{
		ValidateHeaderNames:  true,
		ValidateHeaderValues: true,
	}
	modifier, _ := NewModifier(config, nil)

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Host", Value: "example.com"},
			{Name: "X-Custom", Value: "valid-value"},
		},
	}

	err := modifier.Apply(headers, "192.168.1.1")
	if err != nil {
		t.Errorf("Apply() unexpected error for valid headers: %v", err)
	}
}

func TestModifier_Apply_Logging(t *testing.T) {
	logger := &mockLogger{}
	config := ModifierConfig{
		RemoveHeaders:    []string{"Cookie"},
		SetHeaders:       map[string]string{"Host": "example.com"},
		LogModifications: true,
	}
	modifier, _ := NewModifier(config, logger)

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Cookie", Value: "session=123"},
		},
	}

	err := modifier.Apply(headers, "")
	if err != nil {
		t.Errorf("Apply() unexpected error: %v", err)
	}

	// Logger should have been called
	if len(logger.messages) == 0 {
		t.Error("Apply() should have logged modifications")
	}

	if len(logger.fields) == 0 {
		t.Error("Apply() should have logged fields")
	}

	// Check logged modifications
	if len(logger.fields) > 0 {
		modifications, ok := logger.fields[0]["modifications"]
		if !ok {
			t.Error("Apply() logged fields should contain 'modifications'")
		}
		modList, ok := modifications.([]string)
		if !ok || len(modList) == 0 {
			t.Error("Apply() should have logged modification list")
		}
	}
}

func TestModifier_Apply_NilHeaders(t *testing.T) {
	config := ModifierConfig{}
	modifier, _ := NewModifier(config, nil)

	err := modifier.Apply(nil, "")
	if err == nil {
		t.Error("Apply(nil) expected error, got nil")
		return
	}

	headerErr, ok := err.(*HeaderError)
	if !ok {
		t.Errorf("Apply(nil) error type = %T, want *HeaderError", err)
	} else if headerErr.Type != ErrorTypeModification {
		t.Errorf("Apply(nil) error type = %v, want %v", headerErr.Type, ErrorTypeModification)
	}
}

func TestModifier_Apply_EmptyConfig(t *testing.T) {
	// Empty config should be valid and do nothing
	config := ModifierConfig{}
	modifier, err := NewModifier(config, nil)
	if err != nil {
		t.Errorf("NewModifier() unexpected error for empty config: %v", err)
	}

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Host", Value: "example.com"},
		},
	}

	originalHost := headers.Get("Host")
	err = modifier.Apply(headers, "")
	if err != nil {
		t.Errorf("Apply() unexpected error: %v", err)
	}

	// Headers should be unchanged
	if headers.Get("Host") != originalHost {
		t.Error("Apply() with empty config should not modify headers")
	}
}

func TestModifier_Apply_CaseInsensitiveRemove(t *testing.T) {
	config := ModifierConfig{
		RemoveHeaders: []string{"cookie"}, // lowercase
	}
	modifier, _ := NewModifier(config, nil)

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Cookie", Value: "session=123"}, // mixed case
		},
	}

	err := modifier.Apply(headers, "")
	if err != nil {
		t.Errorf("Apply() unexpected error: %v", err)
	}

	// Cookie should be removed (case-insensitive)
	if headers.Get("Cookie") != "" {
		t.Error("Apply() should remove header case-insensitively")
	}
}

// Benchmarks
func BenchmarkModifier_Apply_Simple(b *testing.B) {
	config := ModifierConfig{
		SetHeaders: map[string]string{"Host": "example.com"},
	}
	modifier, _ := NewModifier(config, nil)

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/api/users",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Host", Value: "original.com"},
			{Name: "User-Agent", Value: "test"},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Reset headers for each iteration
		headers.Headers[0].Value = "original.com"
		_ = modifier.Apply(headers, "")
	}
}

func BenchmarkModifier_Apply_Complex(b *testing.B) {
	config := ModifierConfig{
		RemoveHeaders: []string{"Cookie", "Authorization"},
		SetHeaders:    map[string]string{"Host": "internal.example.com"},
		AddHeaders:    map[string][]string{"X-Tag": {"prod", "v2"}},
		AugmentXFF:    true,
	}
	modifier, _ := NewModifier(config, nil)

	headers := &ProxyHeaders{
		Method: "GET",
		URI:    "/api/users",
		Proto:  "HTTP/1.1",
		Headers: []Header{
			{Name: "Host", Value: "original.com"},
			{Name: "User-Agent", Value: "test"},
			{Name: "Cookie", Value: "session=123"},
			{Name: "Authorization", Value: "Bearer token"},
			{Name: "X-Forwarded-For", Value: "10.0.0.1"},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Clone headers for each iteration
		clone := &ProxyHeaders{
			Method:  headers.Method,
			URI:     headers.URI,
			Proto:   headers.Proto,
			Headers: make([]Header, len(headers.Headers)),
		}
		copy(clone.Headers, headers.Headers)
		_ = modifier.Apply(clone, "192.168.1.1")
	}
}
