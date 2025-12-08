// Package httpx provides HTTP header parsing, modification, and validation for the Showoff tunnel system.
//
// # Overview
//
// This package implements a secure, testable, and configurable header modification pipeline
// with RFC 7230 validation and comprehensive error handling. It replaces embedded header
// manipulation logic with a centralized, reusable architecture.
//
// # Core Components
//
// Header Parsing (headers.go):
//   - Parse HTTP/1.x request start-line and headers
//   - Size limits prevent DoS attacks (configurable, default 32KB)
//   - Preserves original header case for compatibility
//
// Modifier Engine (modifier.go):
//   - Configurable header operations: Remove, Set, Add
//   - X-Forwarded-For augmentation with client IP
//   - Reusable instances for zero per-request allocation
//   - Optional structured logging for debugging
//
// Validation (validation.go):
//   - RFC 7230 compliant header name validation
//   - CRLF injection detection (prevents header smuggling)
//   - Control character detection in header values
//
// Error Handling (errors.go):
//   - Typed errors: ParseError, ValidationError, ModificationError
//   - Explicit recovery strategies for each error type
//   - Detailed context (field name, operation, underlying cause)
//
// # Usage Example
//
// Creating a reusable modifier:
//
//	config := httpx.ModifierConfig{
//	    RemoveHeaders: []string{"Cookie", "Authorization"},
//	    SetHeaders:    map[string]string{"Host": "internal.example.com"},
//	    AddHeaders:    map[string][]string{"X-Proxy": {"showoff"}},
//	    AugmentXFF:    true,
//	    ValidateHeaderNames:  true,
//	    ValidateHeaderValues: true,
//	    LogModifications:     false,
//	}
//
//	modifier, err := httpx.NewModifier(config, logger)
//	if err != nil {
//	    log.Fatalf("invalid config: %v", err)
//	}
//
// Parsing and modifying headers:
//
//	parsed, err := httpx.ParseRequest(reader, 65536, nil)
//	if err != nil {
//	    return httpx.HandleParseError(err)
//	}
//
//	if err := modifier.Apply(parsed, clientIP); err != nil {
//	    return httpx.HandleModificationError(err)
//	}
//
//	// Use modified headers...
//
// # Error Recovery Strategy
//
// The package defines explicit recovery behavior for each error type:
//
//	┌──────────────────┬─────────────────────────┬──────────────────────┐
//	│ Error Type       │ Client Behavior         │ Server Behavior      │
//	├──────────────────┼─────────────────────────┼──────────────────────┤
//	│ ParseError       │ Close connection        │ 400 Bad Request      │
//	│ ValidationError  │ Close connection        │ 400 Bad Request      │
//	│ ModificationError│ Close connection        │ 500 Internal Error   │
//	│ ConfigError      │ Fail at startup         │ Fail at startup      │
//	└──────────────────┴─────────────────────────┴──────────────────────┘
//
// # Security Considerations
//
// - Header name validation prevents malformed requests from bypassing security
// - CRLF validation (ValidateHeaderValues) is CRITICAL to prevent header injection
// - Size limits prevent memory exhaustion attacks
// - All validation is mandatory in production (set ValidateHeader* flags to true)
//
// # Performance Characteristics
//
// - Zero allocation per request when using reusable Modifier instances
// - Single-pass header parsing with minimal buffering
// - O(n) complexity for header operations (n = number of headers)
// - No regex or complex pattern matching in hot paths
//
// # Design Principles
//
//  1. Testability: All logic in pure, testable functions (85%+ test coverage)
//  2. Security: Mandatory validation prevents injection attacks
//  3. Performance: Reusable instances, zero per-request allocation
//  4. Observability: Structured logging for production debugging
//  5. Separation of Concerns: HTTP parsing separate from routing logic
//
// # Package Structure
//
//	httpx/
//	  doc.go           - Package documentation (this file)
//	  headers.go       - HTTP parsing (ParseRequest, ProxyHeaders)
//	  modifier.go      - Header modification engine (Modifier, ModifierConfig)
//	  validation.go    - RFC 7230 validation and security checks
//	  errors.go        - Error types and recovery strategies
//	  *_test.go        - Comprehensive test suite
//
// # Related Packages
//
// - internal/routing: Client routing and host extraction (separate concern)
// - internal/obs: Structured logging (Logger interface implementation)
//
package httpx
