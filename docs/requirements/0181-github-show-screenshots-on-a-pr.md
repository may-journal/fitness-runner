# 0181 Show Screenshots on a PR

## Why

A reviewer sees a PR's screenshots and videos on the PR, and a private app's images never land on a public host.

## Measurement

PRs in private repos whose images only GitHub serves

-

PRs in private repos that show images

## Requirements

1. Shows images and videos on a PR
   1. GIVEN Developer has a PR
      1. WHEN I run `fitness media publish` with both kinds of file
         1. THEN its screenshots page shows each image or video under its caption
         2. THEN the page opens with the commit it was published at
         3. THEN each file over the limit is named before any upload
2. Keeps private images off public hosts
   1. GIVEN Developer has a PR in a private repo
      1. WHEN pr-check judges it
         1. THEN an image a public host serves fails it
         2. THEN its comments count from the moment they post
         3. THEN a badge or an image GitHub guards passes
         4. THEN a public repo's PR may show any image
