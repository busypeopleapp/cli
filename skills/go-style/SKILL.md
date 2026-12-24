---
name: go-style
description: Small Go writing rules of bp that make lint does not enforce, starting with taking pointers to values with new(expr) instead of helper functions, and writing to a strings.Builder without concatenating. Use when writing or reviewing Go code that needs a pointer to a value (optional fields, event or JSON data, params structs) or a copy of a loop or struct value, or that builds text with a strings.Builder or bytes.Buffer.
---

# Go style

## Pointers to values: `new(expr)`

Take a pointer to a value with `new(expr)` (Go 1.26), inline. Never write a helper such as `ptr[T](v) *T` or `toPtr(...)`, and never declare a temporary variable just to take its address.

```go
body := taskBody{Name: new(name), Due: new(due)}  // good

n := name                                         // bad: temporary variable
body := taskBody{Name: &n}

func strRef(s string) *string { return &s }       // bad: helper
```

Helpers that do more than take an address stay fine, e.g. turning an empty string into `nil`.

## Builders: no concatenation inside `WriteString`

Never concatenate inside `WriteString` (gopls reports it as `writestringdefault`, "inefficient string concatenation"): the concatenation allocates a string the builder then copies. Write each part, with a small `writeAll(b, parts...)` helper when there are several, or `fmt.Fprintf` for formatting.

```go
writeAll(b, label, ": ", value, "\n")      // good
b.WriteString(label + ": " + value + "\n") // bad
```

Concatenating constants only (`prefix + "\n"` where both are constants) is fine: the compiler folds it.
