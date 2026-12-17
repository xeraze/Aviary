# Aviary

Plugin manager for **Phoenix**, the native Discord client.

Aviary adds plugins to Phoenix through a separate manager window. The client
itself is not modified. The interface is in English and can be switched to
Russian in the settings.

## Built-in Plugins

- **MessageLogger** — keeps deleted messages and edit history: author, text,
  channel, server, attachments, time. Filters by words, author, server, channel
  and date.
- **Cache Sync** — fills the log from Phoenix's local cache.
- **NoTrack** — blocks telemetry: `/science`, `/track`, `/metrics`.
- **FixImagesQuality** — loads full-size images without preview parameters.
- **SilentTyping** — does not send typing indicators.
- **NoReplyMention** — does not ping the author when replying.
- **DisableImageProxy** — uses direct CDN links instead of Discord's media proxy.
- **SuppressEmbeds** — links in outgoing messages are not unfurled.
- **NoEmbeds** — removes link previews from incoming messages.
- **BetterYoutubeEmbeds** — fixes YouTube embeds (youtube-nocookie → youtube.com).
- **NoReferrer** — does not send Referer to Discord.
- **AnonymiseFileNames** — random names for uploaded files, extension kept.
- **RelationshipNotifier** — notifies about friend requests and removed friends.

## Manager

- Turn built-in plugins on and off and change their options from one window;
  the client is not patched.
- **Custom plugins** — JavaScript plugins placed in `plugins\external\<id>\`
  (`plugin.json` + `plugin.js`). Press **Reload** in the External group after
  adding or editing a plugin.
- Message log screen with filters for MessageLogger.
- Tray icon, autostart, start minimized, notifications.
- English and Russian interface.
- **Updates** — checks GitHub Releases, shows the changelog and installs
  updates from inside the app.

## Installation

1. Download `Aviary-Setup-1.0.0.exe` from the
   [releases page](https://github.com/xeraze/Aviary/releases).
2. Run it. Aviary installs for the current user, administrator rights are not
   required.
3. Launch **Aviary** from the Start menu.

Requirements: Windows 10/11 x64 and Microsoft Edge WebView2 Runtime (included
with Windows 11 and most Windows 10 systems). If Phoenix is installed in a
non-standard location, point the installer to `DiscordDevelopment.exe`.

No Python, pip or extra downloads are needed.

## Uninstall

Open **Settings → Apps → Aviary → Uninstall**, or run `core\Uninstall.exe` in
the installation folder. The uninstaller asks whether to keep the message log,
settings and plugin data in `data\`. Silent uninstall (`/S`) keeps the data.

## License

Aviary is free software under the GNU General Public License v3.0 or later —
see [LICENSE](LICENSE). The name, logo and icon are covered by
[TRADEMARK.md](TRADEMARK.md). Security reports: [SECURITY.md](SECURITY.md).
Data handling: [PRIVACY.md](PRIVACY.md). Bundled components:
[THIRD_PARTY.md](THIRD_PARTY.md).
