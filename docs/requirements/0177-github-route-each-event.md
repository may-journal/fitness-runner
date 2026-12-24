# 0177 Route Each Event

## Why

My repo carries one caller workflow, and the router starts the check each issue, comment and pull request event needs.

## Measurement

events that started only the jobs they need

-

events the router heard

## Requirements

1. Starts the jobs each event needs
   1. GIVEN Developer has the router caller
      1. WHEN GitHub sends an event the caller hears
         1. THEN only the jobs that event needs run
         2. THEN each job narrows its own permissions
         3. THEN no job with a secret builds a ref or PR code
         4. THEN its run on an issue event or another run's end starts no Auto-merge
