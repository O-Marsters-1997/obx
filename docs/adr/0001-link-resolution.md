# 1. How links resolve

Status: accepted, 2026-12-29

A link resolves in this order: a relative path if it starts with `./` or `../`, then an exact path from the vault root, then a file name that is unique in the vault. Each step tries the text as written, then with `.md` added.

- A name shared by several files is ambiguous. obx reports it and never picks one, so a rename cannot rewrite the wrong link.
- Matching ignores case. If two files differ only by case, an exact match wins.
- A rename compares where every link leads before and after the move, and rewrites those that would change. This also covers links to other notes that the new name would make ambiguous.

YAML is read with `go.yaml.in/yaml/v3`, because it reports line and column for each value. Property edits replace text in place, and obx re-reads the result before writing it.
