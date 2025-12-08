package routing

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/matst80/showoff/internal/httpx"
)

// HostExtractConfig configures host extraction behavior for routing client requests.
type HostExtractConfig struct {
	// BaseDomain specifies the domain suffix for subdomain-based routing (e.g., "example.com").
	// If set, extracts client name from "name.example.com" Host headers.
	// If empty, uses legacy behavior (first label of any host).
	BaseDomain string

	// AllowPathPrefix enables path-based routing as fallback (e.g., "/name/path").
	// When domain extraction fails and this is true, extracts name from URI path prefix.
	AllowPathPrefix bool

	// ValidateNames when true validates extracted names are DNS-safe (alphanumeric + hyphen).
	ValidateNames bool
}

// ExtractionMethod indicates how the client name was determined.
type ExtractionMethod string

const (
	// MethodDomain indicates name was extracted from Host header subdomain.
	MethodDomain ExtractionMethod = "domain"

	// MethodPath indicates name was extracted from URI path prefix.
	MethodPath ExtractionMethod = "path"

	// MethodNone indicates no name could be extracted.
	MethodNone ExtractionMethod = "none"
)

// HostExtractResult contains the result of host extraction with observability metadata.
type HostExtractResult struct {
	// Host is the full Host header value (e.g., "name.example.com:8080").
	Host string

	// Name is the extracted client routing name (e.g., "name").
	// Empty if extraction failed.
	Name string

	// Method indicates how the name was extracted (domain, path, or none).
	Method ExtractionMethod

	// Original path before any rewriting (for path-based extraction).
	OriginalPath string

	// RewrittenPath is the path with the name prefix removed (for path-based routing).
	// Empty if no path rewriting occurred.
	RewrittenPath string
}

// DNS label validation pattern: alphanumeric and hyphens, cannot start/end with hyphen.
var dnsLabelPattern = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

// ExtractHost extracts the client routing name from HTTP request headers.
// It attempts multiple extraction strategies in order:
//  1. Domain-based: Extract from Host header subdomain (if BaseDomain configured)
//  2. Path-based: Extract from URI path prefix like /name/path (if AllowPathPrefix enabled)
//
// Returns HostExtractResult with extraction details for observability and debugging.
// Returns error if extraction fails or validation fails (when enabled).
func ExtractHost(headers *httpx.ProxyHeaders, config HostExtractConfig) (*HostExtractResult, error) {
	if headers == nil {
		return nil, fmt.Errorf("headers cannot be nil")
	}

	result := &HostExtractResult{
		Host:         headers.Get("Host"),
		Method:       MethodNone,
		OriginalPath: headers.URI,
	}

	// Strategy 1: Domain-based extraction from Host header
	if result.Host != "" {
		name := extractFromHost(result.Host, config.BaseDomain)
		if name != "" {
			if config.ValidateNames {
				if err := validateDNSLabel(name); err != nil {
					return nil, fmt.Errorf("invalid client name from host %q: %w", result.Host, err)
				}
			}
			result.Name = name
			result.Method = MethodDomain
			return result, nil
		}
	}

	// Strategy 2: Path-based extraction (fallback)
	if config.AllowPathPrefix && headers.URI != "" {
		name, rewrittenPath := extractFromPath(headers.URI)
		if name != "" {
			if config.ValidateNames {
				if err := validateDNSLabel(name); err != nil {
					return nil, fmt.Errorf("invalid client name from path %q: %w", headers.URI, err)
				}
			}
			result.Name = name
			result.Method = MethodPath
			result.RewrittenPath = rewrittenPath
			return result, nil
		}
	}

	// No extraction strategy succeeded
	return result, fmt.Errorf("could not extract client name from host %q or path %q", result.Host, headers.URI)
}

// extractFromHost extracts client name from Host header.
// If baseDomain is set: extracts from "name.basedomain.com" -> "name"
// If baseDomain is empty: uses first label "name.example.com" -> "name" (legacy)
func extractFromHost(host, baseDomain string) string {
	// Strip port if present (e.g., "example.com:8080" -> "example.com")
	if colonIdx := strings.Index(host, ":"); colonIdx != -1 {
		host = host[:colonIdx]
	}

	// Normalize to lowercase for matching
	host = strings.ToLower(host)

	if baseDomain != "" {
		// Domain-based extraction: match "*.basedomain.com"
		suffix := "." + strings.ToLower(baseDomain)
		if strings.HasSuffix(host, suffix) {
			// Extract everything before the base domain
			prefix := strings.TrimSuffix(host, suffix)
			if prefix == "" {
				return "" // Just "basedomain.com" with no subdomain
			}
			// Return the rightmost label (e.g., "a.b.example.com" -> "b")
			labels := strings.Split(prefix, ".")
			return labels[len(labels)-1]
		}
		return "" // Doesn't match base domain
	}

	// Legacy behavior: return first label of any host
	labels := strings.Split(host, ".")
	if len(labels) > 0 && labels[0] != "" {
		return labels[0]
	}

	return ""
}

// extractFromPath extracts client name from URI path prefix.
// Expects format: "/name/rest/of/path" -> ("name", "/rest/of/path")
// Returns ("", "") if path doesn't match pattern or name is empty.
func extractFromPath(path string) (string, string) {
	// Must have at least /name/ structure
	if !strings.HasPrefix(path, "/") {
		return "", ""
	}

	// Split path into segments
	segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(segments) < 1 || segments[0] == "" {
		return "", ""
	}

	name := segments[0]

	// Reconstruct path without first segment
	var rewritten string
	if len(segments) > 1 {
		rewritten = "/" + strings.Join(segments[1:], "/")
	} else {
		rewritten = "/"
	}

	return name, rewritten
}

// validateDNSLabel validates that a name is a valid DNS label (RFC 1123).
// Rules:
//   - 1-63 characters
//   - Alphanumeric and hyphens only
//   - Cannot start or end with hyphen
//   - Case insensitive
func validateDNSLabel(label string) error {
	if label == "" {
		return fmt.Errorf("label cannot be empty")
	}
	if len(label) > 63 {
		return fmt.Errorf("label exceeds 63 characters")
	}
	if !dnsLabelPattern.MatchString(label) {
		return fmt.Errorf("label contains invalid characters or format")
	}
	return nil
}
