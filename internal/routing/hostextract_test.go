package routing

import (
	"strings"
	"testing"

	"github.com/matst80/showoff/internal/httpx"
)

func TestExtractHost_DomainBased(t *testing.T) {
	tests := []struct {
		name       string
		host       string
		baseDomain string
		wantName   string
		wantMethod ExtractionMethod
		wantError  bool
	}{
		// With base domain configured
		{"simple subdomain", "myapp.example.com", "example.com", "myapp", MethodDomain, false},
		{"subdomain with port", "myapp.example.com:8080", "example.com", "myapp", MethodDomain, false},
		{"multi-level subdomain", "a.b.example.com", "example.com", "b", MethodDomain, false},
		{"uppercase host", "MyApp.Example.Com", "example.com", "myapp", MethodDomain, false},
		{"uppercase base domain", "myapp.example.com", "Example.Com", "myapp", MethodDomain, false},

		// Base domain mismatches
		{"wrong base domain", "myapp.other.com", "example.com", "", MethodNone, true},
		{"bare base domain", "example.com", "example.com", "", MethodNone, true},
		{"partial match", "myapp.example.com.other.com", "example.com", "", MethodNone, true},

		// Without base domain (legacy mode)
		{"legacy first label", "myapp.example.com", "", "myapp", MethodDomain, false},
		{"legacy with port", "myapp.example.com:8080", "", "myapp", MethodDomain, false},
		{"legacy single label", "localhost", "", "localhost", MethodDomain, false},

		// Edge cases
		{"empty host", "", "example.com", "", MethodNone, true},
		{"just port", ":8080", "example.com", "", MethodNone, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := &httpx.ProxyHeaders{
				Method: "GET",
				URI:    "/",
				Proto:  "HTTP/1.1",
				Headers: []httpx.Header{
					{Name: "Host", Value: tt.host},
				},
			}

			config := HostExtractConfig{
				BaseDomain:      tt.baseDomain,
				AllowPathPrefix: false,
				ValidateNames:   false,
			}

			result, err := ExtractHost(headers, config)

			if tt.wantError {
				if err == nil {
					t.Errorf("ExtractHost() expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("ExtractHost() unexpected error: %v", err)
				return
			}

			if result.Name != tt.wantName {
				t.Errorf("ExtractHost() name = %q, want %q", result.Name, tt.wantName)
			}

			if result.Method != tt.wantMethod {
				t.Errorf("ExtractHost() method = %q, want %q", result.Method, tt.wantMethod)
			}

			if result.Host != tt.host {
				t.Errorf("ExtractHost() result.Host = %q, want %q", result.Host, tt.host)
			}
		})
	}
}

func TestExtractHost_PathBased(t *testing.T) {
	tests := []struct {
		name          string
		path          string
		wantName      string
		wantRewritten string
		wantMethod    ExtractionMethod
	}{
		{"simple path", "/myapp/api/users", "myapp", "/api/users", MethodPath},
		{"path with single segment", "/myapp", "myapp", "/", MethodPath},
		{"path with trailing slash", "/myapp/", "myapp", "/", MethodPath},
		{"path with query string", "/myapp/api?key=value", "myapp", "/api?key=value", MethodPath},
		{"path with fragment", "/myapp/page#section", "myapp", "/page#section", MethodPath},
		{"deep path", "/myapp/a/b/c/d", "myapp", "/a/b/c/d", MethodPath},

		// Invalid paths
		{"root only", "/", "", "", MethodNone},
		{"empty path", "", "", "", MethodNone},
		{"no leading slash", "myapp/api", "", "", MethodNone},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := &httpx.ProxyHeaders{
				Method: "GET",
				URI:    tt.path,
				Proto:  "HTTP/1.1",
				Headers: []httpx.Header{
					{Name: "Host", Value: ""},
				},
			}

			config := HostExtractConfig{
				BaseDomain:      "",
				AllowPathPrefix: true,
				ValidateNames:   false,
			}

			result, err := ExtractHost(headers, config)

			if tt.wantName == "" {
				if err == nil {
					t.Errorf("ExtractHost() expected error for invalid path, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("ExtractHost() unexpected error: %v", err)
				return
			}

			if result.Name != tt.wantName {
				t.Errorf("ExtractHost() name = %q, want %q", result.Name, tt.wantName)
			}

			if result.Method != tt.wantMethod {
				t.Errorf("ExtractHost() method = %q, want %q", result.Method, tt.wantMethod)
			}

			if result.RewrittenPath != tt.wantRewritten {
				t.Errorf("ExtractHost() rewritten = %q, want %q", result.RewrittenPath, tt.wantRewritten)
			}

			if result.OriginalPath != tt.path {
				t.Errorf("ExtractHost() originalPath = %q, want %q", result.OriginalPath, tt.path)
			}
		})
	}
}

func TestExtractHost_FallbackBehavior(t *testing.T) {
	tests := []struct {
		name              string
		host              string
		path              string
		baseDomain        string
		allowPathPrefix   bool
		wantName          string
		wantMethod        ExtractionMethod
		wantRewrittenPath string
	}{
		{
			name:            "domain succeeds, path not tried",
			host:            "myapp.example.com",
			path:            "/othername/api",
			baseDomain:      "example.com",
			allowPathPrefix: true,
			wantName:        "myapp",
			wantMethod:      MethodDomain,
		},
		{
			name:            "domain fails, fallback to path",
			host:            "other.com",
			path:            "/myapp/api",
			baseDomain:      "example.com",
			allowPathPrefix: true,
			wantName:        "myapp",
			wantMethod:      MethodPath,
			wantRewrittenPath: "/api",
		},
		{
			name:            "domain fails, path disabled, fails",
			host:            "other.com",
			path:            "/myapp/api",
			baseDomain:      "example.com",
			allowPathPrefix: false,
			wantName:        "",
			wantMethod:      MethodNone,
		},
		{
			name:            "no host, path extraction works",
			host:            "",
			path:            "/myapp/api",
			baseDomain:      "",
			allowPathPrefix: true,
			wantName:        "myapp",
			wantMethod:      MethodPath,
			wantRewrittenPath: "/api",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := &httpx.ProxyHeaders{
				Method: "GET",
				URI:    tt.path,
				Proto:  "HTTP/1.1",
				Headers: []httpx.Header{
					{Name: "Host", Value: tt.host},
				},
			}

			config := HostExtractConfig{
				BaseDomain:      tt.baseDomain,
				AllowPathPrefix: tt.allowPathPrefix,
				ValidateNames:   false,
			}

			result, err := ExtractHost(headers, config)

			if tt.wantName == "" {
				if err == nil {
					t.Errorf("ExtractHost() expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("ExtractHost() unexpected error: %v", err)
				return
			}

			if result.Name != tt.wantName {
				t.Errorf("ExtractHost() name = %q, want %q", result.Name, tt.wantName)
			}

			if result.Method != tt.wantMethod {
				t.Errorf("ExtractHost() method = %q, want %q", result.Method, tt.wantMethod)
			}

			if tt.wantRewrittenPath != "" && result.RewrittenPath != tt.wantRewrittenPath {
				t.Errorf("ExtractHost() rewrittenPath = %q, want %q", result.RewrittenPath, tt.wantRewrittenPath)
			}
		})
	}
}

func TestExtractHost_Validation(t *testing.T) {
	tests := []struct {
		name      string
		host      string
		path      string
		wantError bool
		errorMsg  string
	}{
		// Valid DNS labels
		{"valid simple", "myapp.example.com", "", false, ""},
		{"valid with hyphens", "my-app.example.com", "", false, ""},
		{"valid numbers", "app123.example.com", "", false, ""},
		{"valid mixed", "my-app-123.example.com", "", false, ""},
		{"valid max length", strings.Repeat("a", 63) + ".example.com", "", false, ""},

		// Invalid DNS labels - special characters
		{"invalid underscore", "my_app.example.com", "", true, "invalid characters"},
		{"invalid space", "my app.example.com", "", true, "invalid characters"},
		// Note: "my.app.example.com" extracts "app" (rightmost label), which is valid
		// So we can't test dots in extraction this way - the algorithm is working correctly

		// Invalid DNS labels - hyphen position
		{"invalid leading hyphen", "-myapp.example.com", "", true, "invalid characters"},
		{"invalid trailing hyphen", "myapp-.example.com", "", true, "invalid characters"},

		// Invalid DNS labels - length
		{"invalid too long", strings.Repeat("a", 64) + ".example.com", "", true, "exceeds 63 characters"},

		// Path-based validation
		{"valid path name", "", "/my-app-123/api", false, ""},
		{"invalid path name", "", "/my_app/api", true, "invalid characters"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := &httpx.ProxyHeaders{
				Method: "GET",
				URI:    tt.path,
				Proto:  "HTTP/1.1",
				Headers: []httpx.Header{
					{Name: "Host", Value: tt.host},
				},
			}

			config := HostExtractConfig{
				BaseDomain:      "example.com",
				AllowPathPrefix: true,
				ValidateNames:   true, // Validation enabled
			}

			_, err := ExtractHost(headers, config)

			if tt.wantError {
				if err == nil {
					t.Errorf("ExtractHost() expected error, got nil")
					return
				}
				if tt.errorMsg != "" && !strings.Contains(err.Error(), tt.errorMsg) {
					t.Errorf("ExtractHost() error = %q, want to contain %q", err.Error(), tt.errorMsg)
				}
			} else {
				if err != nil {
					t.Errorf("ExtractHost() unexpected error: %v", err)
				}
			}
		})
	}
}

func TestExtractHost_NilHeaders(t *testing.T) {
	config := HostExtractConfig{
		BaseDomain: "example.com",
	}

	_, err := ExtractHost(nil, config)
	if err == nil {
		t.Error("ExtractHost(nil) expected error, got nil")
	}
	if !strings.Contains(err.Error(), "cannot be nil") {
		t.Errorf("ExtractHost(nil) error = %q, want to contain 'cannot be nil'", err.Error())
	}
}

func TestValidateDNSLabel(t *testing.T) {
	tests := []struct {
		name      string
		label     string
		wantError bool
	}{
		// Valid
		{"simple", "myapp", false},
		{"with hyphen", "my-app", false},
		{"with numbers", "app123", false},
		{"mixed", "my-app-123", false},
		{"single char", "a", false},
		{"max length", strings.Repeat("a", 63), false},
		{"starts with number", "1app", false},
		{"ends with number", "app1", false},

		// Invalid
		{"empty", "", true},
		{"too long", strings.Repeat("a", 64), true},
		{"starts with hyphen", "-app", true},
		{"ends with hyphen", "app-", true},
		{"only hyphen", "-", true},
		{"underscore", "my_app", true},
		{"dot", "my.app", true},
		{"space", "my app", true},
		{"special chars", "my@app", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDNSLabel(tt.label)
			if tt.wantError {
				if err == nil {
					t.Errorf("validateDNSLabel(%q) expected error, got nil", tt.label)
				}
			} else {
				if err != nil {
					t.Errorf("validateDNSLabel(%q) unexpected error: %v", tt.label, err)
				}
			}
		})
	}
}

