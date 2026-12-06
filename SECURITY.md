# Security policy

## Reporting a vulnerability

Please **do not open a public issue** for security problems.

Report vulnerabilities privately through GitHub's "Report a vulnerability" button (Security → Advisories) on this repository. Include:

* the affected version (`plenum version`) and configuration (database, OIDC, reverse proxy);
* steps to reproduce, or a proof of concept;
* the impact you believe it has.

We aim to acknowledge reports within 3 working days and to ship a fix or mitigation for high-severity issues within 30 days. We credit reporters who wish to be credited.

## Supported versions

Security fixes are made on the latest minor release.

## Hardening and design

[docs/SECURITY.md](docs/SECURITY.md) describes the security controls: sandboxing, authentication, RBAC, privacy and GDPR. If you run a Plenum server, work through its [operator hardening checklist](docs/SECURITY.md#operator-hardening-checklist); [docs/INSTALLATION.md](docs/INSTALLATION.md) covers the installation. [docs/THREATMODEL.md](docs/THREATMODEL.md) describes the threat model.
