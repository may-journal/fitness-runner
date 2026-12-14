# go-complexity

Enforces a cyclomatic complexity ceiling on Go functions, the Go-native counterpart of the house eslint rule (`complexity: max 5`).

## Behavior

[Requirement 0001](docs/requirements/0001-go-functions-stay-simple.md)

## Example

```
fitness go-complexity
```

```json
{
  "goComplexity": {
    "max": 5
  }
}
```
