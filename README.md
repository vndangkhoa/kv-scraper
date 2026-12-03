# KV Scraper

Standalone generic REST JSON scraper microservice for **KV-Netflix** (Web, Android Mobile, and Android TV).

KV Scraper ships completely clean with **zero built-in third-party media links**. Follow the guide below to load the built-in Creative Commons demo, paste your own JSON source definitions, or sync a `sources.json` manifest from your own Forgejo or GitHub repository.

---

## Step-by-Step User Guide

### Option A: Sync from Your Own Git Repository (Recommended)
1. Create a Git repository on **GitHub** or **Forgejo** (for example: `your-username/my-scraper-sources`).
2. Add a file named **`sources.json`** at the repository root using the [`sources.example.json`](sources.example.json) template below.
3. Open the **KV Scraper** Web UI (`http://<nas-ip>:8090/`) and in **Remote Git Sync**, enter your repo:
   - `gh:your-username/my-scraper-sources` (GitHub)
   - `fj:your-username/my-scraper-sources` (Forgejo)
   - `your-username/my-scraper-sources` (uses `DEFAULT_GIT_HOST`, or GitHub if unset)
   - Or a direct raw JSON URL (`https://.../sources.json`)
   - *(Optional)* If your repository is private, open **Sync Options** and paste a read-only personal access token (`Repo Token`), choose `replace` or `merge`, and optionally set an auto-sync interval.
4. Click **Save & Sync**.

### Option B: Paste or Edit JSON Directly in KV Scraper UI
1. Open the **KV Scraper** Web UI and expand **Add / Edit Source or Bulk JSON**.
2. Choose **Form Editor** to add one API at a time, click **Load Legal Demo (2 Mirrors)** to test with the built-in Creative Commons feeds, or click **Bulk JSON Import / Export** and paste your JSON array matching [`sources.example.json`](sources.example.json).
3. Click **Import JSON** (or open the in-app **Setup Guide & JSON Template** card and click **Load Template into Bulk JSON Editor**).

### Step 3: Verify Health & Connect KV-Netflix
1. Confirm your enabled sources show green **Healthy** badges in **Sources & Live Health** (latency and item count per source).
2. Copy the **Short Inject Link** at the top of KV Scraper (e.g. `scraper.example.com` or `192.168.1.10:8090`).
3. Open **KV-Netflix → Sources (`/extensions`)** (or Settings → Provider Sources on Android Mobile / TV), paste the link, and save. KV-Netflix automatically deduplicates movies and merges playback servers across all healthy sources.

---

## Full `sources.json` Template

See [`sources.example.json`](sources.example.json) for a copy-pasteable starter array:

```json
[
  {
    "id": "example-primary",
    "name": "Example REST Source",
    "enabled": true,
    "baseUrl": "https://api.example.com",
    "mirrors": [
      "https://api.example.com",
      "https://mirror.example.com"
    ],
    "imageBaseUrl": "https://cdn.example.com",
    "timeoutSeconds": 15,
    "endpoints": {
      "homeUrl": "{baseUrl}/v1/api/list/latest?page={page}",
      "listUrl": "{baseUrl}/v1/api/list/{category}?page={page}",
      "listSlugs": ["movies", "series", "animation"],
      "countryUrl": "{baseUrl}/v1/api/country/{country}?page={page}",
      "countrySlugs": ["us", "kr", "jp"],
      "categoryUrl": "{baseUrl}/v1/api/genre/{category}?page={page}",
      "searchUrl": "{baseUrl}/v1/api/search?keyword={query}&page={page}",
      "detailUrl": "{baseUrl}/v1/api/movie/{slug}",
      "genresUrl": "{baseUrl}/v1/api/genres",
      "countriesUrl": "{baseUrl}/v1/api/countries"
    }
  }
]
```

> **Tip:** KV Scraper accepts either a JSON array `[ ... ]` or `{ "sources": [ ... ] }`.

---

## Endpoint Template Placeholders

| Placeholder | Replaced With | Used In |
| :--- | :--- | :--- |
| `{baseUrl}` | `baseUrl` or current failover mirror in `mirrors` | All endpoint templates |
| `{page}` | 1-based page index (`1`, `2`, ...) | `homeUrl`, `listUrl`, `categoryUrl`, `countryUrl`, `searchUrl` |
| `{category}` | Requested slug or category key | `listUrl`, `categoryUrl` |
| `{country}` | Country slug from `countrySlugs` | `countryUrl` |
| `{query}` | URL-escaped search keyword | `searchUrl` |
| `{slug}` | Movie slug or ID | `detailUrl`, `episodeDetailUrl` |
| `{movieId}` | Movie ID from detail response | `episodeDetailUrl` |
| `{episodeSlug}` | Episode slug (2-step API) | `episodeDetailUrl` |
| `{episodeId}` | Episode ID (2-step API) | `episodeDetailUrl` |
| `{episodeNumber}` | Numeric episode index (2-step API) | `episodeDetailUrl` |

---

## Custom Field Mappings (`fields`) Reference

Every `fields` property accepts a comma-separated list of dot-paths tried in order. If omitted, KV Scraper uses these defaults:

| Key | Default Dot-Paths |
| :--- | :--- |
| `listItemsPath` | `data.items,items,results,movies,data` |
| `imageDomainPath` | `data.APP_DOMAIN_CDN_IMAGE,APP_DOMAIN_CDN_IMAGE,imageBaseUrl,image_base_url` |
| `detailMoviePath` | `data.item,data.movie,data.film,movie,film,item,result,data.result,data` |
| `detailEpisodesPath` | `data.item.episodes,data.movie.episodes,data.film.episodes,data.episodes,episodes,movie.episodes,film.episodes,item.episodes,data.servers,servers,movie.servers,data.item.servers,data.seasons,seasons` |
| `id` | `_id,id,slug` |
| `slug` | `slug,id` |
| `title` | `name,title` |
| `originalTitle` | `origin_name,original_title,originalTitle` |
| `description` | `content,description,overview` |
| `thumbnail` | `poster_url,thumb_url,thumbnail,poster` |
| `backdrop` | `thumb_url,backdrop_url,backdrop,poster_url` |
| `year` | `year,release_year` |
| `quality` | `quality,episode_current` |
| `lang` | `lang,language` |
| `time` | `time,duration` |
| `director` | `director` |
| `cast` | `actor,cast,casts` |
| `category` | `category,categories,genres` |
| `country` | `country,countries` |
| `trailerUrl` | `trailer_url,trailerURL,trailer` |
| `tmdbId` | `tmdb.id,tmdb_id,tmdbId` |
| `imdbId` | `imdb.id,imdb_id,imdbId` |
| `serverName` | `server_name,serverName,server,label,name,title` |
| `serverItems` | `server_data,items,episodes,data,list,links,sources,streams,servers` |
| `episodeName` | `name,title,episode_name,slug` |
| `episodeStream` | `link_m3u8,stream_url,streamUrl,m3u8_url,m3u8Url,m3u8,video_url,videoUrl,hls_url,hlsUrl,hls,file,source,stream,url,src,link,play_url,playUrl` |
| `episodeEmbed` | `link_embed,embed_url,embedUrl,embed,iframe_url,iframeUrl,iframe,player_url,playerUrl,player` |
| `episodeSubtitles` | `subtitles,tracks,captions` |

---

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

## Synology DSM Companion Package

On Synology NAS, install **`kvscraper`** from `https://syno.vndns.net` alongside **`kvnetflix`**. You can enter your own Git repository (`owner/repo` or URL) in the DSM install wizard or configure custom JSON sources anytime in the KV Scraper web UI.
