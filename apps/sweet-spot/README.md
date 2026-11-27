# Sweet Spot (CoGS app)

Rectangular-room mode calculator with equal-temperament note matching. All physics run in the browser; the Go API is only health and CoGS supervisor hooks.

## Local

```bash
cd apps/sweet-spot/frontend
npm install
npm run build

cd ..
cp .env.example .env
GOWORK=off go run ./cmd/app migrate -env .env
COGS_LISTEN=127.0.0.1:18789 go run ./cmd/app serve -env .env
```

Static UI: `npm run dev` in `frontend/` (Vite on 5173).

## Deploy

From repo root (after merge to `main`):

```bash
cogs launch sweet-spot -y   # first time / DNS
cogs redeploy sweet-spot    # UI + backend
```

Public page: `https://sweetspot.<zone>` (`page_subdomain = "sweetspot"` in `cogs.app.toml`).