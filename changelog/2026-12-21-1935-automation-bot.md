### 2026.12.21.1935

> An org names its own automation bot once, and the engine and workflows stop expecting this org's.

- Feat: `FITNESS_AUTOMATION_BOT` names the automation App's bot login for comment-check, dupe-check and the approval steps; unset, it is today's.
- Feat: the reusable workflows pass it from the org variable; unset, they keep today's bot and `AUTHOR` for older engines.
- Fix: the release workflow mints its token for the calling repo's owner, not a fixed org.
- Test: requirement 1391.5 skips the named bot, written with or without `app/` and `[bot]`, and judges today's bot.
