# PRD 1: Header Modification Refactoring & Testing

**Status**: Complete ✅
**Priority**: High
**Owner**: TBD
**Created**: 2025-11-20
**Last Updated**: 2025-11-20
**Completed**: 2025-11-20
**Branch**: feature/prd-1-header-modification-refactoring

---

## Problem Statement

### Current State
Header modification logic in the Showoff tunnel system suffers from several critical structural issues:

1. **Embedded Logic**: Header rewriting code is embedded directly in request handlers (`cmd/client/main.go:192-214`), making it impossible to unit test in isolation
2. **Duplication**: Host extraction logic is duplicated in two places:
   - `internal/server/hostparse.go:ExtractName()` - byte-level parsing with naive scanning
   - `cmd/server/listener_handlers.go:227-236` - uses both structured parsing and raw byte fallback
3. **No Test Coverage**: Zero test files exist (`*_test.go`) for header modification logic
4. **Inconsistent Error Handling**:
   - Client falls back to raw proxying on header errors (silent failure)
   - Server aborts connections on header errors (fail-fast)
   - No standardized error recovery strategy
5. **Not Configurable**: Header modification behavior is hardcoded, cannot be configured per-client or per-route

### Impact
- **Maintenance Risk**: Changes to header logic require manual integration testing, high regression risk
- **Debugging Difficulty**: When header issues occur in production, difficult to trace root cause
- **Limited Extensibility**: Cannot add new header modification features without touching core handlers
- **Code Quality**: Duplication and lack of separation of concerns violates best practices

### User Pain Points
While this is primarily internal refactoring, users currently experience:
- Unclear error messages when header processing fails
- No visibility into what header modifications are being applied
- Cannot customize header behavior for specific use cases

---

## Success Criteria

### Must Have
1. **Testability**: All header modification logic extracted into pure, testable functions
2. **Test Coverage**: Minimum 80% test coverage for header modification code
3. **No Duplication**: Single source of truth for host extraction logic
4. **Configurable**: Header modification rules configurable (add, remove, set headers)
5. **Standardized Errors**: Consistent error handling with explicit recovery matrix
6. **Zero Regressions**: All existing header modification behavior preserved exactly
7. **Observability**: Structured logging of all header modifications for debugging (CRITICAL for production)
8. **Security**: Header injection protection (validate values for CRLF)
9. **Separation of Concerns**: Routing logic (`internal/routing`) separate from HTTP parsing (`internal/httpx`)
10. **Performance**: Reusable Modifier instances (no per-request allocation)

### Should Have
11. **Code Readability**: Clear, self-documenting code structure
12. **Documentation**: Package-level godoc explaining architecture + error handling
13. **Config Validation**: Startup validation for ModifierConfig conflicts
14. **Automated Integration Tests**: Not just manual - automated E2E tests

### Nice to Have
15. **Feature Flag**: Toggle between old/new implementation for safe rollout
16. **Metrics**: Prometheus metrics for header modification errors
17. **Property-Based Testing**: Randomized header inputs for edge case discovery

---

## Proposed Solution

### Architecture Overview

**New Package Structure**:
```
internal/
  httpx/
    headers.go          # Core header parsing (existing, minor updates)
    modifier.go         # NEW: Header modification engine
    modifier_test.go    # NEW: Comprehensive tests (80%+ coverage)
    validation.go       # NEW: Header name/value validation (RFC 7230)
    validation_test.go  # NEW: Validation tests
    errors.go           # NEW: Error types and recovery strategies

  routing/              # NEW: Routing logic (separate from HTTP parsing)
    hostextract.go      # NEW: Unified host extraction
    hostextract_test.go # NEW: Host extraction tests
    validation.go       # NEW: Client name validation
```

**Removed**: `internal/server/hostparse.go` (replaced by `internal/routing/hostextract.go`)

### Core Components

