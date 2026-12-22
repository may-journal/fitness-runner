# 0178 Keep PR Pages

## Why

A PR shows its state on pages that update in place, so a reviewer reads one page and no trail of comments.

## Measurement

PRs whose status names their head commit

-

open PRs

## Requirements

1. Publishes a page for any tool
   1. GIVEN Developer has a tool that publishes PR pages
      1. WHEN the tool publishes a page
         1. THEN the page names the head commit
         2. THEN each file shows under its caption
         3. THEN a file GitHub refuses stops it before any upload
         4. THEN one marked comment stands in only while GitHub refuses artifacts
2. Reads a page for any tool
   1. GIVEN Developer has a PR with published pages
      1. WHEN a tool reads a page by name
         1. THEN it gets the version updated last
3. Writes one status from GitHub alone
   1. GIVEN Developer has a PR
      1. WHEN fitness writes its status
         1. THEN one state on GitHub always reads the same
         2. THEN each failed check shows as plain text with its link
         3. THEN a replaced or skipped check never counts
         4. THEN what GitHub does not answer reads as unknown
4. Keeps the status current by itself
   1. GIVEN Developer has a PR
      1. WHEN a push or a review or the end of a check starts the router
         1. THEN its page holds the new status at the newest commit
         2. THEN its one status comment holds the same text
         3. THEN an event of no single open PR writes nothing
         4. THEN a refused write only warns
