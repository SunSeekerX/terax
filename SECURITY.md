# Security Policy

## Supported Versions

Only the latest release on the `main` branch receives active security fixes.

| Version / Branch | Supported |
| :--- | :--- |
| `main` | Yes |
| Older snapshots / forks | No |

## Reporting a Vulnerability

Please **do not** open a public GitHub/Gitea issue for unpatched security vulnerabilities.

Instead, report vulnerabilities privately through one of the following channels:

1. **GitHub Security Advisories** (preferred, if hosted on GitHub): use the repository's **Security -> Report a vulnerability** workflow.
2. **Direct Maintainer Contact**: open a private security report via the repository maintainer's contact channel listed on the repository profile.

Please include:
- A concise description of the vulnerability and its potential impact.
- Minimal reproduction steps or a proof-of-concept (without attacking live public instances).
- Affected component (`server_go`, `server_admin_ui`, `mobile_app`, `packages/frontend_observability`, or CI/deployment scripts) and commit hash.

We aim to acknowledge reports within **72 hours** and provide a remediation timeline or coordinated disclosure window based on severity.

## Security Architecture Highlights

TeraX enforces defense-in-depth across all layers:

- **Admin Session & CSRF Protection**: The Go backend issues `HttpOnly; Secure; SameSite=Lax` session cookies (`terax_admin_token`) paired with a Double-Submit CSRF cookie (`terax_csrf_token`) and strict Same-Origin validation on state-changing requests. No JWT or password is stored in `localStorage`.
- **Fail-Closed Auth, RBAC & Audit**:
  - Production startup refuses empty or default `APP_JWT_SECRET` values and refuses default weak administrator passwords (`BOOTSTRAP_ADMIN_PASSWORD` or one-time `crypto/rand` bootstrap password is required).
  - Administrative writes and exports enforce explicit RBAC permission checks and fail-closed security audit trails.
- **Secret Vault**: Sensitive integration credentials (Cloudflare API Token, Turnstile Secret Key, S3/RustFS WORM Secret Key) are encrypted at rest via `internal/kit/secret_vault` (`DPAPI`, `0600` local key + `AES-256-GCM`, or `TERAX_VAULT_MASTER_KEY`).
- **Upload & Proxy Hardening**: Uploads validate magic bytes and reject active web formats (`html`, `svg`, `js`, etc.) and path traversal; proxy headers (`X-Forwarded-For` / `CF-Connecting-IP`) are only trusted from explicitly configured trusted proxy CIDRs.
- **Mobile Release Integrity**: Android Release builds require explicit keystore credentials (fail-closed, never falling back to debug signing), enable R8 minification/shrinking, disallow cleartext HTTP traffic in release builds, and pass `apksigner verify` before publishing.
