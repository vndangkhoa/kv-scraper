# KV Scraper

Standalone generic REST JSON scraper microservice for **KV-Netflix** (Web, Android Mobile, and Android TV).

KV Scraper ships completely clean with **zero built-in third-party media links**. You can load the built-in Creative Commons demo feeds, paste/edit your own custom JSON source definitions, or connect your own Forgejo/GitHub repository (`owner/repo`) to sync a `sources.json` manifest automatically.

## Features

- **Zero Built-In Third-Party Domains**: Ships empty (plus `/demo/mirror-a` and `/demo/mirror-b` Creative Commons demo endpoints).
- **Generic REST JSON Source Config**: Define base URLs, failover mirrors, URL templates (`{baseUrl}`, `{category}`, `{country}`, `{query}`, `{slug}`, `{page}`), and flexible dot-path field mappings.
- **Remote Git Sync**: Pull `sources.json` from Forgejo, GitHub, or any HTTPS URL using short references (`owner/repo`, `fj:owner/repo@branch`, `gh:owner/repo@branch`, or raw URL) with optional private repo token support and background auto-sync.
- **Live Per-Source Health Monitoring**: Check connectivity, latency, and item counts for every configured source in the Web UI or via `/api/sources/health`.
- **Single Inject Link**: Copy the short URL shown in KV Scraper and paste it into **KV-Netflix → Sources (`/extensions`)** — KV-Netflix deduplicates movies and merges episode servers automatically.

## Quick Start (Docker)

```bash
docker run -d \
  --name kvscraper \
  --restart unless-stopped \
  -p 8090:8090 \
  -v kvscraper-data:/app/data \
  -e ALLOW_LOCAL_URLS=true \
  -e SELF_BASE_URL=http://127.0.0.1:8090 \
  vndangkhoa/kv-scraper:latest
```

Open `http://<host>:8090/` in your browser, configure your JSON sources or Remote Git Sync, and paste the short provider link into KV-Netflix's **Sources** page.

## Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `8090` | HTTP listen port |
| `DATA_DIR` | `/app/data` | Persistent storage for `sources.json` and `sync.json` |
| `ADMIN_TOKEN` | _(empty)_ | Optional admin token for write/sync routes (leave empty for open LAN UI) |
| `ALLOW_LOCAL_URLS` | `false` | Set `true` to allow local/private source URLs (including built-in demo endpoints) |
| `SELF_BASE_URL` | `http://127.0.0.1:$PORT` | Internal loopback base URL for built-in Creative Commons demo sources |
| `PUBLIC_URL` | _(empty)_ | Public base URL shown in the Short Inject Link bar |
| `DEFAULT_GIT_HOST` | _(empty)_ | Default Forgejo/Gitea host used for bare `owner/repo` shorthands |
| `SOURCES_URL` | _(empty)_ | Optional initial remote repository or JSON URL to seed when store is empty |
| `SOURCES_TOKEN` | _(empty)_ | Optional read token for private `SOURCES_URL` repositories |

## Remote Git Sync Shorthands

- `owner/repo` — Uses `DEFAULT_GIT_HOST` (or GitHub if unset) and defaults to `main` / `sources.json`
- `fj:owner/repo` or `fj:owner/repo@branch` — Forgejo repository
- `gh:owner/repo` or `gh:owner/repo@branch` — GitHub repository
- `https://example.com/path/sources.json` — Direct HTTPS JSON endpoint

## Synology DSM Companion Package

On Synology NAS, install the **`kvscraper`** SPK from `https://syno.vndns.net` alongside **`kvnetflix`**. You can enter your own Git repository (`owner/repo` or URL) in the DSM install wizard or configure custom JSON sources anytime in the KV Scraper web UI.
