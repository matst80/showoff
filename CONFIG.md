# Showoff Configuration Guide

This guide covers configuration options for the Showoff tunnel system, focusing on header modification capabilities.

## Configuration Methods

### Command-Line Flags (Current)

All configuration is currently done via command-line flags:

**Client flags:**
```bash
showoff-client \
  -server=show.example.com:9000 \
  -data=show.example.com:9001 \
  -name=demo \
  -token=secret123 \
  -target=127.0.0.1:3000 \
  -strip-host \
  -host-rewrite="internal.example.com"
```

**Server flags:**
See `showoff-server --help` for complete list.

### YAML Configuration (Planned)

YAML-based configuration is designed but not yet implemented. When available, use:

```bash
showoff-client --header-config=config/headers.yaml
```

See `config/headers.example.yaml` for format and examples.

## Header Modification

### Overview

The Showoff client can modify HTTP headers before forwarding requests to your local service. This enables:

- **Security**: Remove sensitive headers (cookies, auth tokens)
- **Compatibility**: Rewrite Host headers for virtual hosting
- **Observability**: Add custom headers for tracking and debugging
- **Protocol adaptation**: Normalize headers across different clients

### Configuration Structure

Header modifications are applied in a specific order for predictable behavior:

```
1. Remove headers    → Delete specified headers
2. Set headers       → Add or replace headers
3. Add headers       → Append headers (allows multiples)
4. Augment XFF       → Append client IP to X-Forwarded-For
5. Validate          → Check RFC 7230 compliance and security
```

### ModifierConfig Fields

#### RemoveHeaders ([]string)

Remove headers from requests before forwarding.

**Use cases:**
- Strip authentication headers that shouldn't reach local service
- Remove cookies for stateless services
- Clean up internal proxy headers

**Example (YAML):**
```yaml
modifiers:
  remove_headers:
    - "Cookie"
    - "Authorization"
    - "X-Internal-Auth"
```

**Example (Go code):**
```go
config := httpx.ModifierConfig{
    RemoveHeaders: []string{"Cookie", "Authorization"},
}
```

**Current CLI equivalent:**
```bash
-strip-host  # Removes Host header only
```

#### SetHeaders (map[string]string)

Set or replace header values. If header exists, it's replaced. If not, it's added.

**Use cases:**
- Rewrite Host header for virtual hosting
- Override X-Forwarded-Proto for HTTPS-only services
- Set fixed headers for consistent backend behavior

**Example (YAML):**
```yaml
modifiers:
  set_headers:
    Host: "internal.example.com"
    X-Forwarded-Proto: "https"
```

**Example (Go code):**
```go
config := httpx.ModifierConfig{
    SetHeaders: map[string]string{
        "Host": "internal.example.com",
        "X-Forwarded-Proto": "https",
    },
}
```

**Current CLI equivalent:**
```bash
-host-rewrite="internal.example.com"  # Sets Host header only
```

#### AddHeaders (map[string][]string)

Add headers without removing existing ones. Supports multiple values for the same header name.

**Use cases:**
- Tag requests with environment/version information
- Add custom identification headers
- Preserve existing headers while adding new ones

**Example (YAML):**
```yaml
modifiers:
  add_headers:
    X-Proxy-Name:
      - "showoff-tunnel"
    X-Environment:
      - "production"
    X-Custom:
      - "value1"
      - "value2"  # Multiple values for same header
```

**Example (Go code):**
```go
config := httpx.ModifierConfig{
    AddHeaders: map[string][]string{
        "X-Proxy-Name": {"showoff-tunnel"},
        "X-Environment": {"production"},
        "X-Custom": {"value1", "value2"},
    },
}
```

**Current CLI:** No equivalent (feature only available programmatically)

#### AugmentXFF (bool)

When `true`, appends client IP to `X-Forwarded-For` header. Applied after all other modifications.

**Use cases:**
- Preserve original client IP through proxy chain
- Enable IP-based rate limiting in backend
- Audit and security logging

**Example (YAML):**
```yaml
modifiers:
  augment_xff: true
```

**Example (Go code):**
```go
config := httpx.ModifierConfig{
    AugmentXFF: true,
}
```

**Current CLI:** No equivalent

#### ValidateHeaderNames (bool)

When `true`, validates header names are RFC 7230 compliant.

**Recommended:** `true` for production

**Catches:**
- Malformed header names in configuration
- Headers with invalid characters
- Configuration typos

**Example (YAML):**
```yaml
modifiers:
  validate_header_names: true
```

#### ValidateHeaderValues (bool)

When `true`, validates header values for CRLF injection and control characters.

**Recommended:** `true` for production (CRITICAL for security)

**Prevents:**
- CRLF injection attacks (header smuggling)
- Response splitting vulnerabilities
- Control character injection

**Example (YAML):**
```yaml
modifiers:
  validate_header_values: true  # REQUIRED for production
```

#### LogModifications (bool)

When `true`, logs all header modifications for debugging.

**Warning:** Can be very verbose in high-traffic scenarios.

**Use:** Only enable for troubleshooting, not in production.

**Example (YAML):**
```yaml
modifiers:
  log_modifications: true  # Development only
```

## Common Configuration Scenarios

### Scenario 1: Simple Host Rewriting

Replace Host header for virtual hosting:

**Current (CLI):**
```bash
-host-rewrite="internal.example.com"
```

**Future (YAML):**
```yaml
modifiers:
  set_headers:
    Host: "internal.example.com"
  validate_header_names: true
  validate_header_values: true
```

### Scenario 2: Security-Hardened Proxy

Remove sensitive headers before forwarding:

**YAML:**
```yaml
modifiers:
  remove_headers:
    - "Cookie"
    - "Authorization"
    - "X-API-Key"
    - "X-Internal-Auth"
  validate_header_names: true
  validate_header_values: true  # CRITICAL
```

