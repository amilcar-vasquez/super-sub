# Subsistence Claim Management System

Departmental AI-assisted subsistence claim application.

## Milestone 1: foundation

The repository contains a Go REST API and a SvelteKit frontend. SQLite is the
local development database; PostgreSQL is the target production database.

### Run with Docker

```bash
docker compose up --build
```

The API will be available on `http://localhost:8080` and the frontend on
`http://localhost:5173`.

### Local development

Run the API from `backend/` with Go 1.22 or later. Run the frontend from
`frontend/` with Node 20 or later.

## Security and configuration

- Set `APP_SECRET` for session signing.
- Set `DATABASE_URL` to a PostgreSQL URL in production.
- Set `SQLITE_PATH` for local SQLite storage.
- Set `TRAVEL_TIMEZONE` to the department timezone; defaults to `America/Belize`.
- Set `PUBLIC_API_URL` to the API's browser-accessible URL for the frontend.
- Bootstrap the first account only through `POST /api/auth/bootstrap`.
- Never expose provider credentials to the frontend.

## Account registration

Public self-registration is disabled. The first account created through the
bootstrap endpoint becomes the administrator. After signing in at
`http://localhost:5173`, use **Register a department account** to create
officer, supervisor, or administrator accounts. The administrator sets a
temporary password of at least 12 characters and should share it securely with
the account holder. Officers can optionally be assigned to an active
supervisor. Duplicate email addresses are rejected.

## Daily travel logging

Signed-in users can create, edit, confirm, and review their own daily travel
entries from the dashboard. Related entries can be attached to a named trip
group, such as a multi-day trip; each day's record remains independent and
requires its own confirmation. Group date ranges are derived from linked
entries and update when entries are added, corrected, or removed from a group.
Groups are private to the officer who created them.

The current text interpreter recognizes common relative
dates, month/day dates, ISO dates, AM/PM and 24-hour times, destinations, and
simple duties descriptions. It is intentionally deterministic (no AI API is
configured yet); review and correct the preview before confirming. An
ambiguous or missing date/time is not invented. Overnight travel requires an
explicit return date when its return time is earlier than the departure time.
Confirmed records remain editable, but corrections must be confirmed again.

The API stores an idempotency request ID for each draft, warns about exact
same-date/destination/time matches, and enforces ownership in the repository
queries. Relevant endpoints:

- `GET /api/travel/entries`
- `POST /api/travel/entries`
- `PATCH /api/travel/entries/{id}`
- `POST /api/travel/entries/{id}/confirm`
- `GET /api/travel/groups`
- `POST /api/travel/groups`
