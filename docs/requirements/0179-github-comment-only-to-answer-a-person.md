# 0179 Comment Only to Answer a Person

## Why

A PR's conversation holds only what people say and an agent's answers to them.

## Measurement

agent comments on PRs that answer a person

-

agent comments on PRs

## Requirements

1. Refuses an agent's comment that answers no one
   1. GIVEN Developer lists each agent account in `agentAccounts`
      1. WHEN comment-check judges a comment on a PR
         1. THEN a listed account's comment fails unless a person spoke last
         2. THEN a second answer in a row fails even from another agent
         3. THEN a review comment or an issue comment passes
         4. THEN no other account's comment is judged by this rule
2. Blocks such a comment before it posts
   1. GIVEN Developer has Claude commenting on a PR through gh
      1. WHEN Claude tries posting it
         1. THEN it is blocked unless a person spoke last
         2. THEN the block says where to write instead
         3. THEN one command posts at most one answer
         4. THEN it posts with a warning if GitHub can't be read
3. Blocks a comment from the wrong account
   1. GIVEN Developer has gh logged in to another account
      1. WHEN Claude tries commenting on a PR
         1. THEN it is blocked naming that account beside the list
4. Stays off until an account is listed
   1. GIVEN Developer lists no account in `agentAccounts`
      1. WHEN an agent comments on a PR
         1. THEN this rule never judges the comment
         2. THEN a list in the org's `fitness-policy.json` turns it on
         3. THEN a repo's own list adds to the org's
5. Refuses a malformed list
   1. GIVEN Developer sets `agentAccounts` to a bare login
      1. WHEN fitness reads the config
         1. THEN it stops saying what the value must be
         2. THEN a blank or repeated entry stops it too
