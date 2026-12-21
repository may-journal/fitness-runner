# 0022 Hold Docs to Their Template

## Why

Every doc holds only the sections its template lists, so each fact stays in the one place that owns it.

## Measurement

docs whose sections are exactly their template's

-

docs a template governs

## Requirements

1. Refuses a section the template lacks
   1. GIVEN Developer has a doc whose template lists its sections
      1. WHEN a check reads the doc against the template
         1. THEN each heading the template lacks fails naming its line
         2. THEN a template with no sections allows none
         3. THEN a heading passes in no other form
         4. THEN a doc with exactly the template's sections passes
