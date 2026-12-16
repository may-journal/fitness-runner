### 2026.12.16.1720

> The CI checks cache restores even when GitHub doesn't answer the index read.

- Fix: when every read fails, `index-key` keys the checks cache on the index the release embeds, and warns that it does.
- Fix: a source build embedding no index still names no key, and its warning says so.
- Test: 0007.2 keys the cache on the embedded index while GitHub fails each read, and names no key without one.
- Docs: requirement 0007.2 says every install step, the cache key among them, survives a GitHub outage.
