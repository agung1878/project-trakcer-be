# Project Tracker Backend & Database Plan

## Status & Scope

Implementation has started at the user's request, with CRUD first. The Go API, PostgreSQL schema, migration command, local development configuration, and tests are now present; see [README.md](README.md) and [docs/api.md](docs/api.md) for the implemented contract. Database integration tests require an accessible dedicated PostgreSQL test database.

OAuth 2.0/OIDC, roles, audit storage, legacy imports/exports, and frontend integration remain planned. Until authentication is implemented, the CRUD server enforces loopback-only access. `Tracker project 2027.html` remains unchanged and uses browser storage.

The goal is to replace browser-only persistence with shared server storage while retaining the tracker's Indonesian interface, timeline, project details, team workload, RACI matrix, Plane imports, and weekly reports.

## 1. Current Application

At the planning baseline, the repository contained one standalone HTML file with inline CSS and JavaScript, without a Go module, API server, database, automated test suite, or Git history. The browser application still operates independently of the new CRUD API.

The page stores three datasets in `localStorage`:

| Key | Contents |
| --- | --- |
| `px-tracker-v2` | Projects, team assignments, ordered stages, project stakeholders, and RACI assignments |
| `px-stakeholder-v1` | Shared stakeholder profiles and communication preferences |
| `px-people-v1` | Person profiles indexed by display name |

Progress is calculated from completed stage weights. Weekly reports depend on stage completion dates (`doneAt`). Plane CSV/JSON/Excel parsing and report rendering currently run in the browser. Excel support loads SheetJS from a CDN; fonts also use an external service.

## 2. Proposed Architecture

- **Backend:** Go, standard-library HTTP routing, and `pgx` for PostgreSQL access.
- **Database:** PostgreSQL with versioned SQL migrations and foreign-key constraints.
- **Frontend:** Keep the existing page initially; introduce a small API client for loading and saving data.
- **Serving:** Serve the page and `/api/v1` from the same origin to simplify cookies and browser access.
- **Authentication:** OAuth 2.0 Authorization Code flow with PKCE and OpenID Connect (OIDC), handled by the Go backend. Browsers use application session cookies.
- **Development:** Provide Docker Compose for PostgreSQL, environment examples, and documented Go commands.

Go and PostgreSQL are proposed defaults. Deployment environment and authentication provider remain review decisions.

Proposed layout:

```text
cmd/server/                  Server entry point and configuration
internal/httpapi/            Routes, request/response types, HTTP tests
internal/auth/               OIDC login, sessions, CSRF, authorization
internal/service/            Validation, transactions, business rules
internal/repository/         PostgreSQL queries and integration tests
internal/domain/             Domain models and progress calculation
migrations/                  Versioned SQL migrations
docs/                        API contract and data model documentation
Tracker project 2027.html     Existing interface
```

## 3. Database Structure

Use stable identifiers for people and stakeholders; display-name edits must not break assignments. Preserve existing project and stage identifiers through an explicit legacy-ID mapping during import.

| Table | Main fields and purpose |
| --- | --- |
| `projects` | ID, code, name, client, start/end dates, status, notes, version, timestamps |
| `people` | ID, display name, job title, division, skills, development notes |
| `project_members` | Project/person IDs, role, optional division label, position; supports PIC, assistant, programmer, UI/UX, QA, and other teams |
| `stages` | ID, project ID, name, division, target date, weight, completion flag/date, notes, import source, position |
| `stage_assignees` | Stage/person IDs and position; supports Plane groups with multiple assignees |
| `stakeholders` | ID, name, role, focus, communication style, channel, frequency, report format |
| `project_stakeholders` | Project/stakeholder IDs and position |
| `raci_activities` | Stable activity keys such as `scope`, `chg`, `uat`, and `bast`, with labels and position |
| `raci_assignments` | Project/activity IDs, subject type, stakeholder ID when applicable, and R/A/C/I value |
| `users` | ID, role (viewer/editor/admin), enabled flag, optional person ID, timestamps; login accounts remain separate from project people |
| `user_identities` | User ID, trusted OIDC issuer, subject, display/email claims; unique issuer/subject pair |
| `user_invitations` | Allowed issuer/subject or verified-email match, inviter, expiry, acceptance/revocation timestamps |
| `auth_transactions` | Short-lived, single-use login state, browser binding, nonce, protected PKCE verifier, expiry |
| `sessions` | Hashed opaque session ID, user ID, CSRF binding, creation/last-seen time, idle and absolute expiry, revocation time |
| `audit_events` | Actor ID, action, resource ID, result, timestamp; excludes tokens, secrets, and profile-note contents |
| `schema_migrations` | Applied migration versions |

RACI subjects represent either the project's PIC role or a stakeholder. Keep the PIC subject tied to the role so changing the responsible person preserves its RACI assignments. Validate stakeholder subjects against project membership.