#### 1. Header Modifier Engine (`internal/httpx/modifier.go`)
Centralized, configurable header modification with generic operations:
```go
// ModifierConfig defines header modification rules
type ModifierConfig struct {
    // Generic header operations (applied in this order)
    RemoveHeaders []string              // 1. Headers to remove (e.g., ["X-Custom", "Cookie"])
    SetHeaders    map[string]string     // 2. Headers to set/replace (e.g., {"Host": "example.com"})
    AddHeaders    map[string][]string   // 3. Headers to add/append (e.g., {"X-Tag": ["value1", "value2"]})

    // Special behaviors for common operations
    AugmentXFF bool  // 4. Append client IP to X-Forwarded-For (after Add operations)

    // Validation and safety
    ValidateHeaderNames  bool  // Validate header names are RFC 7230 compliant
    ValidateHeaderValues bool  // Validate values don't contain CRLF (injection protection)

    // Observability
    LogModifications bool  // Log all header modifications for debugging
}

// Modifier applies header modifications with proper validation and error handling
type Modifier struct {
    config ModifierConfig
    logger Logger  // Structured logger for observability
}

// Apply executes all configured modifications in defined order
// Returns detailed error on validation or modification failure
func (m *Modifier) Apply(headers *ProxyHeaders, clientIP string) error {
    // 1. Validate configuration conflicts (e.g., Remove and Set same header)
    // 2. Remove headers
    // 3. Set headers (replace existing)
    // 4. Add headers (append to existing)
    // 5. Augment XFF if enabled
    // 6. Validate all modified headers
    // 7. Log modifications if enabled
}

// NewModifier creates a reusable Modifier instance (for performance)
func NewModifier(config ModifierConfig, logger Logger) (*Modifier, error) {
    // Validates config at creation time
}
```

#### 2. Unified Host Extraction (`internal/routing/hostextract.go`)
**NOTE**: Moved to `internal/routing` package - host extraction is routing logic, not HTTP parsing.

Single implementation replacing duplicated logic:
```go
type HostExtractConfig struct {
    BaseDomain      string  // e.g., "example.com" for matching "*.example.com"
    AllowPathPrefix bool    // Allow /name/ path-based routing as fallback
    ValidateNames   bool    // Validate extracted names are DNS-safe
}

type HostExtractResult struct {
    Host   string  // Full host header value
    Name   string  // Extracted client name
    Method string  // How name was extracted (domain, path, etc.)
}

// ExtractHost extracts client routing name from HTTP headers
// Returns detailed result with extraction method for observability
func ExtractHost(headers *httpx.ProxyHeaders, config HostExtractConfig) (*HostExtractResult, error) {
    // 1. Try domain-based extraction (*.baseDomain)
    // 2. Try path-based extraction (/name/path) if enabled
    // 3. Validate extracted name if enabled
    // 4. Return detailed result for logging
}
```

#### 3. Standardized Error Handling
Define clear error types and explicit recovery strategies:
```go
type ErrorType int

const (
    ErrorTypeParse        ErrorType = iota  // Malformed HTTP headers
    ErrorTypeValidation                     // Invalid header names/values
    ErrorTypeModification                   // Modification operation failed
    ErrorTypeConfig                         // Invalid configuration
)

type HeaderError struct {
    Type     ErrorType
    Message  string
    Field    string  // Which header caused the error
    Wrapped  error
}

func (e *HeaderError) Error() string {
    return fmt.Sprintf("%s error: %s (field: %s): %v", e.Type, e.Message, e.Field, e.Wrapped)
}

// Error Recovery Strategy Matrix
//
// | Error Type          | Client Behavior              | Server Behavior           |
// |---------------------|------------------------------|---------------------------|
// | ParseError          | Close connection, log error  | Return 400 Bad Request    |
// | ValidationError     | Close connection, log error  | Return 400 Bad Request    |
// | ModificationError   | Forward original headers*    | Return 500 Internal Error |
// | ConfigError         | Fail at startup              | Fail at startup           |
//
// * Client fallback to original headers is LOGGED and COUNTED for monitoring
```

### Client Refactoring
**Before** (`cmd/client/main.go:149-161`):
```go
modified, bodyRemainder, err := readAndMaybeRewriteHeaders(rd, cfg.StripHost, cfg.HostRewrite)
if err != nil {
    log.Printf("header rewrite error (forwarding raw): %v", err)
    // Falls back to raw proxy - INCONSISTENT ERROR HANDLING
}
```

**After** (with reusable Modifier for performance):
```go
// In main.go init or config setup (create once, reuse many times)
var headerModifier *httpx.Modifier

func setupModifier(cfg *Config) error {
    modConfig := httpx.ModifierConfig{
        RemoveHeaders: cfg.RemoveHeaders,  // From config file
        SetHeaders:    cfg.SetHeaders,
        AddHeaders:    cfg.AddHeaders,
        ValidateHeaderNames:  true,
        ValidateHeaderValues: true,
        LogModifications:     cfg.Debug,
    }

    var err error
    headerModifier, err = httpx.NewModifier(modConfig, logger)
    if err != nil {
        return fmt.Errorf("invalid header config: %w", err)
    }
    return nil
}

// In request handling (reuse modifier instance)
func handleRequest(req proto.Request, cfg *Config) {
    parsed, err := httpx.ParseRequest(rd, maxHeaderSize, nil)
    if err != nil {
        handleHeaderError(err, local, dataConn)  // Standardized: close connection
        return
    }

    if err := headerModifier.Apply(parsed, ""); err != nil {
        handleHeaderError(err, local, dataConn)  // Standardized: close connection
        return
    }

    // Continue with modified headers...
}
```

