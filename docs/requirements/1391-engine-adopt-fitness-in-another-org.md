# 1391 Adopt Fitness in Another Org

## Why

My org runs fitness from its own engine and checks releases, under its own names, with nothing of this org left to patch.

## Measurement

installs whose every download came from the repos my org named

-

installs in an org that names its own repos

## Requirements

1. Installs from my org's own sources
   1. GIVEN Developer sets both source settings to my org's repos
      1. WHEN fitness downloads the engine or the checks
         1. THEN every download comes from the repos I named
2. Keeps today's sources by default
   1. GIVEN Developer sets neither source setting
      1. WHEN fitness downloads the engine or the checks
         1. THEN every download comes from today's repos
3. Refuses a source it cannot read
   1. GIVEN Developer sets a source to a value that is not owner/name
      1. WHEN `fitness-install` runs
         1. THEN it stops before any download
         2. THEN it names the setting
4. Asks my org's repo despite another org's answer
   1. GIVEN Developer has a cache holding today's latest release
      1. WHEN fitness installs with my org's release repo set
         1. THEN it asks my org's repo for its latest release
5. Knows my org's own automation bot
   1. GIVEN Developer names my org's bot in `FITNESS_AUTOMATION_BOT` in any form gh writes
      1. WHEN that bot comments on an issue
         1. THEN comment-check skips its comment as it skips today's bot
         2. THEN today's bot is judged as any other author