Constraints will enforce valid status values, positive weights, valid date ranges, unique assignment pairs, and unique stage positions within a project. Project deletion will cascade to its owned records without deleting shared people or stakeholders. Add indexes for project status, membership lookups, stage ordering, and target/completion dates.

Do not enforce unique project codes until existing exports are checked: Plane imports can produce repeated or truncated codes. Preserve existing RACI warnings about missing or multiple accountable parties instead of rejecting those records.

## 4. API Contract

Define request/response examples before implementation. Preserve existing JSON field names through API transfer types or an explicit frontend adapter.

| Endpoints | Responsibility |
| --- | --- |
| `GET /healthz`, `GET /readyz` | Process health and database readiness |
| `GET /auth/login`, `GET /auth/callback` | Start OIDC login and validate the provider callback |
| `POST /auth/logout`, `GET /api/v1/me` | Revoke the application session; read current identity, role, and CSRF token |
| `/api/v1/admin/users` | Admin-only account invitations, role changes, and disabling access |
| `/api/v1/projects`, `/api/v1/projects/{id}` | List/filter, create, read, update, and delete projects |
| `/api/v1/projects/{id}/members` | Replace team assignments transactionally |
| `/api/v1/projects/{id}/stages` | Manage stages, ordering, assignees, and completion |
| `/api/v1/people`, `/api/v1/people/{id}` | Shared person profiles |
| `/api/v1/stakeholders`, `/api/v1/stakeholders/{id}` | Shared stakeholder profiles |
| `/api/v1/projects/{id}/stakeholders` | Project stakeholder membership |
| `/api/v1/projects/{id}/raci` | Read/update RACI assignments |
| `/api/v1/imports/preview`, `/api/v1/imports/apply` | Validate legacy tracker exports and apply a reviewed import |
| `GET /api/v1/export` | Export a complete tracker-compatible JSON backup |

Use structured validation errors, bounded request sizes, pagination for collection endpoints, and optimistic concurrency checks on mutations. Reject stale updates with a conflict response rather than silently overwriting another user's edits. Multi-record updates and imports must be atomic.

Require an active application session for all business API routes. Return `401` for missing/expired sessions and `403` for insufficient permissions. Health endpoints expose no database credentials or diagnostic details. Login routes remain public but rate-limited.

## 5. Frontend Integration & Data Migration

1. Document the current JSON format and capture fictional fixtures.
2. Check `/api/v1/me` before loading tracker data; add sign-in/sign-out controls and show loading, empty, session-expired, and connection-error states. Hide unavailable actions by role while enforcing permissions on the backend.
3. Replace the `save`, `saveSh`, and `saveP` persistence paths with awaited API calls and visible success/failure feedback. Preserve unsaved edits on errors.
4. Retain browser-side Plane parsing initially, then submit validated project/stage changes to the API. Preserve the current append/replace import choices.
5. Keep timeline, workload, and report presentation in the browser. Have the backend calculate authoritative weighted progress and preserve date-only report semantics.
6. Export existing browser data using **Salin data JSON**. Preview record counts, identity matches, warnings, and duplicates before importing it explicitly.
7. Import completion dates and stakeholder/person profiles, not only projects. Flag ambiguous names for review; never merge people solely because names match.

Start new databases empty. Provide fictional demo data only through an explicit development seed action. Keep existing browser data until migration has been verified; avoid silently switching back to local persistence when the server fails.

## 6. Security: OAuth 2.0, OIDC & Access Control

### Login Flow

Use OIDC for identity verification on top of OAuth 2.0. Register the Go backend as a confidential client with the organization's chosen provider. Use a maintained Go OAuth 2.0 client and OIDC verifier; do not implement token validation or cryptography manually.

1. Generate cryptographically random `state`, `nonce`, and a PKCE verifier; derive its S256 challenge. Bind the short-lived login transaction to the initiating browser and store its verifier on the server with protection at rest.
2. Redirect to a configured, trusted issuer with only the required `openid profile email` scopes and an exactly registered callback URI.
3. At callback, validate the state, browser binding, expiry, and single-use transaction before exchanging the authorization code server-side with the PKCE verifier and client authentication.
4. Verify the ID token signature using the issuer's keys, an explicit allowed algorithm set, issuer, audience/authorized-party claims, expiry, and nonce. Reject unexpected issuers, replayed callbacks, and invalid tokens.
5. Resolve the account by `(issuer, subject)`, check admission and enabled status, then issue a new application session. Do not identify or automatically link accounts by email alone.

