# Showoff Architecture

**Showoff** is a minimal ngrok-like tunnel solution in Go (~1,850 LOC). It enables local services behind NAT to be exposed via a public server through persistent control connections and on-demand data tunnels.

## Core Concept

```
Public User ──HTTP──> Server (public :8080) ─┐
                                              │
Client ──control─> Server (:9000) ──────────┬┘
Client ──data────> Server (:9001) <─────────┘
   │
   └──> Local Service (:3000)
```

**Flow**: Public request arrives → Server notifies client via control channel → Client opens data tunnel → Server bridges connections → Traffic proxied bidirectionally.

## System Architecture

Three server ports:
- **:8080** - Public HTTP requests (subdomain or path-based routing)
- **:9000** - Client control connections (persistent, JSON protocol)
- **:9001** - Client data tunnels (ephemeral, raw TCP)

**Client** maintains one control connection, opens data tunnels per request.

### Key Design Decisions

1. **Control/Data Separation**: Control messages don't block data transfer
2. **Pluggable State**: Interface abstracts in-memory vs Redis backends
3. **Pending Request Pattern**: Server buffers requests while waiting for client tunnels (10s timeout)
4. **Crypto-Random IDs**: 20-byte hex IDs prevent tunnel hijacking

## Components

### Server (`cmd/server/`)

**Core handlers** (`listener_handlers.go`):
- `acceptControl()` - Client registration, validates token, maintains session
- `acceptPublic()` - Parses Host/path, creates pending request, notifies client
- `acceptData()` - Matches tunnel with pending request, bridges connections

**State implementations**:
- `server-state.go` - In-memory (single instance)
- `server-redis-state.go` - Redis-backed (multi-instance)
- `state_interface.go` - StateStore abstraction

**Observability**:
- Prometheus metrics: active clients, pending tunnels, timeouts, durations
- Dashboard at `:9100/show-off/dashboard`
- Health probes: `/healthz`, `/readyz`

### Client (`cmd/client/`)

Single control loop:
1. Connect to server, send Auth message
2. Listen for Request messages
3. For each request: open data tunnel, dial local target, proxy traffic
4. Optional HTTP Host header rewriting

### Internal Packages

- `internal/proto/` - JSON message definitions (Auth, Request, Data)
- `internal/httpx/` - HTTP header parsing, modification engine, and validation
  - Header parsing with size limits (32KB default)
  - Configurable header modification (add/remove/set headers)
  - RFC 7230 validation and CRLF injection protection
  - Standardized error types and recovery strategies
- `internal/routing/` - Client routing and host extraction
  - Unified host extraction from headers (domain and path-based)
  - Client name validation
  - Replaces deprecated `internal/server/hostparse.go`
- `internal/obs/` - Structured logging + Prometheus metrics
- `internal/web/` - Error pages (404, 502, 504) + dashboard

## Header Modification Architecture

### Overview

The header modification system (`internal/httpx/`) provides a centralized, testable, and configurable approach to HTTP header manipulation with strong validation and error handling.

### Core Components

**Modifier Engine** (`modifier.go`):
- Reusable `Modifier` instances for zero per-request allocation
- Configurable operations: Remove, Set, Add headers
- Special behaviors: X-Forwarded-For augmentation
- Comprehensive validation and observability

**Validation** (`validation.go`):
- RFC 7230 compliant header name validation
- CRLF injection protection for header values
- Security-first approach prevents header smuggling attacks

**Error Handling** (`errors.go`):
- Typed errors: `ParseError`, `ValidationError`, `ModificationError`
- Explicit recovery strategies for each error type
- Detailed error context (field, operation, cause)

**Host Extraction** (`internal/routing/hostextract.go`):
- Unified extraction logic (replaces duplicate implementations)
- Domain-based routing: `*.example.com` → client name
- Path-based fallback: `/name/path` → client name
- Detailed result tracking for observability

### Error Recovery Strategy

| Error Type | Client Behavior | Server Behavior |
|------------|----------------|-----------------|
| ParseError | Close connection | Return 400 Bad Request |
| ValidationError | Close connection | Return 400 Bad Request |
| ModificationError | Close connection | Return 500 Internal Error |
| ConfigError | Fail at startup | Fail at startup |

### Design Principles

1. **Testability**: All logic in pure functions, 85%+ test coverage
2. **Separation of Concerns**: HTTP parsing (`httpx`) separate from routing logic (`routing`)
3. **Security**: Mandatory validation prevents injection attacks
4. **Performance**: Reusable modifier instances, zero per-request allocation
5. **Observability**: Structured logging of all modifications for debugging

## Protocol

**Control Channel** (line-delimited JSON):
```json
Client → Server: {"token":"...", "name":"demo", "target":"127.0.0.1:3000"}
Server → Client: {"msg":"OK"}
Server → Client: {"id":"a1b2c3", "name":"demo"}
```

**Data Channel**:
```json
Client → Server: {"id":"a1b2c3"}
<raw TCP proxying begins>
```

## State Management

### StateStore Interface

