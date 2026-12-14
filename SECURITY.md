# Security Policy

feature-complete runs untrusted pull request code on purpose, inside a sandbox.
A way out of that sandbox, a way to reach a host it did not boot, or a way for
a pull request to read tokens or change its own test setup is a security
issue, even if it looks minor.

## Reporting a Vulnerability

Please report privately through GitHub's
[private vulnerability reporting](https://github.com/MattJColes/feature-complete/security/advisories/new).
Do not open a public issue.

Include what you did, what happened, and the smallest pull request or manifest
that shows it. You will get a reply within a week.

## Supported Versions

Nothing is released yet. Once releases start, only the latest minor version
gets security fixes.
