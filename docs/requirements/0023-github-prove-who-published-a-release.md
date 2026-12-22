# 0023 Prove Who Published a Release

## Why

Anyone can prove a Fitness download came from this repo's release workflow at a tagged commit, so a swapped file never runs.

## Measurement

published bundles and installers GitHub attests

-

published bundles and installers

## Requirements

1. Signs each published file
   1. GIVEN Developer has a tagged release
      1. WHEN its files are published
         1. THEN an attest job attests each one
         2. THEN only that job may sign
         3. THEN a file no release tag's run attested stops promotion
2. Runs only a proven installer
   1. GIVEN Developer has a workflow running the Fitness action
      1. WHEN it downloads the installer
         1. THEN it verifies a release tag's run attested it before running it
         2. THEN an installer from before attestations runs on its own as before
