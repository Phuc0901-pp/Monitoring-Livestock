# System Architecture & ADRs — Datamars Multi-Farm Command Center

## 1. Layered Package Architecture (Ports & Adapters)

```mermaid
flowchart TB
    WEB["web/ (Strict CSP · WCAG 2.2 AA · Lucian UX/UI)"]
    MAIN["cmd/server/main.go (Graceful Shutdown · slog · Metrics)"]

    subgraph Transport["Transport & Boundary Layer"]
        OBS["internal/obs\n(X-Request-ID · slog JSON · RED & DLQ Metrics)"]
        API["internal/api\n(REST Router · FarmRepository Port · Security Headers · RFC 9457)"]
        RL["internal/ratelimit\n(Token Bucket · Inbound Limiter · Backoff+Jitter · Circuit Breaker · Idempotency)"]
        AUTH["internal/auth\n(Multi-Tenant RBAC · Immutable AuditStore)"]
    end

    subgraph Core["Single Source of Truth (Domain & Pure Logic)"]
        DOM["internal/domain\n(ISO 11784 · ICAR ADE · ISO 8601 UTC · SI Units · ProblemDetail)"]
        VAL["internal/validation\n(15-digit EID · UTC · Physical Bounds)"]
        ENG["internal/engine\n(AI Window · Injury Triage FSM · Device Diagnostics · Root-Cause Alert Suppression)"]
    end

    subgraph Data["Storage Adapter"]
        SIM["internal/simulator\n(12-Farm Datamars Store · Implements api.FarmRepository)"]
    end

    WEB -->|HTTPS/HTTP REST| API
    MAIN --> API & OBS & AUTH & RL & SIM
    API --> OBS & RL & AUTH & VAL & DOM
    SIM --> VAL & ENG & DOM
    AUTH --> DOM
    VAL --> DOM
    ENG --> DOM
```

## 2. Module Boundaries & Responsibilities

| Package | Responsibility | Dependencies |
|---|---|---|
| `internal/domain` | Canonical types, enums, and RFC 9457 `ProblemDetail` (zero business logic or I/O). | Go stdlib only |
| `internal/validation` | Boundary validators: ISO 11784 15-digit EID, ISO 8601 UTC, SI sensor bounds (`BatteryPct`, `RSSIDbm`, `TemperatureC`, `VoltageV`, `NaN` guards). | `domain` |
| `internal/engine` | Pure domain engines: estrus `AI window` & urgency, clinical injury detection & forward triage FSM, tag/gateway health, cross-pillar `P0–P3` correlation & gateway root-cause suppression. | `domain` |
| `internal/ratelimit` | Two-tier `TokenBucketLimiter`, `InboundLimiter`, `ComputeBackoffDelay` (+Jitter), `CircuitBreaker` (`CLOSED→OPEN→HALF_OPEN`), SHA-256 `Deduplicator`. | Go stdlib only |
| `internal/auth` | Strict farm/tenant RBAC isolation (`SYSTEM_OWNER`, `FARM_MANAGER`, `VET_BREEDER`, `DEVICE_TECH`) and immutable JSON `AuditStore` (`pre_state`/`post_state`). | `domain` |
| `internal/obs` | Structured JSON logging (`log/slog`), `X-Request-ID` correlation, per-route RED metrics (`Requests`, `Errors`, `Avg/Max Latency`), `dlq_rejected_total`. | Go stdlib only |
| `internal/simulator` | Thread-safe 12-farm dataset implementing `api.FarmRepository` and delegating all calculations/validation to `internal/engine` & `internal/validation`. | `domain`, `engine`, `validation` |
| `internal/api` | REST v1 router, `FarmRepository` port (`ports.go`), Security Headers (`CSP`, `nosniff`, `DENY`), IETF `RateLimit-*` middleware, RFC 9457 `400`/`403`/`409`/`422`/`429` error mapping. | `domain`, `auth`, `obs`, `ratelimit`, `simulator`, `validation` |

## 3. Compliance & Standards Matrix

- **Livestock & Data**: ISO 11784/11785 (15-digit numeric EID), ICAR ADE event taxonomy, ISO 8601 UTC timestamps, SI/UCUM units, VietGAHP withdrawal days (`withdrawal_days`).
- **HTTP & API**: OpenAPI 3.1.0 ([openapi.yaml](file:///d:/Project/Datamars%20livestock/api/openapi.yaml)), RFC 9457 (`application/problem+json`), IETF `RateLimit-Limit` / `RateLimit-Remaining` / `RateLimit-Reset` + `Retry-After`.
- **Security & Vietnam Regulation**: Strict CSP (`script-src 'self'`, `object-src 'none'`, `frame-ancestors 'none'`), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, RBAC farm isolation (NĐ 13/2023/NĐ-CP & OWASP API Top 10 BOLA defense), immutable JSON Audit Log (NĐ 53/2022 & ISO 27001).
- **Accessibility & Frontend**: WCAG 2.2 AA (`skip-link`, modal `Tab`/`Shift+Tab` focus trap, `aria-live`, color+icon+text pills, `prefers-reduced-motion`), Lucian UX/UI elements (`#021`, `#039`, `#047`, `#070`, `#072`), KPI total reconciliation on single-farm filter.

## 4. Architecture Decision Records (ADRs)

### ADR-001: Single Source of Truth via `internal/validation` & `internal/engine`
- **Context**: Parallel implementation initially duplicated EID/telemetry validation and hardcoded derived heat/health/alert flags inside `internal/simulator`.
- **Decision**: Wire `internal/simulator` and `internal/api` directly to `internal/validation` and `internal/engine` (including live `engine.SuppressByGatewayRootCause` and `engine.TransitionTriageState`).
- **Consequence**: Eliminates logic drift; business rule changes happen in one tested place.

### ADR-002: Port Interface (`api.FarmRepository`) & HTTP `422` vs `400` Semantics
- **Context**: `internal/api` previously depended on concrete `*simulator.Store` and returned `400` for both malformed JSON and semantic SI/ISO violations.
- **Decision**: Introduce `api.FarmRepository` (`internal/api/ports.go`), return `400 Bad Request` for syntax errors, and `422 Unprocessable Entity` (+ DLQ counter increment) for semantic ISO/SI violations.
- **Consequence**: Enables swapping `simulator.Store` for PostgreSQL/TimescaleDB without changing HTTP handlers, while giving clients unambiguous error semantics.

### ADR-003: Built-in Stdlib Observability (`internal/obs`) & Graceful Shutdown
- **Context**: Production diagnostics require correlation IDs, RED metrics, and safe drain without external agent bloat (`ponytail`).
- **Decision**: Use Go stdlib `log/slog` JSON logs, `X-Request-ID`, thread-safe `Metrics` exposed at `GET /api/v1/metrics`, and `signal.NotifyContext` + `http.Server.Shutdown` in `cmd/server/main.go`.
- **Consequence**: Zero new dependencies, full request traceability across API logs and the UI Compliance tab.