### Server Refactoring
Replace duplicated host extraction with unified routing package:
```go
// Use new routing package (not httpx - separation of concerns)
hostConfig := routing.HostExtractConfig{
    BaseDomain:    cfg.BaseDomain,
    AllowPathPrefix: true,
    ValidateNames:   true,
}

result, err := routing.ExtractHost(parsed, hostConfig)
if err != nil {
    return handleHeaderError(err, c)  // Standardized: return 400
}

// Log extraction method for observability
obs.Info("routing.extracted", obs.Fields{
    "name":   result.Name,
    "host":   result.Host,
    "method": result.Method,  // "domain" or "path"
})

// Use extracted name for routing
sess := state.getClient(result.Name)
```

---

## Technical Approach

### Phase 1: Extract & Test (Big Bang Refactor)
1. Create new `internal/httpx/modifier.go` with all header modification logic
2. Create new `internal/httpx/hostextract.go` unifying host extraction
3. Write comprehensive tests for both (target 80%+ coverage)
4. Add error types and standardized handling

### Phase 2: Replace Client Logic
1. Update `cmd/client/main.go` to use new modifier
2. Update `cmd/client/config.go` to create ModifierConfig
3. Remove old `readAndMaybeRewriteHeaders` function
4. Verify behavior with integration tests

### Phase 3: Replace Server Logic
1. Update `cmd/server/listener_handlers.go` to use unified host extraction
2. Remove `internal/server/hostparse.go` (now redundant)
3. Update server to use standardized error handling
4. Verify behavior with integration tests

### Phase 4: Configuration & Documentation
1. Add configuration validation at startup
2. Update godoc for all new packages
3. Add examples in package documentation

---

## Implementation Milestones

- [ ] **M1: Core Refactoring Complete**
  - New `modifier.go` and `hostextract.go` packages created
  - All header modification logic extracted from handlers
  - Zero duplication, single source of truth established
  - Success: `go build` succeeds, new packages compile

- [ ] **M2: Test Coverage Achieved**
  - Comprehensive test suite written (80%+ coverage)
  - All edge cases covered (malformed headers, empty values, encoding issues)
  - Error handling paths fully tested
  - Success: `go test ./internal/httpx/... -cover` shows ≥80% coverage

- [ ] **M3: Client Integration Complete**
  - Client code refactored to use new packages
  - Old embedded logic removed
  - Standardized error handling implemented
  - Success: Client tunnels work identically to before refactor

- [ ] **M4: Server Integration Complete**
  - Server code refactored to use unified host extraction
  - `internal/server/hostparse.go` removed
  - Standardized error handling implemented
  - Success: Server routing works identically to before refactor

- [ ] **M5: Configuration System Validated**
  - Header modification configurable via flags
  - Configuration validation at startup
  - Invalid configs rejected with clear errors
  - Success: All config combinations tested and validated

- [ ] **M6: Regression Testing Passed**
  - Full integration test suite run
  - All existing header modification scenarios verified
  - Performance benchmarks show no degradation
  - Success: No behavioral changes detected vs baseline

- [ ] **M7: Documentation & Examples Complete**
  - Package godoc written for all new code
  - Configuration examples documented
  - Error handling patterns documented
  - Success: `go doc internal/httpx` shows complete, clear documentation

- [ ] **M8: Code Review & Merge Ready**
  - Code review completed
  - All feedback addressed
  - CI/CD pipeline passes
  - Success: PR approved and merged to main

---

## Dependencies & Risks

### Dependencies
- None - this is self-contained refactoring

### Risks

| Risk | Likelihood | Impact | Mitigation |
|------|-----------|--------|------------|
| Behavior regression | **HIGH** | **CRITICAL** | 1. Comprehensive unit tests before refactor<br>2. Automated integration tests<br>3. Feature flag for gradual rollout<br>4. Shadow mode testing (run both old/new, compare) |
| Performance degradation | Medium | High | 1. Benchmark existing code as baseline<br>2. Reuse Modifier instances (no per-request alloc)<br>3. Profile memory allocations before/after |
| Breaking existing clients | Medium | **CRITICAL** | 1. Maintain exact same behavior<br>2. Automated E2E tests<br>3. Staging environment validation |
| Configuration complexity | Medium | Medium | 1. Use YAML/JSON config file (not flags)<br>2. Validate config at startup<br>3. Provide config examples and docs |
| Big-bang refactor risk | **HIGH** | High | 1. Feature flag to toggle old/new<br>2. Rollback procedure documented<br>3. Canary deployment strategy |
| Header injection security | Low | **CRITICAL** | 1. Mandatory CRLF validation in values<br>2. RFC 7230 compliant header name validation<br>3. Security review of validation code |

