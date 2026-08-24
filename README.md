# SafeTrace

SafeTrace is a production-style Go backend for food-contamination incident traceability and recall coordination. It models the work of regulators, laboratories, food businesses and disposition operators around a confirmed or suspected contaminated lot. The system keeps the incident graph, jurisdiction handoffs, sample evidence, lab conclusions, recall targets, disposition proof, audit events and durable delivery events in one relational database.

The product is inspired by the China News report on the investigation of cabbage treated with formaldehyde during transport. SafeTrace is an independent fictional product and does not claim affiliation with any agency or organization mentioned in that report.

## Run locally

```bash
cp .env.example .env
GOTOOLCHAIN=local go run ./cmd/server
```

The server applies numbered migrations on startup. `GET /healthz` checks process health and `GET /readyz` checks the database. The default bootstrap account is `admin@safetrace.local` with password `change-me-now`; set `SAFETRACE_BOOTSTRAP_PASSWORD` in a real deployment.

## Main workflows

- Regulators create incidents, register suspect lots and transfer jurisdiction between local teams.
- Investigators collect and seal samples, laboratories submit signed results and risk officers publish a versioned assessment.
- Recall coordinators freeze the affected lot graph, notify target organizations and track isolation, destruction or release evidence.
- Workers deliver outbox notifications, reclaim expired leases and retry transient delivery failures without losing audit history.

## Verification

```bash
GOTOOLCHAIN=local go test ./... -count=1
GOTOOLCHAIN=local go test -race ./... -count=1
GOTOOLCHAIN=local go vet ./...
GOTOOLCHAIN=local go build ./...
```

The integration tests use a temporary on-disk SQLite database and the real migrations. Docker builds the `./cmd/server` binary and exposes port 8080 with a health check.
