# Security Policy

## Supported versions

Only the latest `master` branch / latest release receives security fixes.

## Reporting a vulnerability

Please **do not** open a public issue for security problems. Report privately
via GitHub Security Advisories ("Report a vulnerability" on the repository's
Security tab) or by contacting the maintainer (`ssk-wh`) through GitHub.

Include:
- affected version / commit;
- reproduction steps or proof of concept (do not include real secrets);
- impact assessment.

We aim to acknowledge within 72 hours and provide a fix or mitigation plan
after triage.

## Scope notes

- `gitc` shells out to the system `git` binary and sanitizes terminal output
  through `internal/sanitize`. Reports about command injection via repository
  content (file names, commit messages, diffs) are in scope.
- Remote features execute `ssh`/`git` on user-configured hosts; credential
  handling must never log or persist plaintext secrets.
