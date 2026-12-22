# 0178 Keep PR Pages

## Why

A PR shows its state on pages that update in place, so a reviewer reads one page and no trail of comments.

## Measurement

PRs whose latest status note is on their status page

-

PRs with a status note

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
3. Keeps one status page
   1. GIVEN Developer has a PR
      1. WHEN I run `fitness status publish` twice
         1. THEN one status page holds the second text
         2. THEN it opens with a row stating how current it is
         3. THEN an unreadable command line publishes nothing
4. Shows the status on a phone
   1. GIVEN Developer has a PR
      1. WHEN I run `fitness status publish`
         1. THEN one marked comment holds the same text
         2. THEN it links to the page on the Artifacts tab
         3. THEN a text with a table publishes nothing
         4. THEN a failed page or comment is named
