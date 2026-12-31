# 0002 Get the Checks a Run Needs

## Why

Each run gets the checks my repo pins, verified, from one bundle, and works offline.

## Measurement

runs whose every check came from a verified pinned bundle

-

runs

## Requirements

1. Lists each pin
   1. GIVEN Developer has a repo's `checkVersions`
      1. WHEN I run `fitness check-versions`
         1. THEN it prints each check's own or default pin or names a bad one
2. Installs the pinned bundle
   1. GIVEN Developer has a repo pinning the bundle
      1. WHEN I run `fitness-install --with-checks`
         1. THEN the bundle installs verified into one folder linking each check
         2. THEN its checks judge as the built-ins do
3. Finds installed checks
   1. GIVEN Developer has check programs installed
      1. WHEN fitness runs them
         1. THEN it finds each
         2. THEN it agrees its protocol
         3. THEN it names how to install any missing one
         4. THEN it describes a program or script put in its place anew
4. Gets the bundle in any run
   1. GIVEN Developer has a repo pinning the bundle
   2. GIVEN none is cached
      1. WHEN I run fitness from a hook or a home with no cache
         1. THEN its checks run from the downloaded bundle
         2. THEN a tampered bundle fails it
         3. THEN a GitHub command reads the index once
5. Downloads the whole bundle up front
   1. GIVEN Developer has a repo pinning the bundle
      1. WHEN I run `fitness prefetch` or a command that needs every check
         1. THEN the bundle downloads before any check runs
6. Runs a cached bundle offline
   1. GIVEN Developer has a failing or stalling network
      1. WHEN I run fitness
         1. THEN a cached bundle runs
         2. THEN each uncached check says it was not fetched
         3. THEN a restored bundle runs against the index its release embeds
7. Prunes unused releases
   1. GIVEN Developer has a cache of unused releases
      1. WHEN I run fitness with GitHub answering
         1. THEN it deletes only what nothing uses or links or names
8. Retries a GitHub server error
   1. GIVEN Developer has an uncached pinned bundle
   2. GIVEN GitHub fails its first download
      1. WHEN I run fitness
         1. THEN a 5xx is tried again
         2. THEN a 4xx fails at once
         3. THEN it fails CI
