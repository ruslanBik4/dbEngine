# Security policy

## Supported versions

Security fixes are made on the latest release of the `master` branch.

## Reporting a vulnerability

Please do not open a public issue for security problems. Use
[GitHub private vulnerability reporting](https://github.com/ruslanBik4/dbEngine/security/advisories/new)
and include the affected version, a description and, if possible, a way to reproduce it.

## Notes for users

- Values passed with `Args`/`Values` are always sent as bind parameters.
  Column names in options are checked against the schema. Template conditions
  in `Where` and raw SQL given to `Conn` methods are sent as written, so never
  build them from user input.
- Regular expression operators (`~`, `$`, `^`, `*` in `Where`) take a pattern.
  Escape user input with `regexp.QuoteMeta` when you mean a literal match.
- Migrations run with the privileges of the connecting role. Use a separate
  role for the application if it should not be able to change the schema.
