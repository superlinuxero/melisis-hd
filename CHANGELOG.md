# Changelog

## Unreleased

- Removed the unsafe retired mode and its social-engineering response.
- Added strict validation for supported modes 0, 1 and 2.
- Removed plaintext password logging.
- Added unit tests for mode validation and credential-log absence.
- Updated golang.org/x/crypto to v0.62.0 to address the reported reachable
  vulnerabilities in v0.50.0.
- Updated indirect golang.org/x/sys to v0.51.0 and golang.org/x/term to v0.49.0.
- Separated runtime from installation: Melisis refuses real or effective root,
  requires an existing valid configuration, and no longer manages Fail2Ban.
- Retired the unsafe installer pending a reviewed implementation.
