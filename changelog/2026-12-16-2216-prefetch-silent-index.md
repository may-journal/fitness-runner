### 2026.12.16.2216

> `fitness prefetch` still downloads every check when GitHub is slow to answer the release index.

- Fix: `fitness prefetch` downloads each check through the two-minute client after the index read falls back offline; hooks still skip the download.
- Fix: offline, prefetch still prefers a cached release and looks up no tags.
- Test: 0016.8 runs `fitness prefetch` behind a silent proxy, downloading all four checks into an empty cache and none into a restored one.
- Docs: requirement 0016.8 on a shard filling its cache while GitHub is silent on the index.
