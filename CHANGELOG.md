# Changelog

All notable changes to godio. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [0.7.0] - Unreleased

### Added

- **A real window** for recordings and settings, opened from the icon near the
  clock. It lists and searches the recordings, plays them with a view of who
  spoke when, renames, deletes and processes them again.
- **Model and effort**: choose Haiku, Sonnet or Opus (`claude.model`) and how
  hard it thinks (`claude.effort`), in the settings, for one recording, or with
  `godio extract --model --effort`.
- **Automatic cleanup** in the settings, off by default, with a preview.
  `sessions.max_size_gb` drops the oldest audio above a total size. The policy
  now also applies at startup and every 24 hours.
- **Starts with Windows by itself**, without a shortcut or a setting to find.
  Turning it off is remembered.
- An index of the recordings in SQLite (`godio.db`), rebuilt from the session
  folders when needed.
- The installers add Microsoft WebView2 when it is missing. `godio-setup.exe`
  accepts `/S` with `/NOSETUP` for an install without downloads.

### Changed

- The tray menu is down to the essentials; everything else is in the window,
  which replaces the settings page in the browser.
- The default model is `haiku`, which follows the latest version, instead of a
  pinned one. A model id you set yourself is kept.
- Installing or updating asks godio to save the recording in progress and quit,
  instead of ending it.
- Building from source needs Go 1.26 and Node.js.

### Fixed

- The blank space in the notification area after signing in to Windows: godio
  waits for the taskbar, registers its icon complete, and puts it back if it
  goes missing.
- A recording interrupted by a crash or a power cut is recovered at the next
  start.

## [0.6.0] - 2026-12-06

### Added

- **Meeting end detection**, the mirror of meeting start detection: when the
  application that held the microphone during a recording releases it for
  `meetings.end_delay` (10s), a notification offers to stop recording and
  write the notes. Toggled with `meetings.detect_end` or from the tray's
  Configuration menu. A recording started by hand with no call running is
  never prompted.
- **Settings page**: Configuration → Settings… in the tray, or
  `godio config ui`, opens a local settings page in the browser (vault,
  language, transcription, note style, automatic stop, meeting detection,
  retention, updates). It is served on 127.0.0.1 behind a random token, and
  saving reloads the tray.
- **Windows installer** (`godio-setup.exe`), attached to every release:
  per-user, no administrator prompt, with optional startup shortcut, `PATH`
  entry and `godio setup`. The uninstaller keeps the configuration and the
  recordings unless asked otherwise.
- **PowerShell install script** (`scripts/install.ps1`): downloads and
  verifies the release binaries, installs or upgrades them in place.
- **macOS/Linux install script** (`scripts/install.sh`): builds from source,
  installs whisper.cpp with Homebrew and downloads the models. Recording
  still requires Windows.

### Changed

- Each interactive notification now carries its own id, so a stale toast left
  in the action centre can no longer trigger another prompt's action.

## [0.5.0] - 2026-10-29

### Added

- Automatic meeting detection: offers to start recording when another
  application uses the microphone (`meetings.detect`).
- English interface, alongside French (`language = "auto" | "fr" | "en"`).

### Fixed

- Tray updates are stabilised and crashes are logged to `tray.log`.
- Child processes no longer flash console windows.

## [0.4.0] - 2026-10-13

### Added

- Self-updater: `godio update` and an update check in the tray.
- Note styles (`claude.style`: bullets, normal, detailed, eli5).
- Retention policy and `godio purge`.
- Automatic stop after a long silence on both tracks.
- New command-line interface.

## [0.3.0] - 2026-10-12

### Fixed

- Detect the installed whisper build instead of assuming the resolved one.

## [0.2.0] - 2026-10-09

### Added

- `godio setup`, progress reporting, notifications and per-track status dots.
- Faster transcription presets.

## [0.1.0] - 2026-10-08

- First release.

[0.6.0]: https://github.com/clementherve/godio/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/clementherve/godio/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/clementherve/godio/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/clementherve/godio/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/clementherve/godio/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/clementherve/godio/releases/tag/v0.1.0
