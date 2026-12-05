### 2026.12.05.1146

> The runner holds about 40% less memory in a full run and allocates less than half as much, with the same reports.

- Perf: a Go file is parsed once for its code view, comment blocks and function bodies, where it was parsed three times.
- Perf: the runner writes shared views to their pack 128 files at a time, so a run never holds them all.
- Perf: a Markdown code view slices its fenced blocks out of the text, where it joined them line by line.
- Test: requirement 0003.8 proves the first and the last of 300 files are judged as each is alone.
