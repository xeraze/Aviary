# Security policy

## Supported versions

| Version | Supported |
| --- | --- |
| 1.0.x | Yes |
| Older | No |

Only builds published on the official
[releases page](https://github.com/xeraze/Aviary/releases) are supported.

## Reporting a vulnerability

Report vulnerabilities privately through GitHub Security Advisories:

<https://github.com/xeraze/Aviary/security/advisories/new>

Please do not open a public issue for a vulnerability until a fix or
mitigation has been released. Include the affected version, Windows version,
steps to reproduce and, if possible, a proof of concept. You can expect an
initial reply within a few days and an update when the report is confirmed or
closed. Credit is given in the release notes unless you prefer to stay
anonymous.

## Scope

In scope:

- the Aviary manager and the core agent;
- the installer, uninstaller and autostart entries;
- the update check and installer download path;
- certificate handling and local data storage;
- plugin loading and isolation.

Out of scope:

- vulnerabilities in Phoenix, Discord, Windows, WebView2 or third-party
  plugins that Aviary merely bundles or loads;
- warnings shown by Windows SmartScreen or antivirus products;
- issues that require an attacker to already have full control of the machine
  or the user's Windows account;
- social engineering and reports without a reproducible security impact.

Third-party plugins run with the same rights as the agent. Install only code
you trust. A malicious plugin is not a vulnerability in Aviary itself.