func TestExtractFromHost(t *testing.T) {
	tests := []struct {
		name       string
		host       string
		baseDomain string
		want       string
	}{
		{"simple", "myapp.example.com", "example.com", "myapp"},
		{"with port", "myapp.example.com:8080", "example.com", "myapp"},
		{"multi-level", "a.b.example.com", "example.com", "b"},
		{"no base domain", "myapp.example.com", "", "myapp"},
		{"single label no base", "localhost", "", "localhost"},
		{"mismatch", "myapp.other.com", "example.com", ""},
		{"bare domain", "example.com", "example.com", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractFromHost(tt.host, tt.baseDomain)
			if got != tt.want {
				t.Errorf("extractFromHost(%q, %q) = %q, want %q", tt.host, tt.baseDomain, got, tt.want)
			}
		})
	}
}

func TestExtractFromPath(t *testing.T) {
	tests := []struct {
		name          string
		path          string
		wantName      string
		wantRewritten string
	}{
		{"simple", "/myapp/api", "myapp", "/api"},
		{"single segment", "/myapp", "myapp", "/"},
		{"trailing slash", "/myapp/", "myapp", "/"},
		{"deep path", "/myapp/a/b/c", "myapp", "/a/b/c"},
		{"root", "/", "", ""},
		{"no slash", "myapp", "", ""},
		{"empty", "", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotName, gotRewritten := extractFromPath(tt.path)
			if gotName != tt.wantName {
				t.Errorf("extractFromPath(%q) name = %q, want %q", tt.path, gotName, tt.wantName)
			}
			if gotRewritten != tt.wantRewritten {
				t.Errorf("extractFromPath(%q) rewritten = %q, want %q", tt.path, gotRewritten, tt.wantRewritten)
			}
		})
	}
}

// Benchmarks
func BenchmarkExtractHost_Domain(b *testing.B) {
	headers := &httpx.ProxyHeaders{
		Method: "GET",
		URI:    "/api/users",
		Proto:  "HTTP/1.1",
		Headers: []httpx.Header{
			{Name: "Host", Value: "myapp.example.com"},
		},
	}
	config := HostExtractConfig{
		BaseDomain:    "example.com",
		ValidateNames: true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ExtractHost(headers, config)
	}
}

func BenchmarkExtractHost_Path(b *testing.B) {
	headers := &httpx.ProxyHeaders{
		Method: "GET",
		URI:    "/myapp/api/users",
		Proto:  "HTTP/1.1",
		Headers: []httpx.Header{
			{Name: "Host", Value: ""},
		},
	}
	config := HostExtractConfig{
		AllowPathPrefix: true,
		ValidateNames:   true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ExtractHost(headers, config)
	}
}
