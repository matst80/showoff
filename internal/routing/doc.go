// Package routing provides client routing logic for the Showoff tunnel system.
//
// # Overview
//
// This package handles extraction of client routing names from HTTP headers, enabling
// the server to route incoming public requests to the correct connected client.
// It supports multiple routing strategies with comprehensive validation and observability.
//
// # Routing Strategies
//
// The package supports two routing methods, attempted in order:
//
// 1. Domain-Based Routing (Primary):
//   - Extracts client name from Host header subdomain
//   - Example: "demo.example.com" → client name "demo"
//   - Requires BaseDomain configuration (e.g., "example.com")
//   - Most common in production deployments
//
// 2. Path-Based Routing (Fallback):
//   - Extracts client name from URI path prefix
//   - Example: "/demo/api/users" → client name "demo", path "/api/users"
//   - Requires AllowPathPrefix=true in config
//   - Useful for single-domain deployments or development
//
// # Core Components
//
// HostExtractConfig:
//   - Configuration for extraction behavior
//   - BaseDomain: Domain suffix for subdomain matching
//   - AllowPathPrefix: Enable path-based fallback
//   - ValidateNames: Enforce DNS-safe name validation
//
// HostExtractResult:
//   - Detailed extraction result with observability metadata
//   - Host: Original Host header value
//   - Name: Extracted client routing name
//   - Method: How name was extracted (domain/path/none)
//   - Original/Rewritten paths for path-based routing
//
// ExtractHost:
//   - Main extraction function with multiple strategies
//   - Returns detailed result for logging and debugging
//   - Validates names when configured (DNS-safe)
//
// # Usage Example
//
// Domain-based routing (production):
//
//	config := routing.HostExtractConfig{
//	    BaseDomain:      "tunnel.example.com",
//	    AllowPathPrefix: false,
//	    ValidateNames:   true,
//	}
//
//	result, err := routing.ExtractHost(headers, config)
//	if err != nil {
//	    return fmt.Errorf("routing failed: %w", err)
//	}
//
//	// Log extraction details for observability
//	log.Info("client routed", map[string]interface{}{
//	    "name":   result.Name,
//	    "host":   result.Host,
//	    "method": result.Method,
//	})
//
//	// Route to client session
//	session := state.GetClient(result.Name)
//
// Path-based routing (development):
//
//	config := routing.HostExtractConfig{
//	    BaseDomain:      "",
//	    AllowPathPrefix: true,
//	    ValidateNames:   true,
//	}
//
//	result, err := routing.ExtractHost(headers, config)
//	if err != nil {
//	    return err
//	}
//
//	// Use rewritten path for proxying
//	headers.URI = result.RewrittenPath
//	session := state.GetClient(result.Name)
//
// # Validation
//
// When ValidateNames is enabled, extracted client names must be DNS-safe:
//   - Alphanumeric characters and hyphens only
//   - Cannot start or end with hyphen
//   - Maximum 63 characters (DNS label limit)
//   - Case-insensitive (normalized to lowercase)
//
// This prevents:
//   - Special characters that could cause security issues
//   - Invalid DNS names that wouldn't work with wildcard certs
//   - Name collision attacks using Unicode lookalikes
//
// # Error Handling
//
// ExtractHost returns errors in these cases:
//   - nil headers provided
//   - No Host header present in request
//   - Name extraction failed (no matching strategy)
//   - Name validation failed (invalid characters when ValidateNames=true)
//   - Empty name extracted (after trimming)
//
// All errors include detailed context for debugging.
//
// # Observability
//
// HostExtractResult provides rich metadata for logging and monitoring:
//   - Method field shows which extraction strategy succeeded
//   - Host field preserves original value for audit logs
//   - OriginalPath/RewrittenPath track path rewriting
//
// Recommended logging:
//
//	log.Debug("extraction.success", map[string]interface{}{
//	    "name":           result.Name,
//	    "host":           result.Host,
//	    "method":         result.Method,
//	    "original_path":  result.OriginalPath,
//	    "rewritten_path": result.RewrittenPath,
//	})
//
// # Migration from Old Implementation
//
// This package replaces:
//   - internal/server/hostparse.go (removed)
//   - Duplicate extraction logic in listener_handlers.go
//
// Key differences:
//   - Single source of truth for extraction logic
//   - Explicit configuration vs. hardcoded behavior
//   - Detailed results for observability
//   - Comprehensive validation options
//   - 96%+ test coverage vs. no tests
//
// # Design Principles
//
//  1. Separation of Concerns: Routing logic separate from HTTP parsing (internal/httpx)
//  2. Testability: Pure functions with comprehensive test coverage (96%+)
//  3. Observability: Detailed results enable debugging and monitoring
//  4. Security: DNS-safe validation prevents injection and spoofing
//  5. Flexibility: Multiple strategies with explicit configuration
//
// # Performance Characteristics
//
// - O(1) domain extraction (simple string operations)
// - O(1) path extraction (regex-free splitting)
// - O(n) validation (n = length of name, max 63 chars)
// - Single regex compile (cached globally for DNS validation)
// - No allocations beyond result struct
//
// # Package Structure
//
//	routing/
//	  doc.go           - Package documentation (this file)
//	  hostextract.go   - Host extraction logic and configuration
//	  *_test.go        - Comprehensive test suite (96%+ coverage)
//
// # Related Packages
//
// - internal/httpx: HTTP header parsing (ProxyHeaders dependency)
// - cmd/server/listener_handlers.go: Uses ExtractHost for routing
// - internal/server/state_interface.go: Client session lookup
//
package routing