```go
registerClient(name, session) // Store client with control connection
getClient(name)                // Lookup client
setPending(id, info)           // Buffer public request
popPending(id)                 // Retrieve and remove on tunnel match
cleanupExpiredPending(maxAge)  // Remove timeouts (background loop)
```

### In-Memory (Default)

- `map[string]*clientSession` for clients
- `map[string]pendingInfo` for pending requests
- Fast, no dependencies, single-instance only

### Redis (Horizontal Scaling)

**Storage**:
- Redis: `client:{name}` → `{instanceID, target}` (TTL 30s)
- Redis: `instance:{id}` → `{id, startedAt}` (heartbeat)
- Local: Pending requests (cannot be shared)
- L1 cache: 15s TTL for hot lookups

**Key Limitation**: Control connections remain on originating instance. Requires `sessionAffinity: ClientIP` on LoadBalancer so client's control and data connections hit same instance.

**How it scales**: Public requests can hit any instance → lookup client in Redis → find instance ID → forward request via that instance's control connection.

## Data Flow

```
1. Public request arrives at Server A
2. Server A extracts client name from Host header
3. Server A creates pendingInfo, stores locally with random ID
4. Server A looks up client in Redis → finds on Server B
5. Server A sends Request via Server B's control connection
6. Client receives Request, dials data tunnel to Server B (session affinity)
7. Server B matches ID with pending request, bridges connections
8. Client forwards to local service, proxies response back
```

## Deployment

### Docker

Multi-stage build:
- Build: `golang:1.24-alpine`, `CGO_ENABLED=0`
- Runtime: `gcr.io/distroless/static:nonroot`
- Exposes: 8080, 9000, 9001, 9100

### Kubernetes

**3 Services**:
- `showoff-public` (ClusterIP:80) → Ingress with wildcard TLS
- `showoff-tunnel` (LoadBalancer:9000,9001) → Client connections
- `showoff-metrics` (ClusterIP:9100) → Prometheus scraping

**Resources**: 50m/500m CPU, 64Mi/256Mi memory

**Critical annotation**: `sessionAffinity: ClientIP` on tunnel service

### CI/CD

GitHub Actions builds client binaries for Linux/Windows/macOS (amd64 + arm64), creates release on push to main.

## Scaling Considerations

**Single instance** (in-memory):
- Simple, fast, no coordination needed
- Use for development/low traffic

**Multi-instance** (Redis):
- Shared client registry via Redis
- Control connections pinned to instance (session affinity required)
- Pending requests local per instance (matched via affinity)
- Heartbeat loop maintains instance presence (30s)

**Current limitations**:
- Client must connect to same instance for control + data (LoadBalancer affinity)
- Cannot dispatch requests across instances without connection affinity
- Future: Pub/sub for cross-instance coordination

**Cleanup**: Background loop every 5s expires pending requests >10s old, returns 504.

## Security Status

**Current**:
- ✅ Optional shared token auth
- ✅ Crypto-random request IDs
- ✅ Header size limits
- ❌ No TLS (plaintext)
- ❌ No rate limiting

**Roadmap** (see ROADMAP.md):
- TLS mutual auth
- Per-client tokens
- Rate limiting
- Header smuggling protection

## Performance

**Per tunnel**: 3 goroutines (bidirectional copy), minimal memory (header buffer only)

**Optimization**: Zero-copy `io.Copy`, no buffering beyond headers

**Bottleneck**: Network bandwidth, not CPU

**Future**: Buffer pooling (`sync.Pool`), QUIC transport, HTTP/2

## Configuration

See `cmd/server/config.go` (26 flags) and `cmd/client/config.go` (9 flags).

**Key server flags**:
- `-token`: Shared auth secret
- `-request-timeout`: Tunnel establishment deadline (10s)
- `-redis-addr`: Enable Redis scaling

**Key client flags**:
- `-host`: Auto-sets control/data addresses (e.g., `show.knatofs.se` → `:9000`, `:9001`)
- `-target`: Local service address
- `-host-rewrite`: Override Host header

## Directory Structure

```
cmd/
  server/      # 12 files, ~1200 LOC (handlers, state, metrics)
  client/      # 3 files, ~350 LOC (main, config)
internal/
  proto/       # Protocol message types
  httpx/       # HTTP header parsing, modification, validation
    headers.go          # Core parsing (existing)
    modifier.go         # Header modification engine
    validation.go       # RFC 7230 validation, CRLF protection
    errors.go           # Typed errors and recovery strategies
    *_test.go           # Comprehensive test suite (85%+ coverage)
  routing/     # Client routing and host extraction
    hostextract.go      # Unified host extraction
    *_test.go           # Test suite (96%+ coverage)
  obs/         # Logging + Prometheus
  web/         # Templates (dashboard, error pages)
k8s/
  showoff.yaml # Deployment, Services, Ingress
prds/
  01_header-modification-refactoring.md  # This refactoring
```

## References

- [README.md](README.md) - Usage guide
- [ROADMAP.md](ROADMAP.md) - Feature priorities
- [REDIS_SCALING.md](REDIS_SCALING.md) - Scaling configuration

---

*Educational/prototype code (~1,850 LOC). Not production-hardened.*
