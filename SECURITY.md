# Security Policy

## Supported Versions

Security fixes are provided for the latest release line and the active development branch of **Aelion Cloud** (`Aelion-Solutions/aelion-cloud`).

| Version | Supported |
| ------- | --------- |
| Latest stable release | :white_check_mark: |
| Latest release candidate (`rc`) / `devel` | :white_check_mark: |
| Older releases | :x: |

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues, discussions, or pull requests.**

Instead, please use GitHub's private vulnerability reporting:

1. Navigate to the **Security** tab of `Aelion-Solutions/aelion-cloud`.
2. Select **Advisories** -> **Report a vulnerability** (`https://github.com/Aelion-Solutions/aelion-cloud/security/advisories/new`).

Please include as much of the following information as possible to help us triage and reproduce the issue quickly:

- Affected component(s) (Panel backend, Daemon, Web UI, Updater, Installer scripts) and version/commit hash.
- Step-by-step reproduction instructions or proof of concept.
- Potential impact and affected privilege level (unauthenticated, viewer, operator, admin, daemon host).
- Any suggested mitigation or patch, if known.

## Response Timeline

- **Acknowledgment:** Within 48 hours of receipt.
- **Initial triage & severity assessment:** Within 5 business days.
- **Fix & coordinated disclosure:** Critical and high-severity issues are prioritized for immediate patching and advisory publication once a fix is available.

## Scope & Safe Harbor

We welcome good-faith security research against your own self-hosted test instances of Aelion Cloud. Please do not test against third-party deployments without explicit authorization from their owners.
