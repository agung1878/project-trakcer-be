# CRUD API Contract

Base URL: `http://127.0.0.1:8080/api/v1`. This document describes the implemented local CRUD milestone. OAuth endpoints, user roles, legacy import/export, and frontend integration remain planned in `PLAN.md`.

## Request & Response Rules

- Send `Content-Type: application/json` on `POST` and `PUT`. Bodies have a 1 MiB limit; unknown fields and extra JSON values are rejected.
- `POST` creates a resource and returns `201` with `Location`. `GET` and `PUT` return `200`; successful `DELETE` returns `204`.
- IDs are server-generated positive integers. Project, person, and stakeholder responses have `id`, `version`, `created_at`, and `updated_at` in addition to their writable fields. Timestamps are RFC 3339; calendar dates use `YYYY-MM-DD`.
- `PUT` fully replaces writable fields: omitted optional text becomes empty. Use only input fields, not a whole GET response containing read-only metadata.
- Read a resource's `ETag` (for example `"3"`) and send it as `If-Match` on updates and deletes. All project-child writes, including `POST /projects/{id}/stages`, require the **project** ETag. Child reads/writes return the project version in both `ETag` and `version`. Every successful child write increments it. People and shared stakeholders have independent versions.
- Missing `If-Match` returns `428`; malformed versions return `400`; stale versions return `409`. Reload and reconcile changes before retrying. Automatic blind retries can lose user intent.
- Top-level collections accept `limit` (1–100, default 50) and `offset` (0–1,000,000, default 0). Responses are `{"data":[],"limit":50,"offset":0,"has_more":false}`. Advance offset by limit while `has_more` is true.
- Project-child collections return `{"data":[],"version":3}` without pagination. Replacement arrays and stages per project are limited to 1000 entries. JSON array order determines team, stakeholder, and stage-assignee order.
- Business errors use `{"error":{"code":"validation","message":"is required","field":"nama"}}`. Validation returns `422`; invalid IDs/JSON/pagination return `400`; absent resources return `404`; missing/in-use references return `409`. Unmatched routes and unsupported methods use standard HTTP router errors.

The local server rejects non-loopback clients/hosts, cross-site browser requests, and foreign origins. It trusts the socket peer, not forwarded headers. No permissive CORS policy is enabled.

## Endpoints

| Methods | Path | Behavior |
| --- | --- | --- |
| GET | `/projects` | Paginated project list |
| POST | `/projects` | Create project without stages or assignments |
| GET, PUT, DELETE | `/projects/{id}` | Project CRUD |
| GET, POST | `/people` | List/create shared person profiles |
| GET, PUT, DELETE | `/people/{id}` | Person CRUD; deletion blocked while referenced |
| GET, POST | `/stakeholders` | List/create shared stakeholder profiles |
| GET, PUT, DELETE | `/stakeholders/{id}` | Stakeholder CRUD; deletion blocked while linked |
| GET, POST | `/projects/{id}/stages` | Read stages in order; append a stage |
| GET, PUT, DELETE | `/projects/{id}/stages/{stageID}` | Stage CRUD, scoped to the project |
| PUT | `/projects/{id}/stages/order` | Reorder the complete stage list |
| GET, PUT | `/projects/{id}/members` | Read/replace the complete project team |
| GET, PUT | `/projects/{id}/stakeholders` | Read/replace project stakeholder IDs |
| GET, PUT | `/projects/{id}/raci` | Read/replace all RACI assignments |
| GET | `/raci-activities` | Read the eight configured activity keys/labels |

`GET /healthz` and `GET /readyz` sit outside `/api/v1`: process health and database availability respectively.

## Projects

Writable fields:

```json
{
  "kode": "PRJ-01",
  "nama": "Contoh",
  "klien": "Klien fiktif",
  "mulai": "2027-01-04",
  "selesai": "2027-03-31",
  "status": "Berjalan",
  "catatan": "Kick-off selesai"
}
```

