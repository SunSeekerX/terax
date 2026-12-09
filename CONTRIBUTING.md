# Contributing to TeraX

Thank you for contributing to TeraX! This guide summarizes repository conventions, architecture rules, and verification steps.

## Development Prerequisites

- **Go**: `1.27+` (`server_go/`)
- **Node.js & pnpm**: Node.js `22+` and `pnpm` `10+` (`server_admin_ui/`, `packages/`, `server_data/dev_tools/`)
- **Flutter & Dart** (for mobile changes): Dart `3.6+` / Flutter stable (`mobile_app/`)
- **Docker** (for local MySQL 8 / Redis 8 / ClickHouse stack): `pnpm up` / `pnpm down`

## Architecture Boundaries (Enforced by Automated Guards)

TeraX uses a strict unidirectional 4-layer architecture guarded by `server_go/internal/shell/arch_guard_test.go` and `mobile_app/tool/arch_guard.dart`:

1. **L0 (`pkg/`, `internal/kit/`, `terax_kit`)**: Zero business semantics; never imports higher layers.
2. **L1 (`internal/core/`, `internal/base/`, `terax_core`)**: Platform microkernel (`host`, `contract`, `canonical`, `dbmigrate`) and system foundation (RBAC, audit, rate limiting). Never imports `drivers`, `modules`, or `shell`.
3. **L2 (`internal/drivers/`, `terax_drivers`)**: Pluggable category, calculator, and ingestor drivers. Never imports `modules` or `shell`.
4. **L3 (`internal/modules/<domain>/`, `features/*`)**: Vertical feature modules. Sibling modules must never import each other directly; cross-module interaction goes through strongly-typed L1 `contract` ports and `EventBus`.
5. **L4 (`internal/shell/`, `cmd/`, `apps/terax_mobile`)**: Thin assembly shell only.

### Hardware Data Modeling (`Prototype + Delta Override`)

Do not duplicate full chip specifications across board-partner variants or modded cards. Follow:
`Chip/Die -> BaseModel -> Variant/SKU (Delta Override) -> ModProfile -> Batch/SNRule`.

### Naming & Hygiene Conventions

- Use `snake_case` for directories and filenames (avoid hyphens in Go/Dart/JS source filenames unless required by ecosystem convention).
- Never commit `.env.local`, private config overlays, keystores (`*.jks`, `*.keystore`, `key.properties`), host-specific IP addresses, or internal credentials.
- Use `import type` for TypeScript types and keep all imports at the top of files.

## Running Verification Locally

Before opening a pull request, run the relevant test suites:

```bash
# Go backend (vet + architecture guard + unit & integration tests)
cd server_go
go vet ./...
go test -count=1 -timeout 90s ./...

# Web frontend (reference scan + script tests + production build)
cd server_admin_ui
pnpm run scan:refs
node --test scripts/*.test.mjs
pnpm run build:prod

# Frontend observability SDK & dev tools
node --test packages/frontend_observability/test/*.test.mjs
node --test server_data/dev_tools/*.test.js

# Flutter mobile app
cd mobile_app
dart run tool/arch_guard.dart
flutter analyze
flutter test
```

## Pull Request Checklist

- Changes respect all L0–L4 architecture guard rules.
- New behaviors and bug fixes include focused regression tests.
- No secrets, private URLs, debug keystores, or unrelated build artifacts are included.
- Documentation (`README.md`, `DATA_SOURCES.md`, etc.) is updated when adding new modules, data sources, or configuration keys.