Use the authorization code flow with PKCE; exclude implicit and password grants. Limit post-login redirects to approved local paths. OAuth credentials and provider tokens stay on the backend, outside browser storage and logs. Discard provider tokens after login when no provider API access is needed; do not request offline access or store refresh tokens for the initial scope. These choices follow the [OAuth 2.0 Security Best Current Practice](https://www.rfc-editor.org/rfc/rfc9700.html) and [OIDC Core](https://openid.net/specs/openid-connect-core-1_0.html).

### Sessions & Request Protection

- Use random opaque session IDs; store only their hashes in PostgreSQL. Set production cookies with `Secure`, `HttpOnly`, `SameSite=Lax`, `Path=/`, and no `Domain`, using a `__Host-` cookie name.
- Propose a 30-minute idle timeout and an 8-hour absolute lifetime, configurable for the organization. Rotate session IDs after login or privilege changes. Check current account status and role on each request; disablement revokes all sessions.
- Require CSRF tokens plus Origin validation on state-changing application requests, including logout and imports. Configure an exact origin allowlist; same-origin deployment needs no permissive CORS policy.
- Logout revokes the server session and expires its cookie. Provider-wide sign-out is optional and separate from application logout.
- Require HTTPS outside explicit loopback development. Never enable an authentication bypass in a shared environment. Use `Cache-Control: no-store` for identity and sensitive API responses, rate-limit login/callback attempts, and return sanitized errors.

Session handling will follow the [OWASP session guidance](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html).

### Roles & Account Admission

The initial scope is one internal workspace; roles grant access across its projects. Project-specific access is a separate scope decision. RACI assignments describe project responsibility and never grant application permissions.

| Role | Permissions |
| --- | --- |
| Viewer | Read tracker data and reports |
| Editor | Viewer permissions plus project, stage, membership, profile, and RACI changes; Plane imports |
| Admin | Editor permissions plus user/role administration, legacy migration imports, and complete JSON backup exports |

Require explicit invitations or a configured organization admission policy. If email is used to match invitations, require a verified email claim. New admitted accounts default to viewer. Bootstrap the first admin using a documented, explicit issuer/subject configuration; never grant admin to the first person who signs in. Enforce roles in every relevant backend handler, including nested resources and imports, and audit account changes, imports, exports, and destructive actions.

### Configuration & Validation

- Configure `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `OIDC_REDIRECT_URL`, `APP_BASE_URL`, and session timeouts through the environment or deployment secret store. Commit placeholders only. Use separate provider registrations for development and production.
- Select the provider and permitted organization/tenant during review. Require MFA through provider policy for administrative accounts. Keep the configured issuer trusted rather than accepting issuer URLs from request parameters.
- Validate the six existing Indonesian project statuses, required names, ISO date-only values, stage weights, and reference IDs.
- Preserve stage completion dates used by weekly reports; clearing completion clears its date. Legacy completed stages may lack a known completion date and should be reported as such rather than assigned an invented date.
- Use parameterized SQL and keep credentials in environment variables.
- Keep local development bound to loopback. Review existing inline scripts and CDN dependencies when defining CSP and dependency-pinning rules before shared deployment.
- Define the reporting timezone explicitly; avoid UTC conversions shifting calendar dates.

## 7. Implementation Milestones

1. **Contract:** Review architecture, identity mapping, schema, API examples, OIDC provider, account admission, role permissions, and migration behavior.
2. **Foundation:** Add the Go module, configuration, server lifecycle, PostgreSQL development setup, migration runner, and health endpoints.
3. **Persistence:** Implement tables, constraints, transactional repositories, validation, and progress rules.
4. **Security & API:** Implement OAuth 2.0/OIDC login, session storage, CSRF checks, role enforcement, and audit events before exposing resource endpoints beyond loopback; complete import/export endpoints afterward.
5. **Integration:** Connect sign-in/sign-out and the existing UI, handle failed saves and expired sessions, and verify all current workflows.
6. **Verification:** Complete automated tests, a migration rehearsal, setup documentation, and contributor-guide updates.

## 8. Acceptance Checks

- CRUD changes survive reloads and server restarts and appear in another browser session after refresh.
- Automated Go tests cover validation, HTTP errors, weighted progress, completion-date handling, transactions, and stale updates.
- Security tests use a mock OIDC provider to cover PKCE, state/nonce/browser-binding failures, invalid issuer/audience/signature, expired tokens, replayed callbacks, and safe redirects. Verify session expiry/revocation, CSRF rejection, role escalation attempts, disabled accounts, and protected nested resources; no real provider credentials are required in CI.
- Browser checks verify login/logout, viewer/editor/admin permissions, session-expiry recovery, and the absence of tokens in localStorage/sessionStorage. Production configuration requires HTTPS and secure cookie attributes.
- PostgreSQL integration tests run in a dedicated test database and verify constraints, rollback, migration application, ordering, and import/export round trips.
- A legacy export preserves project counts, team labels, stage order, RACI values, profiles, and known completion dates.
- Manual browser checks cover all four views, project editing/deletion, stage editing/reordering, profiles, RACI, Plane imports, JSON export, weekly reports, print/download, keyboard access, and narrow screens.
- Documentation provides reproducible setup, migration, run, test, backup, and restore instructions. No fixed coverage target is proposed initially.
