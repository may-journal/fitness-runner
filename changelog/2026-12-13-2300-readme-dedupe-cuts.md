### 2026.12.13.2300

> Each README holds a title, one summary sentence and its links, and its other facts live in code docs.

- Docs: the READMEs readme-dedupe judged keep only their title, summary, links and Example code, and their facts moved into package docs.
- Docs: the onboarding skill and the local checks links point at the doc comment headings that now hold those steps.
- Fix: the generator writes the config keys into the config topic, and `--help` matches the llms page's command list.
- Fix: an ADR check README may link its issue as one Markdown link on its own line.
- Test: the requirement fixtures keep their READMEs within readme-dedupe, and requirements 0003 and 0004 name them.
