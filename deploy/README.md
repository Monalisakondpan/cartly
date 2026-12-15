# Deploying Cartly

Cartly runs on any Linux server with Docker. [docker-compose.prod.yml](docker-compose.prod.yml) adds HTTPS to the normal [docker-compose.yml](../docker-compose.yml): Caddy gets certificates from Let's Encrypt and is the only service reachable from the internet.

Nothing here is deployed yet. Going live needs things only the project owner can provide: a server, a domain, and accounts for email, AI and payments.

## What you need

| Item | Why | Example |
|---|---|---|
| A server with Docker | Runs everything | Any VPS with 2 GB RAM (AWS Lightsail, DigitalOcean, Hetzner) |
| Two DNS names pointing at it | One for the website, one for the API | `shop.example.com`, `api.example.com` |
| Ports 80 and 443 open | Let's Encrypt and HTTPS traffic | Server firewall / security group |
| `GROQ_API_KEY` (optional) | AI store audit and descriptions | Groq console |
| `SMTP_EMAIL`, `SMTP_PASSWORD` (optional) | Welcome, verification, reset and order emails | A Gmail app password or any SMTP service |

## Steps

```bash
git clone https://github.com/Monalisakondpan/cartly.git && cd cartly
export APP_DOMAIN=shop.example.com API_DOMAIN=api.example.com
export JWT_SECRET=$(openssl rand -hex 32) DB_PASSWORD=$(openssl rand -hex 24)
# optional: export GROQ_API_KEY=... SMTP_EMAIL=... SMTP_PASSWORD=...
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml up -d --build
```

Keep `JWT_SECRET` and `DB_PASSWORD` somewhere safe (a password manager): with a new `JWT_SECRET` everyone is logged out, and the database only opens with the password it was created with.

Then open `https://shop.example.com`. The first start takes a few minutes while images build and certificates are issued.

## What the production setup changes

- **HTTPS everywhere.** The API and website are no longer published on ports 8080 and 5173; only Caddy (80 and 443) is.
- **Secure login cookies.** `UPLOAD_BASE_URL` is `https://`, which turns on the cookie Secure flag.
- **Real client IPs.** Only Caddy, on the private Docker network, is trusted to send `X-Forwarded-For`, so rate limits and login locks see each visitor's real address.
- **Images in Postgres.** `UPLOAD_STORAGE=postgres` puts uploads in the database, so backups include them and more API servers can be added.
- **Restarts.** Every service comes back after a crash or a reboot.

## After going live

1. **Backups:** schedule `scripts/backup.sh` daily (for example with cron) and copy the files off the server. Test `scripts/restore.sh` once.
2. **Monitoring:** run Prometheus with [monitoring/prometheus.yml](../monitoring/prometheus.yml) and [monitoring/alerts.yml](../monitoring/alerts.yml) on the same Docker network.
3. **Updates:** `git pull`, then the same `docker compose ... up -d --build`. Migrations run automatically before the new API starts.

## Payments

Cartly does not take payments yet: orders are placed as `pending` and the seller marks them paid. Adding a real payment provider (Stripe or Razorpay) needs a merchant account, which only the business can open. The code is ready for it in these places:

- **Checkout** already sends an `idempotencyKey`, so a retried payment can't create two orders.
- **Order status** already has `pending → paid`; a provider's webhook would make that move instead of the seller.
- **Totals** are calculated on the server in exact cents, which is what a provider charges.

The remaining work would be: create a payment session when the order is placed, redirect the customer to the provider's page, and add a webhook endpoint that verifies the provider's signature before marking the order paid.
