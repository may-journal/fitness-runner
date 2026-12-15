# 0014 Relate Code by Its Names

## Why

My own check reads which declaration each name in the code reaches, so two nested types with one name keep their own members.

## Measurement

names in code that reach the declaration they mean

-

names in code a check relates

## Requirements

1. Keeps nested types apart
   1. GIVEN Developer has a check of the repo's own that reads the code's relations
      1. WHEN two outer types each hold a nested type of one name
         1. THEN each use of a member reaches its own nested type's member
         2. THEN a bare name inside an outer type reaches its own nested type
         3. THEN a call to an overloaded method reaches it
