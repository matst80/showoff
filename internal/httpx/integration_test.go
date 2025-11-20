package httpx_test

import (
	"bufio"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/matst80/showoff/internal/httpx"
	"github.com/matst80/showoff/internal/routing"
)

// integrationTestCase represents an end-to-end test scenario
type integrationTestCase struct {
	name string

	// Input
	rawRequest       string // Raw HTTP request
	modifierConfig   httpx.ModifierConfig
	hostExtractConfig routing.HostExtractConfig
	clientIP         string

	// Expected output
	wantHeaders    map[string]string // Headers that should exist with specific values
	wantAbsentHeaders []string       // Headers that should NOT exist
	wantHostName   string            // Expected extracted host name
	wantError      bool
}

// TestIntegration_HeaderRemoval verifies that headers can be removed correctly.
func TestIntegration_HeaderRemoval(t *testing.T) {
	tests := []integrationTestCase{
		{
			name: "remove single header",
			rawRequest: "GET / HTTP/1.1\r\n" +
				"Host: example.com\r\n" +
				"Cookie: session=abc123\r\n" +
				"User-Agent: test\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				RemoveHeaders: []string{"Cookie"},
			},
			wantAbsentHeaders: []string{"Cookie"},
			wantHeaders: map[string]string{
				"Host":       "example.com",
				"User-Agent": "test",
			},
		},
		{
			name: "remove multiple headers",
			rawRequest: "GET /api HTTP/1.1\r\n" +
				"Host: api.example.com\r\n" +
				"Cookie: session=abc\r\n" +
				"Authorization: Bearer token\r\n" +
				"X-Internal: secret\r\n" +
				"User-Agent: test\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				RemoveHeaders: []string{"Cookie", "Authorization", "X-Internal"},
			},
			wantAbsentHeaders: []string{"Cookie", "Authorization", "X-Internal"},
			wantHeaders: map[string]string{
				"Host":       "api.example.com",
				"User-Agent": "test",
			},
		},
		{
			name: "remove non-existent header (no error)",
			rawRequest: "GET / HTTP/1.1\r\n" +
				"Host: example.com\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				RemoveHeaders: []string{"Cookie", "Authorization"},
			},
			wantAbsentHeaders: []string{"Cookie", "Authorization"},
			wantHeaders: map[string]string{
				"Host": "example.com",
			},
		},
	}

	runIntegrationTests(t, tests)
}

// TestIntegration_HeaderInjection verifies custom headers can be added.
func TestIntegration_HeaderInjection(t *testing.T) {
	tests := []integrationTestCase{
		{
			name: "add single custom header",
			rawRequest: "GET /api HTTP/1.1\r\n" +
				"Host: example.com\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				AddHeaders: map[string][]string{
					"X-Custom": {"my-value"},
				},
			},
			wantHeaders: map[string]string{
				"Host":     "example.com",
				"X-Custom": "my-value",
			},
		},
		{
			name: "add multiple values for same header",
			rawRequest: "GET /api HTTP/1.1\r\n" +
				"Host: example.com\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				AddHeaders: map[string][]string{
					"X-Tag": {"prod", "v2", "us-west"},
				},
			},
			wantHeaders: map[string]string{
				"Host": "example.com",
			},
			// Note: wantHeaders only checks first occurrence, we verify count in test
		},
		{
			name: "add to existing header (append)",
			rawRequest: "GET /api HTTP/1.1\r\n" +
				"Host: example.com\r\n" +
				"X-Custom: existing\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				AddHeaders: map[string][]string{
					"X-Custom": {"added"},
				},
			},
			wantHeaders: map[string]string{
				"Host": "example.com",
			},
			// Both existing and added should be present
		},
	}

	runIntegrationTests(t, tests)

	// Additional verification for multi-value headers
	t.Run("verify multiple X-Tag values", func(t *testing.T) {
		rawRequest := "GET /api HTTP/1.1\r\nHost: example.com\r\n\r\n"
		parsed, err := parseAndModify(rawRequest, httpx.ModifierConfig{
			AddHeaders: map[string][]string{
				"X-Tag": {"prod", "v2", "us-west"},
			},
		}, "")
		if err != nil {
			t.Fatalf("parseAndModify failed: %v", err)
		}

		// Count X-Tag headers
		count := 0
		for _, h := range parsed.Headers {
			if strings.ToLower(h.Name) == "x-tag" {
				count++
			}
		}
		if count != 3 {
			t.Errorf("X-Tag count = %d, want 3", count)
		}
	})
}

