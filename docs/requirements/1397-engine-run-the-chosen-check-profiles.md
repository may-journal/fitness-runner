# 1397 Run the Chosen Check Profiles

## Why

My repo runs the universal checks alone, or with the local profile, by naming the profiles it wants. The local profile holds the checks that judge one org's own conventions. It is not the repo's own checks, which `fitness list` shows with scope `local` and which are universal unless they declare otherwise.

## Measurement

runs whose every check is in the repo's chosen profiles

-

runs in a repo that chooses its profiles

## Requirements

1. Skips a check outside the chosen profiles
   1. GIVEN Developer sets `profiles` to `universal`
      1. WHEN the suite runs
         1. THEN a check in the local profile shows as skipped
         2. THEN a universal check still runs
2. Shows each check's profile
   1. GIVEN AI agent has a repo with a check in the local profile
      1. WHEN `fitness list` runs
         1. THEN it prints each check's profile
3. Holds the org's profiles
   1. GIVEN Developer has an org policy that sets `profiles`
      1. WHEN the repo's config leaves out one of them
         1. THEN the run is red naming the setting
4. Reads the local profile's old name
   1. GIVEN Developer sets `profiles` to `house`
      1. WHEN the suite runs
         1. THEN the checks in the local profile run
         2. THEN a warning names `local`
