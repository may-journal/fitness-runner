# 0019 Score Fitness Against Past Bugs

## Why

Each fitness release shows how many real past bugs its checks would have stopped, so I can tell whether a check pays off.

## Measurement

verified past bugs at least one check caught

-

verified past bugs

## Requirements

1. Builds a bug set from fix history
   1. GIVEN Developer has a repo with a fix PR with its cause
      1. WHEN I run `sh scripts/bug-set.sh build --set=<file>`
         1. THEN the set pairs the fix with its cause
         2. THEN only the file I name holds the set
      2. WHEN I build again after marking it verified
         1. THEN the pair stays verified with its note
      3. WHEN I verify a pair with no cause
         1. THEN it refuses until I name the cause
2. Scores fitness against the set
   1. GIVEN Developer has a verified bug set with a fitness build
      1. WHEN I run `sh scripts/bug-set.sh score --set=<file> --out=<file>`
         1. THEN it lists each check that failed at the cause
         2. THEN it counts only checks that passed before it
         3. THEN it records whether the fix's tests fail there
         4. THEN only the named file gets a line per check
      2. WHEN fitness cannot judge a pair
         1. THEN its result keeps why with no checks
3. Documents itself
   1. GIVEN Developer has the script
      1. WHEN I read its header
         1. THEN it names each subcommand
4. Turns off
   1. GIVEN Developer has bug sets turned off
      1. WHEN I run any subcommand
         1. THEN it says in one line how to enable them
5. Says a repo has enough fixes
   1. GIVEN Developer has a repo with 20 fix PRs
      1. WHEN I run `qualify`
         1. THEN it says the repo qualifies
         2. THEN its set pairs each fix
6. Refuses too few fixes
   1. GIVEN Developer has a repo with 19 fix PRs
      1. WHEN I run `qualify`
         1. THEN it fails naming the 20 fixes needed
7. Rolls up scores across repos
   1. GIVEN Developer has two repos' scores
      1. WHEN I run `rollup`
         1. THEN it sums each check's catches
         2. THEN it names no repo or PR
      2. WHEN I roll up two builds' scores
         1. THEN it refuses to mix them