// TestIntegration_HostRewriting verifies Host header can be rewritten.
func TestIntegration_HostRewriting(t *testing.T) {
	tests := []integrationTestCase{
		{
			name: "rewrite host header",
			rawRequest: "GET /api HTTP/1.1\r\n" +
				"Host: external.com\r\n" +
				"User-Agent: test\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				SetHeaders: map[string]string{
					"Host": "internal.example.com",
				},
			},
			wantHeaders: map[string]string{
				"Host":       "internal.example.com",
				"User-Agent": "test",
			},
		},
		{
			name: "add host header if missing",
			rawRequest: "GET /api HTTP/1.1\r\n" +
				"User-Agent: test\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				SetHeaders: map[string]string{
					"Host": "internal.example.com",
				},
			},
			wantHeaders: map[string]string{
				"Host":       "internal.example.com",
				"User-Agent": "test",
			},
		},
		{
			name: "set multiple headers including host",
			rawRequest: "GET /api HTTP/1.1\r\n" +
				"Host: old.com\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				SetHeaders: map[string]string{
					"Host":              "new.example.com",
					"X-Forwarded-Proto": "https",
					"X-Forwarded-Port":  "443",
				},
			},
			wantHeaders: map[string]string{
				"Host":              "new.example.com",
				"X-Forwarded-Proto": "https",
				"X-Forwarded-Port":  "443",
			},
		},
	}

	runIntegrationTests(t, tests)
}

// TestIntegration_MalformedHeaders verifies proper error handling.
func TestIntegration_MalformedHeaders(t *testing.T) {
	tests := []struct {
		name       string
		rawRequest string
		wantError  bool
	}{
		{
			name: "incomplete request line",
			rawRequest: "GET\r\n" +
				"Host: example.com\r\n" +
				"\r\n",
			wantError: true,
		},
		{
			name: "missing HTTP version",
			rawRequest: "GET /\r\n" +
				"Host: example.com\r\n" +
				"\r\n",
			wantError: true,
		},
		{
			name:       "empty request",
			rawRequest: "",
			wantError:  true,
		},
		{
			name: "header without colon (skipped)",
			rawRequest: "GET / HTTP/1.1\r\n" +
				"Host: example.com\r\n" +
				"InvalidHeader\r\n" +
				"\r\n",
			wantError: false, // Parser skips malformed headers
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseAndModify(tt.rawRequest, httpx.ModifierConfig{}, "")
			if tt.wantError && err == nil {
				t.Error("expected error, got nil")
			}
			if !tt.wantError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

// TestIntegration_LargeHeaders verifies handling of headers near size limit.
func TestIntegration_LargeHeaders(t *testing.T) {
	// Create a large header value (just under 64KB limit)
	largeValue := strings.Repeat("x", 60000)

	tests := []integrationTestCase{
		{
			name: "large header value accepted",
			rawRequest: "GET / HTTP/1.1\r\n" +
				"Host: example.com\r\n" +
				"X-Large: " + largeValue + "\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{},
			wantHeaders: map[string]string{
				"Host": "example.com",
			},
		},
		{
			name: "modify request with large headers",
			rawRequest: "GET / HTTP/1.1\r\n" +
				"Host: example.com\r\n" +
				"X-Large: " + largeValue + "\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				AddHeaders: map[string][]string{
					"X-Custom": {"value"},
				},
			},
			wantHeaders: map[string]string{
				"Host":     "example.com",
				"X-Custom": "value",
			},
		},
	}

	runIntegrationTests(t, tests)

	// Test header size limit exceeded (over 64KB)
	t.Run("header too large (over 64KB)", func(t *testing.T) {
		tooLarge := strings.Repeat("x", 70000)
		rawRequest := "GET / HTTP/1.1\r\n" +
			"Host: example.com\r\n" +
			"X-Large: " + tooLarge + "\r\n" +
			"\r\n"

		_, err := parseAndModify(rawRequest, httpx.ModifierConfig{}, "")
		if err == nil {
			t.Error("expected error for headers over 64KB, got nil")
		}
		if err != nil && !strings.Contains(err.Error(), "too large") {
			t.Errorf("error should mention 'too large', got: %v", err)
		}
	})
}

// TestIntegration_CombinedOperations verifies all operations work together correctly.
func TestIntegration_CombinedOperations(t *testing.T) {
	tests := []integrationTestCase{
		{
			name: "remove, set, add, and augment XFF",
			rawRequest: "GET /api HTTP/1.1\r\n" +
				"Host: old.example.com\r\n" +
				"Cookie: session=abc\r\n" +
				"Authorization: Bearer token\r\n" +
				"User-Agent: test\r\n" +
				"X-Forwarded-For: 10.0.0.1\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				RemoveHeaders: []string{"Cookie", "Authorization"},
				SetHeaders: map[string]string{
					"Host": "internal.example.com",
				},
				AddHeaders: map[string][]string{
					"X-Proxy":  {"showoff"},
					"X-Custom": {"value1", "value2"},
				},
				AugmentXFF: true,
			},
			clientIP: "192.168.1.100",
			wantAbsentHeaders: []string{"Cookie", "Authorization"},
			wantHeaders: map[string]string{
				"Host":       "internal.example.com",
				"User-Agent": "test",
				"X-Proxy":    "showoff",
			},
		},
		{
			name: "operation order: set overrides existing",
			rawRequest: "GET / HTTP/1.1\r\n" +
				"Host: example.com\r\n" +
				"X-Test: original\r\n" +
				"\r\n",
			modifierConfig: httpx.ModifierConfig{
				SetHeaders: map[string]string{
					"X-Test": "new-value",
				},
			},
			wantHeaders: map[string]string{
				"Host":   "example.com",
				"X-Test": "new-value",
			},
		},
	}

	runIntegrationTests(t, tests)

	// Verify XFF augmentation in combined test
	t.Run("verify XFF augmentation", func(t *testing.T) {
		rawRequest := "GET / HTTP/1.1\r\n" +
			"Host: example.com\r\n" +
			"X-Forwarded-For: 10.0.0.1\r\n" +
			"\r\n"

		parsed, err := parseAndModify(rawRequest, httpx.ModifierConfig{
			AugmentXFF: true,
		}, "192.168.1.100")
		if err != nil {
			t.Fatalf("parseAndModify failed: %v", err)
		}

		xff := parsed.Get("X-Forwarded-For")
		if !strings.Contains(xff, "10.0.0.1") {
			t.Errorf("XFF should contain original IP, got: %s", xff)
		}
		if !strings.Contains(xff, "192.168.1.100") {
			t.Errorf("XFF should contain client IP, got: %s", xff)
		}
		if !strings.Contains(xff, "10.0.0.1, 192.168.1.100") {
			t.Errorf("XFF should have correct format, got: %s", xff)
		}
	})
}