### Critical Risk: Big Bang Approach
The "big bang" refactor is HIGH RISK. Mitigation strategy:
1. **Feature Flag**: `USE_NEW_HEADER_MODIFIER=false` (default) to enable gradual rollout
2. **Shadow Mode**: Run both old and new in parallel, log discrepancies (don't fail on mismatch)
3. **Automated Tests**: Must have automated integration tests, not just manual
4. **Rollback**: Clear rollback procedure (revert flag, deploy)

### Open Questions
1. ~~Should we add structured logging?~~ **RESOLVED**: YES - moved to "Must Have"
2. Configuration format: YAML file vs JSON vs TOML? **DECISION NEEDED**
3. Should we support hot-reload of header config? (Out of scope for v1)

---

## Testing Strategy

### Unit Tests (New - HIGH PRIORITY)
- `modifier_test.go`: Test all modification scenarios
  - Remove headers (single, multiple, non-existent)
  - Set headers (new, replace existing, conflict with remove)
  - Add headers (single value, multiple values, append to existing)
  - AugmentXFF (empty IP, existing XFF, new XFF)
  - Order of operations verification
- `hostextract_test.go`: Test all extraction paths
  - Domain-based (*.basedomain.com)
  - Path-based (/name/path)
  - Edge cases (no host header, malformed host, empty subdomain)
- `validation_test.go`: Header validation
  - RFC 7230 compliant header names
  - CRLF injection attempts
  - Invalid characters in values
- `errors_test.go`: Error handling paths

### Integration Tests (AUTOMATED - Not Manual)
**Required**: Automated end-to-end tests using real client/server instances
- Scenario 1: Header removal (verify removed headers don't reach target)
- Scenario 2: Header injection (add custom headers, verify received)
- Scenario 3: Host rewriting (verify target receives rewritten host)
- Scenario 4: Malformed headers (verify proper error responses)
- Scenario 5: Large headers (near 64KB limit)
- Scenario 6: PROXY protocol with header modification

**Implementation**: Use Go's `httptest` or spin up real server/client in tests

### Property-Based Tests (Nice to Have)
- Use `gopter` or `rapid` for property-based testing
- Generate random valid headers, verify modifications preserve RFC compliance
- Fuzz testing for malformed/malicious headers

### Performance Tests (REQUIRED)
- Benchmark existing `readAndMaybeRewriteHeaders` as baseline
- Benchmark new `Modifier.Apply` under same conditions
- Memory allocation profile (should be ZERO new allocs per request with reusable Modifier)
- Throughput comparison (requests/second should be identical ±5%)

### Test Coverage Target
- Minimum 80% coverage for `internal/httpx/*` and `internal/routing/*`
- 100% coverage for critical paths (modifier, host extraction, validation)
- All error paths must be tested

---

## Documentation Requirements

### Code Documentation
- Package-level godoc for `internal/httpx` explaining architecture
- Function-level godoc for all public APIs
- Inline comments for complex logic (especially error handling)

### Examples
- Example usage of ModifierConfig
- Example usage of HostExtractConfig
- Example error handling patterns

### Architecture Documentation
- Update `ARCHITECTURE.md` to reflect new header modification architecture
- Document error handling strategy

---

## Success Metrics

### Code Quality
- [ ] Test coverage ≥ 80%
- [ ] Zero code duplication for host extraction
- [ ] All header logic in dedicated packages
- [ ] Consistent error handling patterns

### Functional
- [ ] All existing header modification scenarios work identically
- [ ] New configuration system works correctly
- [ ] Error messages are clear and actionable

### Performance
- [ ] No measurable latency increase (<5% acceptable)
- [ ] No memory allocation increase
- [ ] No throughput decrease

---

## Out of Scope

This PRD explicitly **excludes**:
- HTTP/2 or HTTP/3 support (remains HTTP/1.x only)
- Advanced routing features (load balancing, A/B testing)
- Header transformation beyond add/remove/set (e.g., regex-based rewriting)
- Performance optimizations beyond "no regression" (future optimization PRD)
- User-facing protocol changes (internal refactoring only)
- Hot-reload of configuration (restart required for config changes)
- Rate limiting or quota management

### Clarification: What IS In Scope
- **Configurability**: Add/remove/set headers is IN SCOPE (this is the core feature)
- **Security**: Header injection protection IS IN SCOPE (critical for safety)
- **Observability**: Logging header modifications IS IN SCOPE (must have for debugging)

---

## Timeline Estimate

**Total Effort**: ~5-7 days for experienced Go developer

**Breakdown**:
- **Phase 1** (Extract & Test): 2 days
  - Create `modifier.go`, `hostextract.go`, `validation.go`, `errors.go`
  - Write comprehensive unit tests (80%+ coverage)
  - Implement RFC 7230 validation
- **Phase 2** (Integration Tests): 1.5 days
  - Write automated E2E tests (6+ scenarios)
  - Set up test infrastructure
  - Baseline performance benchmarks
- **Phase 3** (Client Integration): 1 day
  - Refactor client code to use new packages
  - Update config to support new ModifierConfig
  - Remove old code
- **Phase 4** (Server Integration): 1 day
  - Refactor server to use `internal/routing`
  - Remove `internal/server/hostparse.go`
  - Update error handling
- **Phase 5** (Config & Docs): 0.5 days
  - YAML config file format
  - Config validation at startup
  - Update ARCHITECTURE.md
  - Package godoc
- **Phase 6** (Validation & Review): 1 day
  - Run full test suite
  - Performance comparison
  - Code review
  - Bug fixes

**Note**: Timeline assumes feature flag implementation is out of scope for v1 (adds +0.5 days if included)

---

---

## Configuration Format Design

### Proposed: YAML Configuration File

**File**: `config/headers.yaml` (or specified via `--header-config` flag)

```yaml
# Header modification configuration
modifiers:
  # Headers to remove from requests before forwarding
  remove_headers:
    - "Cookie"
    - "X-Internal-Auth"

  # Headers to set/replace (overwrites existing values)
  set_headers:
    Host: "internal.example.com"
    X-Forwarded-Proto: "https"

  # Headers to add (appends if already exists)
  add_headers:
    X-Proxy-Name:
      - "showoff-tunnel"
    X-Custom-Tag:
      - "value1"
      - "value2"

  # Special behaviors
  augment_xff: true  # Append client IP to X-Forwarded-For

  # Validation (recommended: true for production)
  validate_header_names: true
  validate_header_values: true  # CRLF injection protection

  # Observability
  log_modifications: false  # Enable for debugging (verbose)
```

**Why YAML over flags**:
- Flags cannot easily represent maps/lists (would need JSON string in flag)
- YAML is more readable for complex configs
- Allows comments for documentation
- Easier to version control
- Standard in Go ecosystem (viper, koanf)

**Flag fallback**: Support `--header-config=/path/to/headers.yaml` to specify config file

---

## Progress Log

### 2025-11-20 - Initial Creation
- PRD created based on comprehensive structural analysis
- Identified 8 major milestones
- Defined 10 must-have success criteria (including observability, security)
- Status: Ready for review

### 2025-11-20 - Major Revisions Based on Feedback
- **IMPROVED**: ModifierConfig design - now supports generic add/remove/set headers
- **IMPROVED**: Separation of concerns - routing logic moved to `internal/routing`
- **IMPROVED**: Error handling - explicit recovery matrix defined
- **IMPROVED**: Observability - promoted from "nice to have" to "must have"
- **ADDED**: Security requirement - CRLF injection protection
- **ADDED**: Performance requirement - reusable Modifier instances
- **ADDED**: YAML configuration format design
- **UPDATED**: Risks - big-bang approach flagged as HIGH RISK with mitigation
- **UPDATED**: Testing strategy - automated integration tests required (not manual)
- **UPDATED**: Timeline - 5-7 days (was 3-5 days, unrealistic)
- Status: **Ready for implementation after design review**

### 2025-11-20 - Implementation Started
- **STARTED**: Implementation kickoff via `/work-start 1`
- **CREATED**: Feature branch `feature/prd-1-header-modification-refactoring`
- **VALIDATED**: All readiness checks passed (requirements, docs, DoD)
- **ANALYZED**: Critical path - foundation layer (errors/validation) is zero-dependency blocker
- **DEFINED**: First task - Create foundation layer with error handling & validation
- **SCOPE**: `internal/httpx/errors.go`, `validation.go`, and comprehensive tests
- **TARGET**: 95%+ test coverage for foundation components
- **RATIONALE**: Zero dependencies, enables all downstream work, low risk, quick win
- Status: **In Progress** - Starting foundation implementation