`nama`, both dates, and `status` are required. End date must be on/after start date. Status must be `Belum mulai`, `Berjalan`, `Berisiko`, `Terlambat`, `Selesai`, or `Ditunda`. Names are limited to 200 characters, codes to 100, client names to 200, and notes to 10,000. Project codes are not required to be unique.

Project responses add `progress`, `total_stages`, and `completed_stages`. Progress is rounded completed weight / total weight × 100; with no stages it is 100 only for status `Selesai`, otherwise 0. Stage completion does not automatically change project status.

Filters: `GET /projects?status=Berjalan&pic_id=12&q=contoh`. `pic_id` matches the PIC's person ID. `q` performs case-insensitive literal substring matching across project name, code, client, and notes. Results are ordered by start date, then ID. Project deletion cascades to owned stages and assignments, preserving shared people and stakeholders.

## People & Stakeholders

Person input:

```json
{"nama":"Fiktif","jabatan":"Product Owner","divisi":"Product","skill":"PRD, roadmap","catatan":""}
```

Stakeholder input:

```json
{"nama":"PIC Klien","peran":"Klien","fokus":"Jadwal","gaya":"Ringkas","kanal":"Email","frekuensi":"Mingguan","format":"Ringkasan progres"}
```

Person names and stakeholder names are required, with a 200-character limit. Stakeholder `peran` is required and must be `BOD`, `Klien`, `Internal`, or `Lainnya`. Profiles remain separate from future login accounts; names are not unique identifiers.

## Stages

Writable fields:

```json
{
  "nama": "Development sprint 1",
  "divisi": "Programmer",
  "target": "2027-02-15",
  "bobot": 2,
  "done": false,
  "doneAt": "",
  "catatan": "",
  "src": "",
  "assignee_ids": [12, 15]
}
```

`nama`, `divisi`, and `bobot` are required. Divisions are `Product`, `UI/UX`, `Programmer`, `QA`, or `Lainnya`; weights are integers from 1 to 10. `target` and `doneAt` are optional dates; `src` is empty or `plane`. Assignees must be existing people, with unique IDs; they may be outside the project team, matching the original page's behavior.

Stage responses are `{"data":{...stage fields...,"id":21,"project_id":1,"position":0},"version":4}`. `position` is zero-based and read-only. New stages append; deletion compacts the remaining positions.

Setting `done` to true without `doneAt` records today's date in `REPORT_TIMEZONE`. Editing an already completed stage preserves its existing date when the request omits it. An explicit valid date can correct history. Setting `done` to false clears `doneAt`. Existing unknown completion dates remain unknown when an already completed stage is edited.

Reorder with `{"ids":[22,21]}`; include every stage in this project exactly once. Empty arrays are valid only for empty projects. Reordering returns `{"version":5}`.

## Membership & RACI

Replace project members:

```json
{"members":[{"person_id":12,"role":"pic","label":""},{"person_id":15,"role":"lain","label":"Hardware"}]}
```

Roles are `pic`, `apic`, `prog`, `uiux`, `qa`, and `lain`. At most one PIC and one assistant are permitted. A person may have several different roles, but the same person/role pair cannot repeat. Replace stakeholder membership with `{"ids":[7,9]}`.

Replace RACI:

```json
{"assignments":[{"activity":"scope","subject":"pic","value":"R"},{"activity":"scope","subject":"stakeholder","stakeholder_id":7,"value":"A"}]}
```

Activity keys: `scope`, `chg`, `dsg`, `rpt`, `esk`, `uat`, `bast`, `kom`. Values: `R`, `A`, `C`, `I`. PIC subjects omit `stakeholder_id`; stakeholder subjects require a current project stakeholder ID. PIC assignments belong to the project role, so changing the PIC preserves them. Missing or multiple accountable parties remain allowed for the UI to flag.

Explicit `[]` clears a replacement collection; missing/null arrays are rejected. Replacements are atomic: a failed reference leaves previous data and the project version intact. Removing a project stakeholder deletes that stakeholder's RACI assignments while preserving assignments for retained stakeholders and the PIC.
