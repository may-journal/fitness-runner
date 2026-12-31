# 1506 Keep Installed Hooks Working

## Why

Each commit already runs the newest release, so my Claude hooks enforce the same rules without another install.

## Measurement

commits after which every recorded Claude hook runs the newest release

-

commits

## Requirements

1. Moves the Claude hooks to a newer release
   1. GIVEN Developer has installed Claude hooks on an older release
      1. WHEN I commit in a fitness repo
         1. THEN the hooks run the release the commit ran
         2. THEN a release I asked for by its exact version stays
2. Loads the checks without help
   1. GIVEN Developer has installed Claude hooks
      1. WHEN Claude edits a file or stops in a fitness repo
         1. THEN the hook finds the released checks
         2. THEN it shows the red ones
