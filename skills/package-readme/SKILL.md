---
name: package-readme
description: Format and required sections for package README.md files in bp. Covers aligned tables, what the package does, its exported API, its dependencies and the environment variables or config keys it reads. Use when creating or updating any README.md under internal/ or cmd/, or after a change that makes a package README out of date.
---

# Package READMEs

Every package under `internal/` and every tool under `cmd/` has a `README.md`. When creating or updating one:

- **Title and overview:** the package name as title, then what it does and why it exists, in a few sentences.
- **Usage:** the exported API a caller needs, with a short Go example.
- **Align all markdown tables.** Pad cells so columns line up.
- **Dependencies section:** the other bp packages it uses, linked to their README with a relative path (e.g. [`output`](../output/README.md)).
- **Configuration section:** when the package reads environment variables (`BP_*`), global flags or keys of `config.toml`, a table of them with their default and what they do.
- For a command package (`internal/commands/<area>`): a **Commands** table with the command, its alias, its arguments and flags, and what it does.
