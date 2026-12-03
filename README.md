# `kv-scraper`

Standalone, legal-clean generic REST JSON scraper microservice.

- Inject your own external JSON REST API templates (`homeUrl`, `categoryUrl`, `listUrl`, `countryUrl`, `searchUrl`, `detailUrl`, plus mirror failover and custom JSON dot-path mappings) via the built-in web dashboard (`/`) or `/api/sources`.
- Exposes a clean provider API (`/manifest.json`, `/api/catalog`, `/api/country`, `/api/search`, `/api/movie/{slug}?all=1`, `/api/genres`, `/api/countries`) for Clean `KV-Netflix` Web, Mobile, and Android TV clients.
- Ships with built-in legal Creative Commons demo endpoints (`/demo/mirror-a`, `/demo/mirror-b`) to test multi-source movie and episode server deduplication end-to-end.
