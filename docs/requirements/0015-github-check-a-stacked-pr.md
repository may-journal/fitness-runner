# 0015 Check a Stacked PR

## Why

A PR that says it is stacked must sit in a native stack, so it merges after the PRs below it.

## Measurement

stacked PRs that GitHub holds in a native stack

-

PRs that say they are stacked

## Requirements

1. Checks a stacked PR against GitHub
   1. GIVEN Developer has a PR that says it is stacked
      1. WHEN pr-check judges it
         1. THEN it fails unless GitHub holds it in a native stack
         2. THEN its title counts as much as its body