### Scenario 3: Production Setup with IP Preservation

Preserve client IP and validate all headers:

**YAML:**
```yaml
modifiers:
  augment_xff: true
  validate_header_names: true
  validate_header_values: true
  log_modifications: false
```

### Scenario 4: Development with Custom Headers

Add environment tags and verbose logging:

**YAML:**
```yaml
modifiers:
  add_headers:
    X-Environment:
      - "development"
    X-Developer:
      - "alice"
    X-Version:
      - "1.2.3"
  validate_header_names: true
  validate_header_values: true
  log_modifications: true
```

### Scenario 5: Strip Host Header

Remove Host header entirely (HTTP/1.1 may break):

**Current (CLI):**
```bash
-strip-host
```

**Future (YAML):**
```yaml
modifiers:
  remove_headers:
    - "Host"
```

## Security Best Practices

### Production Checklist

- ✅ **Always** set `validate_header_values: true` (prevents injection attacks)
- ✅ **Always** set `validate_header_names: true` (catches config errors)
- ✅ Remove sensitive headers (`Cookie`, `Authorization`) if not needed by backend
- ✅ Use `augment_xff: true` to preserve client IP for rate limiting
- ❌ **Never** disable validation in production
- ❌ **Never** enable `log_modifications` in production (performance impact)

### Header Injection Prevention

CRLF injection is a critical vulnerability. Example attack:

```
X-Custom: value\r\nSet-Cookie: session=hijacked
```

This could inject a `Set-Cookie` header. **Prevention:**

```yaml
modifiers:
  validate_header_values: true  # Blocks CRLF injection
```

The validator rejects any value containing `\r` or `\n`.

## Error Handling

### Error Types and Recovery

| Error Type | Cause | Client Behavior | How to Fix |
|------------|-------|----------------|------------|
| **ConfigError** | Invalid ModifierConfig at startup | Fails to start | Fix configuration file |
| **ValidationError** | Invalid header name/value | Closes connection | Check headers match RFC 7230 |
| **ModificationError** | Modification operation failed | Closes connection | Check modifier logic |
| **ParseError** | Malformed HTTP headers | Closes connection | Fix client request format |

### Example Error Messages

**ConfigError (startup):**
```
FATAL: invalid header config: header name "Invalid Name" contains spaces
```

**ValidationError (runtime):**
```
ERROR: header validation failed: header value for "X-Custom" contains CRLF injection
```

**ModificationError (runtime):**
```
ERROR: header modification failed: cannot set header "Host" (already removed)
```

## Migration from Legacy Flags

### Backward Compatibility

Current flags are preserved for backward compatibility:

| Legacy Flag | Equivalent YAML Config |
|-------------|------------------------|
| `-strip-host` | `remove_headers: ["Host"]` |
| `-host-rewrite="example.com"` | `set_headers: {Host: "example.com"}` |

### Migration Path

1. **Current:** Use CLI flags (fully supported)
2. **Transition:** CLI flags automatically converted to `ModifierConfig`
3. **Future:** Use YAML config file (when implemented)

No breaking changes - existing clients continue to work.

## Implementation Status

### Current (v1.0)

- ✅ Header modification engine (`internal/httpx/modifier.go`)
- ✅ RFC 7230 validation (`internal/httpx/validation.go`)
- ✅ Comprehensive error handling (`internal/httpx/errors.go`)
- ✅ Client integration (uses ModifierConfig)
- ✅ Legacy flag support (`-strip-host`, `-host-rewrite`)
- ✅ 85%+ test coverage

### Planned (Future)

- ⏳ YAML configuration file support
- ⏳ Config hot-reload (reload without restart)
- ⏳ Per-route header modifications
- ⏳ Header transformation (regex-based rewriting)
- ⏳ Prometheus metrics for modification errors

## Programmatic Usage

### Creating a Modifier

```go
import "github.com/matst80/showoff/internal/httpx"

// Create configuration
config := httpx.ModifierConfig{
    RemoveHeaders: []string{"Cookie", "Authorization"},
    SetHeaders:    map[string]string{"Host": "internal.example.com"},
    AddHeaders:    map[string][]string{"X-Proxy": {"showoff"}},
    AugmentXFF:    true,
    ValidateHeaderNames:  true,
    ValidateHeaderValues: true,
    LogModifications:     false,
}

// Create reusable modifier (do once at startup)
modifier, err := httpx.NewModifier(config, logger)
if err != nil {
    log.Fatalf("invalid config: %v", err)
}

// Apply to headers (per request)
if err := modifier.Apply(headers, clientIP); err != nil {
    log.Errorf("modification failed: %v", err)
    return err
}
```

### Error Handling

```go
if err := modifier.Apply(headers, clientIP); err != nil {
    switch e := err.(type) {
    case *httpx.ValidationError:
        // Invalid header name or value
        log.Errorf("validation failed: %v (field: %s)", e, e.Field)
        return http.StatusBadRequest
    case *httpx.ModificationError:
        // Modification logic error
        log.Errorf("modification failed: %v", e)
        return http.StatusInternalServerError
    default:
        log.Errorf("unknown error: %v", err)
        return http.StatusInternalServerError
    }
}
```

## References

- [ARCHITECTURE.md](ARCHITECTURE.md) - System architecture overview
- [internal/httpx/doc.go](internal/httpx/doc.go) - Package documentation
- [config/headers.example.yaml](config/headers.example.yaml) - Configuration examples
- [PRD 1](prds/01_header-modification-refactoring.md) - Header modification refactoring spec

## Support

For issues or questions:
- Check error messages (they include detailed context)
- Review test files for usage examples (`internal/httpx/*_test.go`)
- See PRD 1 for design decisions and rationale