// TestIntegration_WithHostExtraction verifies modifier + host extraction integration.
func TestIntegration_WithHostExtraction(t *testing.T) {
	tests := []struct {
		name              string
		rawRequest        string
		hostExtractConfig routing.HostExtractConfig
		wantHostName      string
		wantMethod        routing.ExtractionMethod
	}{
		{
			name: "extract from subdomain",
			rawRequest: "GET /api HTTP/1.1\r\n" +
				"Host: myapp.example.com\r\n" +
				"\r\n",
			hostExtractConfig: routing.HostExtractConfig{
				BaseDomain:    "example.com",
				ValidateNames: true,
			},
			wantHostName: "myapp",
			wantMethod:   routing.MethodDomain,
		},
		{
			name: "extract from path",
			rawRequest: "GET /myapp/api HTTP/1.1\r\n" +
				"Host: proxy.example.com\r\n" +
				"\r\n",
			hostExtractConfig: routing.HostExtractConfig{
				BaseDomain:      "other.com", // Won't match
				AllowPathPrefix: true,
				ValidateNames:   true,
			},
			wantHostName: "myapp",
			wantMethod:   routing.MethodPath,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Parse request
			reader := bufio.NewReader(strings.NewReader(tt.rawRequest))
			parsed, _, err := httpx.ParseRequest(reader, 64*1024, nil)
			if err != nil {
				t.Fatalf("ParseRequest failed: %v", err)
			}

			// Extract host
			result, err := routing.ExtractHost(parsed, tt.hostExtractConfig)
			if err != nil {
				t.Fatalf("ExtractHost failed: %v", err)
			}

			if result.Name != tt.wantHostName {
				t.Errorf("ExtractHost name = %q, want %q", result.Name, tt.wantHostName)
			}
			if result.Method != tt.wantMethod {
				t.Errorf("ExtractHost method = %q, want %q", result.Method, tt.wantMethod)
			}
		})
	}
}

// Helper function to run integration test cases
func runIntegrationTests(t *testing.T, tests []integrationTestCase) {
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := parseAndModify(tt.rawRequest, tt.modifierConfig, tt.clientIP)

			if tt.wantError {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Verify expected headers exist with correct values
			for name, wantValue := range tt.wantHeaders {
				gotValue := parsed.Get(name)
				if gotValue != wantValue {
					t.Errorf("header %q = %q, want %q", name, gotValue, wantValue)
				}
			}

			// Verify absent headers don't exist
			for _, name := range tt.wantAbsentHeaders {
				if parsed.Get(name) != "" {
					t.Errorf("header %q should be absent, but exists with value %q", name, parsed.Get(name))
				}
			}
		})
	}
}

