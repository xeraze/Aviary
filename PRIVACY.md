# Privacy

Aviary runs locally on your computer and does not operate any servers. It
does not collect telemetry, analytics or usage statistics, and it does not
ask for an account or a login.

## Data stored on your computer

Everything Aviary keeps is stored in the `data\` folder inside the
installation directory:

- settings and plugin configuration;
- the message log (SQLite database): cached and observed messages, edits and
  deletions, including author, channel, server, attachments and timestamps;
- local cache files and logs;
- the local certificate authority and its key, created on your machine.

This data is not uploaded by Aviary. It stays on your computer until you
delete it in the uninstaller or remove the `data\` folder yourself. The message
log can contain personal and sensitive information, so treat it accordingly.

## Network access

Aviary connects to the internet in two cases:

- to check for updates and download the official installer from GitHub
  (`github.com` and `api.github.com`);
- to pass Phoenix's own traffic through to Discord as the client normally
  does.

Aviary itself sends no data to the author or to third parties.

## Third-party plugins

External plugins are supplied by third parties and run with the same rights as
Aviary. They may read local data, make network requests or store additional
information. This policy does not cover what a third-party plugin does.
Install only plugins whose code you trust.

## Contact

Security-related reports: see `SECURITY.md`.
