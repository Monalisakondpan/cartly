# Cartly

[![CI](https://github.com/Monalisakondpan/cartly/actions/workflows/ci.yml/badge.svg)](https://github.com/Monalisakondpan/cartly/actions/workflows/ci.yml)

A full-stack, multi-tenant e-commerce platform with an **LLM-powered store-audit agent**. Sellers create their own stores, customers browse and buy across the platform, and admins manage everything from a dedicated dashboard. Web and native mobile clients share one Go/GraphQL backend.

## Highlights
- **AI agent with a human in the loop:** an LLM audits each seller's catalog and proposes fixes as structured JSON. Nothing changes until the seller approves.
- **Guardrails against hallucination:** proposals are checked against the real catalog, an action allow-list and a strict payload schema before they are stored.
- **Reliability:** retries with exponential backoff for rate limits, server errors and malformed model output, plus structured tracing of every agent run.
- **Evaluated, not just tested:** a golden-set LLM eval scored on precision and recall runs in CI, alongside 430 automated tests (212 Go + 152 web Vitest + 45 mobile Vitest + 17 mobile screen tests + 4 end-to-end browser tests).
- **Security by design:** JWT with refresh-token rotation in httpOnly cookies, instant session cut-off (logout from all devices, password change and suspension take effect on the next request), a Content Security Policy, per-account login lockout, bcrypt, parameterized SQL, per-IP rate limiting, GraphQL query cost and depth limits, and server-side ownership checks on every write.

## Tech Stack
- **Backend:** Go · GraphQL (gqlgen) · PostgreSQL · JWT Auth · bcrypt
- **Web Frontend:** React · TypeScript · Vite · Apollo Client
- **Mobile:** React Native (Expo) · TypeScript · Expo Router · Apollo Client
- **AI:** Groq (`openai/gpt-oss-20b`): product descriptions and a guarded, human-in-the-loop store-audit agent
- **Testing:** Go testing (212 tests, incl. PostgreSQL integration, concurrency tests and a golden-set LLM eval, with coverage in CI) · Vitest + React Testing Library (152 web tests) · Vitest (45 mobile logic tests) and Jest + React Native Testing Library (17 mobile screen tests) · Playwright (4 end-to-end tests through the real website, API and database)
- **CI:** GitHub Actions, running backend, frontend and mobile tests and builds on every push and pull request
- **Security scanning:** CodeQL static analysis (SAST) for Go and TypeScript, govulncheck for Go, npm audit for both apps, and Dependabot pull requests for vulnerable dependencies

## Deployment
Not yet deployed to a cloud host, but ready for one: `docker compose up --build` runs Postgres, the migrations, the API and the website (see below), and [deploy/](deploy/README.md) adds automatic HTTPS (Caddy and Let's Encrypt) for a real server in one command. The API image is a 41 MB distroless, non-root image with a built-in health check; the website is served by an unprivileged nginx with security headers.

## Architecture

```
CARTLY/
├── backend/   # Go GraphQL API + PostgreSQL
├── frontend/  # React web app
├── mobile/    # Expo React Native app
└── .github/   # CI workflows
```


All three clients (web, mobile) talk to the same backend API, ensuring feature parity and a single source of truth for business logic.

### Backend structure

```
backend/
├── cmd/server/      # Entry point: HTTP server with timeouts, graceful shutdown, routes
├── cmd/migrate/     # Schema migrations: up, status, baseline
├── cmd/agenteval/   # Live LLM evaluation against quality thresholds
├── graph/           # GraphQL schema; thin resolvers in schema.resolvers.go call one file per area (auth_service.go, stores_, products_, categories_, orders_, admin_service.go, agent.go, ...)
├── migrations/      # Numbered SQL migrations, embedded in the binary
└── internal/
    ├── ai/          # LLM agent, guardrails, retries, eval scoring
    ├── auth/        # JWT, password hashing, refresh/reset tokens
    ├── email/       # Transactional email: escaped templates, retries, timeouts
    ├── health/      # /healthz and /readyz checks
    ├── migrate/     # Migration runner (transactional, advisory-locked)
    ├── money/       # Exact money arithmetic in integer cents
    ├── apperr/      # User-safe errors with stable codes
    ├── gqlguard/    # GraphQL depth, width and repeated-field limits
    ├── ratelimit/   # Per-client rate limiting (proxy-aware)
    ├── shipping/    # Package-size suggestion logic
    ├── storage/     # Image upload handling
    ├── logger/      # Structured JSON logging (zerolog)
    ├── requestid/   # Request IDs and access logging
    ├── config/      # Environment configuration
    └── db/          # Database connection
```


## Key Features

**Multi-role authentication**
Three completely separate account types — Owner (sellers), Customer (buyers), and Admin (platform management) — each with their own table, JWT role claim, and permissions. Includes refresh tokens and a full forgot/reset-password flow (with email-enumeration protection) for all three roles. An **Account** page (web: click your name in the header; app: the Account button) lets a logged-in user change their password (wrong current passwords count toward the login lock, and every session ends afterwards) or **log out of all devices**. Sellers and customers can also **download all their data** as JSON (the app shares it) and **delete their account** with their password: a customer's name, contact details and delivery addresses are wiped while order records stay for the stores (refused while an order is still on its way), and a seller's store is closed first so their customers keep their order history.

**Store & product management**
Sellers create a store, edit its name, address and description, add, rename and delete categories (deleting one keeps its products), and run full CRUD on products — including image upload and AI-generated product descriptions (Groq). All of this works on the website and in the mobile app.

**Customer shopping flow**
Browse stores → search a store's products or filter them by category → view product details → add to cart → checkout (with inline account creation/login and a delivery address) → place order. The address is saved on the order, so a later change can't rewrite where past orders went. Checkout loads the store's current prices and stock and tells the customer what changed since the items were added; the server also refuses an order whose total differs from the one the customer saw, so nobody is charged a price they didn't see. Orders are idempotent — accidental double-submission never creates duplicate orders. Stock is checked and updated atomically at order time. Customers see all their orders across stores on a **My Orders** page (store, date, items, delivery address, status, total), paged 10 at a time, and can cancel an order while it is still pending. Customers get an email when an order is confirmed, shipped, delivered or cancelled (including orders cancelled because a store closed).

**Order handling**
Sellers move orders forward only: pending → paid → shipped → delivered, and an order can be cancelled until it ships. Each order shows the delivery address and the buyer's email, so the seller can ship it. Cancelling puts the items back into stock exactly once, even if two cancels race. Products that have been ordered are archived instead of deleted, so they disappear from the store but order history keeps them; their slug becomes free again.

**AI store-audit agent (human in the loop)**
An LLM agent (Groq, `openai/gpt-oss-20b`, JSON mode) reviews a seller's catalog and proposes fixes: reorder reminders for low-stock items, write missing descriptions, correct prices that look like typos (zero, or more than 10× above or below the store's median price, such as 2999 typed for 29.99). The agent never changes data on its own:

1. **Propose:** `runStoreAuditAgent` sends the store's catalog to the LLM and gets back structured JSON proposals.
2. **Guardrails:** every proposal is checked before it is stored. It must name a product in *this* store (hallucinated or foreign IDs are blocked), use an allow-listed action whose trigger condition really holds (e.g. restock only when stock < 5), and carry a strictly-typed payload within safe bounds (no unknown fields, restock 1–1000, a corrected price within 10× of the median). Duplicates and anything over 5 proposals per run are dropped, and a product can't have two pending proposals for the same action.
3. **Retries:** network errors, rate limits (429), 5xx responses and malformed model JSON are retried with exponential backoff, within an overall time budget. Client errors (4xx) fail fast.
4. **Human review:** proposals are stored as `PENDING`. The seller approves or rejects each one in the dashboard. Approving applies the change and marks the proposal `APPROVED` in a single transaction, with a row lock so it can't be applied twice. A restock alert is only a reorder reminder: approving it never changes the stock count, which the seller updates when the goods actually arrive, so the shop can't sell items it doesn't have.
5. **Cost limits:** each seller may run 10 audits and generate 30 descriptions per hour (counted in the database, safe under parallel requests). Description requests check the name and keywords first, and an answer longer than the description field is cut at a word boundary.
6. **Tracing:** each run logs structured JSON (zerolog) with a run ID, attempts, latency, and counts of accepted, blocked and already-pending proposals. Each blocked proposal is logged with the reason.
7. **Prompt-injection defences:** store names and product text are written by sellers, so they reach the model only as JSON-escaped data between `<catalog>` markers, and both prompts say that text inside is data, never instructions. AI-written descriptions containing links, email addresses, HTML or markdown (what a steered model usually tries to add) are refused, both in audit proposals and in the description generator. The guardrails and human approval above still apply to everything else, and a seller can only ever affect their own store.

**Admin dashboard**
Platform-wide stats with clickable drill-down views into all stores, owners, customers, and orders. Deleting a store **closes** it in one transaction instead of erasing it: the store and its products disappear from Cartly, orders that haven't shipped are cancelled, and the seller's account is deleted, but every order is kept, so customers keep their history and the platform keeps its sales records. The database itself refuses to delete a store that has orders, and a seller whose store is open can't be deleted. Sellers can close their own store the same way, keep their account and open a new one; a closed store's web address becomes free again. Admins can also **suspend** a seller or customer instead of deleting anything: the account can't log in, its sessions end on its next request, and a suspended seller's store is hidden and takes no orders until the admin reactivates it.

## Security
- Parameterized SQL throughout — no string-concatenated queries
- Every write is scoped to the authenticated user's own store, verified server-side against the database, not just their role. A product can only use a category of its own store
- Slugs (stores, products, categories) must be lowercase letters, numbers and single hyphens, so they can't break links; names can't be blank
- Product images must be files uploaded to Cartly itself: links to other sites (tracking pixels, unsafe content) are refused
- Order placement validates and updates stock atomically within a single database transaction, so concurrent orders can't oversell inventory
- Account creation and session-token issuance run as a single atomic operation
- Per-client rate limiting (100 req/min, burst 20). `X-Forwarded-For` is only trusted from configured proxies, so clients can't pick their own bucket, and memory use is capped
- GraphQL operations are checked before any resolver runs: max nesting depth 6, max 10 top-level fields, and login, password-reset, order and AI mutations allowed once per request, so aliases can't turn one request into many password guesses
- Query cost analysis: list fields are priced by the rows they can return, with a budget of 1,200 per operation. Product lists are capped at 100 rows, query documents at 5,000 tokens and request bodies at 1 MB
- In production (`APP_ENV=production`) the GraphQL playground, schema introspection and "did you mean" field hints are switched off
- Errors never expose internals: one error presenter shows only messages marked as user-safe, each with a stable code (`BAD_USER_INPUT`, `UNAUTHENTICATED`, `FORBIDDEN`, `NOT_FOUND`, `CONFLICT`). Database constraint errors become friendly messages ("an account with this email already exists"), and anything else, such as raw SQL, network or AI-provider errors and panics, is logged in full and returned as a generic message
- Every request gets an ID, returned in the `X-Request-ID` header, in each error and in every log line, so a user's error report can be matched to the exact server log
- Bcrypt password hashing and short-lived (15 min) JWT access tokens. Parsing pins HS256 (no `alg: none` or algorithm switching) and requires an expiry, the Cartly issuer and a known role
- The server refuses to start without a JWT secret of at least 32 characters, so a missing setting can never let anyone forge login tokens. Configuration problems are all reported at once on startup
- The website keeps its 30-day refresh token in an **httpOnly, SameSite=Strict cookie** (one per role, scoped to `/query`, `Secure` over HTTPS), so no script on the page, including an injected one, can read it. The mobile apps receive it in the response body for secure storage
- The website sends a strict **Content Security Policy** (only our own scripts, only our own API, no framing) and a Permissions-Policy on every page
- **Email verification:** new sellers and customers get a single-use confirmation link (24 hours) and must confirm their address before opening a store or placing an order, so nobody can sign up with someone else's address. The link page asks for a button press, so mail scanners that open links can't confirm for the user. A new link can be sent from the Account page once a minute. A server without email settings (local development) can't send links, so its accounts count as confirmed
- **Per-account login lockout:** 5 wrong passwords within 15 minutes lock that login for 15 minutes **from that network only**, so a stranger can't lock the real owner out; 20 wrong passwords from any mix of networks lock the account for everyone, which stops guessing spread over many IP addresses. A password reset lifts both. Unknown emails are counted the same way and take the same bcrypt time, so neither the answer, the lock nor the timing reveals which emails have accounts
- **Expired tokens are removed:** an hourly job deletes login sessions and password-reset and email-verification links a day after they expire, so those tables don't grow forever (revoked sessions are kept until expiry so a stolen token can still be detected)
- Refresh tokens are stored only as SHA-256 hashes and are single-use: each refresh rotates the token inside a row-locked transaction, and replaying an old token (a sign it was stolen) ends every session of that account
- Logout revokes the session on the server, "log out of all devices" ends every session of the account, and a password reset ends all existing sessions
- Image uploads require a logged-in seller, are limited to 300 images / 500 MB per seller, are capped at 5 MB each, are type-checked from their bytes (JPEG, PNG, GIF, WebP only) and are served with `nosniff` and a sandboxing CSP
- Password reset links are single-use (consumed atomically, so two requests racing with one link can't both succeed), expire after 1 hour, are invalidated when a newer link is sent, and are limited to one email per account per minute
- The password policy (8–72 characters, upper and lower case, number, special character) is enforced on the server, not just in the browser
- Input length validation, client and server side
- Emails are built from escaped templates, so a name like `<a href="…">Verify</a>` cannot turn into a phishing link sent from Cartly's address, and recipient addresses are validated so a line break cannot add hidden `Bcc` recipients
- Each customer's idempotency keys are private: sending another customer's key never returns their order

## Reliability
- **Orders can't oversell or go negative:** stock is checked and decremented in one `UPDATE … WHERE stock_quantity >= qty`, rows are locked in a fixed order to avoid deadlocks, quantities must be 1–1000, and CHECK constraints make the database itself refuse negative stock, prices, totals or quantities. A test has 10 buyers race for the last item and exactly one wins
- **Exact money:** totals are computed in integer cents and stored as `NUMERIC(10,2)`; prices must be positive with at most two decimals (19.999 is rejected, not rounded)
- **Double-submit safe:** a checkout submitted twice at once places one order and returns it to both requests
- **No N+1 queries:** order items for a whole list load in one query, and foreign keys are indexed
- **Every list is paged:** orders, stores and the admin lists take `limit` (1–100, default 50) and `offset`, are priced by their limit in the query cost budget, and show 20 rows per page with Previous/Next on the website
- **Unused images are cleaned up:** every upload is recorded against its seller, and an hourly job deletes images no product uses once they are 24 hours old (deleted products and stores, abandoned uploads)
- **Fast first load:** each page is a separate file loaded on demand, so the main bundle is 335 kB instead of 533 kB
- **Accessible forms:** every form label is linked to its field, so screen readers announce each field and clicking a label focuses it
- **Server timeouts and graceful shutdown:** slow clients are cut off; on `SIGTERM` the server reports not-ready, stops taking new connections and lets in-flight requests finish before closing the database pool
- **Health checks:** `/healthz` (process up) and `/readyz` (database reachable, 2 s timeout) for Docker, Kubernetes or a load balancer
- **Bounded database use:** at most 20 connections, a 5 s connect timeout and a 30 s `statement_timeout`
- **Background email** with per-attempt timeouts, retries with backoff for temporary failures, and a cap on concurrent sends
- **Versioned migrations:** each migration runs in a transaction and is recorded in `schema_migrations`; an advisory lock stops two instances migrating at once

## Running Locally

**Prerequisites**
- Go 1.26.12+ (older 1.26 releases have known security fixes missing; `go` downloads the right version automatically)
- Node.js 20+ for the website; 22.13+ or 24 for the mobile app (Expo SDK 58)
- PostgreSQL 14+
- Or just Docker: see "Run everything with Docker" below
- Expo Go app from the App Store or Play Store (the mobile app uses Expo SDK 58, the version current store builds run)

### Run everything with Docker
```bash
export JWT_SECRET=$(openssl rand -hex 32)
docker compose up --build
```
Opens on http://localhost:5173 (API on http://localhost:8080). If those ports are taken: `WEB_PORT=5180 API_PORT=8090 docker compose up --build`. Migrations run automatically before the API starts.

### 1. Database setup
Create an empty PostgreSQL database named `cartly`. The schema is applied in step 2.

### 2. Backend
Create `backend/.env`:
```bash
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=your-db-password
DB_NAME=cartly
DB_SSLMODE=disable          # use require / verify-full for a remote database
JWT_SECRET=                 # required, 32+ characters: openssl rand -hex 32
GROQ_API_KEY=               # optional, enables the AI features
FRONTEND_URL=http://localhost:5173
APP_ENV=development         # production turns off the playground and introspection
TRUSTED_PROXIES=             # load balancer IPs/CIDRs allowed to set X-Forwarded-For
RATE_LIMIT_PER_MINUTE=100   # API requests per client IP per minute
REDIS_URL=                  # optional, e.g. redis://localhost:6379/0: one rate limit shared by all API servers
METRICS_ADDR=               # optional, e.g. :9090: Prometheus metrics at /metrics on a separate, internal port
UPLOAD_STORAGE=disk         # disk (one server) or postgres (images shared by all API servers, included in backups)
SMTP_EMAIL=                 # optional, enables emails (Gmail: use an app password)
SMTP_PASSWORD=
SMTP_HOST=smtp.gmail.com    # STARTTLS on SMTP_PORT (default 587)
```
The server checks this on startup and refuses to run if `JWT_SECRET` or a database setting is missing. See `internal/config/config.go` for every variable.

Then apply the migrations and start the server:
```bash
cd backend
go run ./cmd/migrate          # applies pending migrations; "status" lists them
go run ./cmd/server
```
If your database was set up by hand with the old `psql -f` commands, tell the tool which files already ran (for example 001–004) before the first `up`:
```bash
go run ./cmd/migrate baseline 4
```
Runs on http://localhost:8080 — GraphQL Playground available at the root in development.

Admin accounts have no self-serve signup by design. Create one directly in the database:
```sql
CREATE EXTENSION IF NOT EXISTS pgcrypto;
INSERT INTO admins (email, password_hash)
VALUES ('you@example.com', crypt('yourpassword', gen_salt('bf')));
```

### 3. Web frontend
```bash
cd frontend
npm install
npm run dev
```
Runs on http://localhost:5173.

### 4. Mobile app
```bash
cd mobile
npm install
npx expo start
```
Scan the QR code with the Expo Go app on your phone. In development the app finds the backend on the same computer that runs `npx expo start` (port 8080), so no IP address needs editing. To point it elsewhere, copy `mobile/.env.example` to `mobile/.env` and set `EXPO_PUBLIC_API_URL` (or only `EXPO_PUBLIC_API_PORT`, e.g. `8090` for the Docker demo). Release builds require `EXPO_PUBLIC_API_URL` and should use `https`.

What the mobile app does:
- **Sessions:** tokens live in the device's secure storage (Keychain / Keystore via `expo-secure-store`) and are refreshed automatically before they expire; logout revokes the session on the server
- **Checkout:** one order per checkout even on a double tap (a per-cart idempotency key), quantities limited to 1–1,000 and to stock, totals in exact cents
- **Customers:** My Orders with paging, forgot password
- **Sellers:** create a store, manage products and categories with input checks, move orders only along the allowed status steps (with confirmation before cancelling), and review the **AI Store Audit** proposals (Approve / Reject)
- **Admins:** platform stats and paged lists of stores, sellers, customers and orders
- **Errors are shown, not hidden:** every screen shows a readable message with a Try again button
- **Accessibility:** every text field and the show/hide password buttons have screen-reader names (checked by a test)

## Testing
```bash
# Backend
cd backend
go test ./...

# Web frontend
cd frontend
npm run test

# Mobile app
cd mobile
npm test
```
CI runs all three test suites (backend, frontend, mobile) automatically on every push and pull request via GitHub Actions. The backend job builds the schema with the migration tool, runs the tests with the race detector and uploads a coverage report; the frontend job runs the full production build (`npm run build`), so a type error fails CI; the mobile job type-checks, lints with zero warnings allowed and runs its logic tests (Vitest) and screen tests (Jest with jest-expo and React Native Testing Library: login, forgot password, My Orders and the account screen). Backend tests run against a disposable Postgres service container spun up inside the CI job itself, so no real credentials are needed there.

**End-to-end tests** ([e2e/](e2e/)) drive a real Chromium browser with Playwright through the whole app, built from the current code with Docker Compose: a seller registers, opens a store and adds a product; a customer finds it, buys two and enters a delivery address; the seller sees the address, marks the order paid and shipped; the customer sees it as shipped in My Orders. They also check the stock count, the session surviving a page reload (the httpOnly refresh cookie), a refused login, the login guard and the not-found page. Run them with `bash e2e/run.sh` (Docker only; nothing is published on your ports and the test database is deleted afterwards). CI runs them on every push and pull request.

A separate **Security** workflow runs on every push, every pull request and once a week: CodeQL (security-extended queries) scans the Go and TypeScript code, `govulncheck` fails on Go vulnerabilities the code can actually reach, and `npm audit` fails on high or critical advisories in the website or the app. Dependabot ([.github/dependabot.yml](.github/dependabot.yml)) opens weekly pull requests for Go, npm, Docker and GitHub Actions updates; Expo's own packages are left to `npx expo install --fix`, because Expo pins their versions together.

### Agent tests and evaluation
- **Unit tests** (`internal/ai/agent_test.go`) run the agent against a fake LLM server: retry on 503/429, recovery from malformed JSON, giving up after max retries, no retry on 401, and blocking hallucinated proposals.
- **Guardrail eval** (`internal/ai/testdata/eval_cases.json`) replays recorded and adversarial model outputs (hallucinated IDs, false triggers, disallowed actions, out-of-range or extra-field payloads, duplicates, the per-run cap) and scores precision and recall. It runs in CI, so a regression fails the build.
- **Integration tests** (`graph/agent_test.go`) run against Postgres: proposals stay pending until approved, an approval applies exactly once, a rejection changes nothing, and another seller can't see or approve your proposals.
- **Live eval** scores the real model on fixed catalog scenarios and exits non-zero below the thresholds. Use it before changing the model or prompt:
  ```bash
  cd backend
  GROQ_API_KEY=... go run ./cmd/agenteval -runs 3 -min-precision 0.9 -min-recall 0.8
  ```

## Running more than one API server
Everything a server remembers between requests is shared, so several copies can run behind a load balancer:
- **Sessions, login lockouts, AI quotas, idempotency keys** live in Postgres.
- **Rate limits** live in Redis when `REDIS_URL` is set (Docker Compose sets it): one count per client for all servers. If Redis is unreachable, each server falls back to its own in-memory limit instead of failing requests.
- **Uploaded images** live in Postgres with `UPLOAD_STORAGE=postgres` (the default `disk` keeps them on one server's disk). The storage sits behind a small interface (`internal/storage/blobs.go`), so an object store such as S3 would be one more implementation.
- Set `TRUSTED_PROXIES` to the load balancer's addresses so the real client IP is used.

## Monitoring

With `METRICS_ADDR` set (Docker Compose uses `:9090`), the API serves Prometheus metrics at `/metrics` on that separate port, which is never published on the public API port:

- `cartly_http_requests_total{route,code}` and `cartly_http_request_duration_seconds{route}`: traffic, error rate and latency per route (routes are a fixed list, so URLs can't create endless series)
- `cartly_http_requests_in_flight`, database pool gauges (`cartly_db_connections_in_use`, `_idle`, `_max`, `cartly_db_connection_waits_total`), plus Go runtime and process stats

[monitoring/prometheus.yml](monitoring/prometheus.yml) is a ready scrape config and [monitoring/alerts.yml](monitoring/alerts.yml) has five alerts (API down, over 5% server errors, slow requests, a flood of rate-limited requests, database pool exhausted), checked with `promtool`. Every log line already carries the request ID, so an alert can be traced to the requests behind it.

## Backups
```bash
bash scripts/backup.sh               # database (+ images on disk) -> ./backups, newest 7 kept
bash scripts/restore.sh backups/cartly-<date>.dump [backups/uploads-<date>.tar.gz]
```
`backup.sh` takes a compressed `pg_dump` of the Docker Compose database (with `UPLOAD_STORAGE=postgres` that includes every image) and, with disk storage, a copy of the uploads volume. `restore.sh` asks for confirmation and restores in one transaction, so a failed restore leaves the database as it was. Schedule `backup.sh` daily (cron or Task Scheduler) and copy `./backups` to another machine or cloud storage; a backup on the same disk is lost with it.

## Known Limitations (by design)
- **No payment processing** — order placement is fully functional, but no real payment gateway (e.g., Stripe) is integrated yet: it needs a merchant account. [deploy/README.md](deploy/README.md#payments) lists what is already in place (idempotent checkout, server-side totals, a `pending → paid` status) and what a provider would add.
- **Single-currency** — no multi-currency support.
- **Not yet deployed** — it needs a server and a domain. The production setup in [deploy/](deploy/README.md) (HTTPS, secure cookies, real client IPs, restarts) is checked with `docker compose config` and `caddy validate`, but has not run on a real server yet.
- **Access tokens stay in localStorage** — the 15-minute access token is still readable by page scripts; only the long-lived refresh token moved to a cookie. The CSP is the main defence against injected scripts.
- **No on-device mobile tests** — the app's logic tests and screen tests render and tap through screens in Node (React Native Testing Library), but nothing drives the app on a real phone or emulator (e.g. Maestro or Detox); the website has real-browser end-to-end tests.

## Why This Project
Built as a portfolio piece demonstrating full-stack, multi-client architecture: a single backend serving both a web and native mobile client, an LLM agent built with guardrails, human review and evaluation, real security practices (not just CRUD) and automated testing — the kind of engineering discipline expected in a production environment, not just a tutorial project.