// Helper to parse and modify a request
func parseAndModify(rawRequest string, config httpx.ModifierConfig, clientIP string) (*httpx.ProxyHeaders, error) {
	reader := bufio.NewReader(strings.NewReader(rawRequest))
	parsed, _, err := httpx.ParseRequest(reader, 64*1024, nil)
	if err != nil {
		return nil, err
	}

	modifier, err := httpx.NewModifier(config, nil)
	if err != nil {
		return nil, fmt.Errorf("NewModifier failed: %w", err)
	}

	if err := modifier.Apply(parsed, clientIP); err != nil {
		return nil, fmt.Errorf("Apply failed: %w", err)
	}

	return parsed, nil
}

// TestIntegration_RealHTTPServer tests with actual HTTP server/client.
func TestIntegration_RealHTTPServer(t *testing.T) {
	// Create test HTTP server that echoes headers
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Echo back all headers for verification
		for name, values := range r.Header {
			for _, value := range values {
				w.Header().Add("X-Echo-"+name, value)
			}
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "OK")
	}))
	defer server.Close()

	t.Run("modify headers before forwarding", func(t *testing.T) {
		// Simulate: client request → modifier → server
		originalReq := "GET /api HTTP/1.1\r\n" +
			"Host: external.com\r\n" +
			"Cookie: secret\r\n" +
			"User-Agent: test-client\r\n" +
			"\r\n"

		// Parse and modify
		parsed, err := parseAndModify(originalReq, httpx.ModifierConfig{
			RemoveHeaders: []string{"Cookie"},
			SetHeaders: map[string]string{
				"X-Custom": "modified",
			},
		}, "")
		if err != nil {
			t.Fatalf("parseAndModify failed: %v", err)
		}

		// Convert to actual HTTP request
		var buf bytes.Buffer
		parsed.WriteTo(&buf)

		// Make request to test server (simulate forwarding)
		req, _ := http.ReadRequest(bufio.NewReader(&buf))
		serverURL, _ := url.Parse(server.URL + req.URL.Path)
		req.URL = serverURL
		req.RequestURI = ""

		client := &http.Client{}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("HTTP request failed: %v", err)
		}
		defer resp.Body.Close()

		// Verify Cookie was removed
		if resp.Header.Get("X-Echo-Cookie") != "" {
			t.Error("Cookie header should have been removed")
		}

		// Verify X-Custom was added
		if resp.Header.Get("X-Echo-X-Custom") != "modified" {
			t.Errorf("X-Custom header = %q, want %q", resp.Header.Get("X-Echo-X-Custom"), "modified")
		}

		// Verify User-Agent preserved
		if resp.Header.Get("X-Echo-User-Agent") != "test-client" {
			t.Error("User-Agent should be preserved")
		}
	})
}

// Benchmark tests for performance baseline
func BenchmarkIntegration_ParseAndModify_Simple(b *testing.B) {
	rawRequest := "GET /api HTTP/1.1\r\n" +
		"Host: example.com\r\n" +
		"User-Agent: test\r\n" +
		"\r\n"

	config := httpx.ModifierConfig{
		SetHeaders: map[string]string{
			"X-Custom": "value",
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = parseAndModify(rawRequest, config, "")
	}
}

func BenchmarkIntegration_ParseAndModify_Complex(b *testing.B) {
	rawRequest := "GET /api HTTP/1.1\r\n" +
		"Host: example.com\r\n" +
		"User-Agent: test\r\n" +
		"Cookie: session=abc\r\n" +
		"Authorization: Bearer token\r\n" +
		"X-Forwarded-For: 10.0.0.1\r\n" +
		"\r\n"

	config := httpx.ModifierConfig{
		RemoveHeaders: []string{"Cookie", "Authorization"},
		SetHeaders: map[string]string{
			"Host": "internal.example.com",
		},
		AddHeaders: map[string][]string{
			"X-Custom": {"value1", "value2"},
		},
		AugmentXFF: true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = parseAndModify(rawRequest, config, "192.168.1.1")
	}
}

func BenchmarkIntegration_FullFlow_WithHostExtract(b *testing.B) {
	rawRequest := "GET /api HTTP/1.1\r\n" +
		"Host: myapp.example.com\r\n" +
		"User-Agent: test\r\n" +
		"\r\n"

	modConfig := httpx.ModifierConfig{
		AddHeaders: map[string][]string{
			"X-Proxy": {"showoff"},
		},
	}

	hostConfig := routing.HostExtractConfig{
		BaseDomain:    "example.com",
		ValidateNames: true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parsed, _ := parseAndModify(rawRequest, modConfig, "")
		if parsed != nil {
			_, _ = routing.ExtractHost(parsed, hostConfig)
		}
	}
}
