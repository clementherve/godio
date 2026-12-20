<div align="center">
  <h1>Godio 🎤</h1>
  <p>The ears of your second brain. Whisper + Claude Code + Godio = ✨</p>
  <p>
    <a href="https://github.com/clementherve/godio/actions/workflows/ci.yml">
      <img src="https://github.com/clementherve/godio/actions/workflows/ci.yml/badge.svg" alt="CI">
    </a>
    <a href="https://opensource.org/license/gpl-3.0">
      <img src="https://img.shields.io/badge/License-GNU-yellow.svg" alt="CI">
    </a>
  </p>
</div>

## About

Record reunions and transcribe them using Whisper then interpret them using claude code before saving them into Obsidian.

```
micro           ──► me.wav   ──┐
                               ├──► transcription ──► Claude ──► daily note
system          ──► them.wav ──┘
```

## Requirements

- Windows 10 1703 or more recent (event-driven WASAPI loopback requires it)
- [Claude Code](https://claude.com/claude-code) in the `PATH`
- Obsidian Vault
- To build from source: Go 1.26+, Node.js 22+ and a C compiler for Malgo (cgo)

## Installation

### Windows installer

Download `godio-setup.exe` from the latest
[release](https://github.com/clementherve/godio/releases) and run it. It
installs for your account only, into `%LOCALAPPDATA%\Programs\godio`, with no
administrator prompt, and can also start godio with Windows, add it to your
`PATH` and download whisper.cpp and the models (`godio setup`). Uninstall it
from **Settings → Apps**; your configuration and recordings are kept unless you
ask otherwise.

### PowerShell

```powershell
irm https://raw.githubusercontent.com/clementherve/godio/main/scripts/install.ps1 | iex
```

Same location as the installer, binaries checked against `SHA256SUMS.txt`.
Run it again to upgrade. To pass options:

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/clementherve/godio/main/scripts/install.ps1))) -NoSetup -NoStartup
```

`-Version v1.2.3`, `-InstallDir`, `-NoPath`, `-NoStartup`, `-NoSetup`, `-NoLaunch`.

### By hand

Download `godio-windows-amd64.zip`, unzip it somewhere you can write to, then:

```powershell
.\godio.exe setup
.\godio.exe doctor
```

### macOS and Linux

```bash
curl -fsSL https://raw.githubusercontent.com/clementherve/godio/main/scripts/install.sh | sh
```

This builds godio from source (it needs git, Go, a C compiler and, on macOS,
Node.js; on Linux only the command line is built), installs
whisper.cpp with Homebrew when available, and downloads the models.
**Recording does not work there yet**: system-audio capture relies on WASAPI
loopback, and meeting detection and notifications are Windows-only.
`--help` lists the options.

## The window

Click the icon near the clock to open it.

**Recordings** lists every meeting, searches their titles, notes and
transcripts, and shows who spoke when. From there you can play a recording (one
side or both), rename or delete it, and write its notes again with another
model, effort or style. Rewriting the notes leaves your Obsidian note alone;
**Add to note** appends them to it.

**Settings** holds everything below, the audio devices, the automatic cleanup
and starting with Windows. `godio config ui` opens it too. Every setting except
starting with Windows is also a key of `config.toml`.

The window needs Microsoft WebView2, which Windows 11 includes and the
installers add when it is missing. Without it godio still records.

## Starting with Windows

godio starts when you sign in, in the notification area and without a window.
It turns this on by itself the first time it runs and tells you so; turn it off
in the settings or in **Windows Settings → Apps → Startup**. It stays off after
an update.

If the icon is missing or blank, `%LOCALAPPDATA%\godio\tray.log` says what
happened at startup.

## Two binaries

| Binary               | Role                                                         |
| -------------------- | ------------------------------------------------------------ |
| **`godio-tray.exe`** | the application: the icon and its window                     |
| `godio.exe`          | the command line: `setup`, `doctor`, `record`, `transcribe`… |

`godio-tray.exe` is built into the Windows GUI subsystem: it never opens a
console window, and it **survives the terminal it was launched from being
closed**. That is the one to pin.

`godio.exe` stays a console application so that its commands can print
something.

## Updating

```powershell
.\godio.exe update --check   # is there a newer release?
.\godio.exe update           # download it, verify it, install it
```

## The tray icon

Two dots, stacked to the right of the microphone:

| Dot        | Meaning         |
| ---------- | --------------- |
| **top**    | you             |
| **bottom** | the other party |

| Colour    | State                                      |
| --------- | ------------------------------------------ |
| grey      | idle, not recording                        |
| **green** | this source made some sound recently       |
| **red**   | this source is silent                      |
| orange    | processing (the percentage is in the menu) |
| red cross | error (the details are in the menu)        |

## Automatic stop

A meeting ends, everyone hangs up, and nobody clicks stop. godio watches for
that: once **both** tracks have been silent for five minutes, it stops the
recording itself and runs the pipeline.

```toml
[audio]
auto_stop         = "5m0s"   # silence on both sides before stopping ("0s" = never)
auto_stop_warning = "30s"    # notice given before that ("0s" = none)
```

`godio doctor` prints the current setting, and `godio record` shows the
countdown inline next to the VU meters.

## Meeting detection

godio can notice a call starting and ending by watching which applications
hold the microphone (Teams, Zoom, Meet in a browser… anything Windows lists in
its microphone privacy settings). Both halves only **ask**, through a
notification with two buttons; neither records nor stops anything on a guess.

| Setting               | Default | What it does                                                          |
| --------------------- | ------- | --------------------------------------------------------------------- |
| `meetings.detect`     | `false` | offer to start once another app has held the mic for `delay`          |
| `meetings.delay`      | `"3s"`  |                                                                       |
| `meetings.detect_end` | `false` | offer to stop once that app has released the mic for `end_delay`      |
| `meetings.end_delay`  | `"10s"` | longer than `delay`: a call that drops and reconnects is one meeting |

```toml
[meetings]
detect     = true
delay      = "3s"
detect_end = true
end_delay  = "10s"
```

End detection only applies to a recording during which another application
was heard on the microphone: a recording started by hand for a meeting in a
room is never prompted. Both are toggled in the settings, and the silence-based automatic stop above still applies if nobody answers.

## Language

The interface speaks French and English. By default it follows the language you
set Windows to; `godio doctor` prints which it resolved to.

```toml
language = "auto"   # auto | fr | en
```

**The notes are not affected by this.** They follow `whisper.language` — the
language the meeting was actually held in — because the vault, the names and
the jargon in it are that language whatever the menus say. A French meeting
read on an English interface still produces French notes.

Changing it in the settings applies at once.

## Model and effort

```toml
[claude]
model   = "haiku"   # haiku | sonnet | opus, or a full model id
effort  = ""        # "" = the model's default | low | medium | high | xhigh | max
timeout = "5m"
```

`haiku`, `sonnet` and `opus` follow the latest version of each. More effort
gives more thorough notes, but slower and more expensive ones: raise `timeout`
with it. For one run: `godio extract --model opus --effort high`.

## Note style

The transcript is verbatim; the _notes_ are what Claude writes from it, and how
much they say is a setting:

```toml
[claude]
style = "normal"   # bullets | normal | detailed | eli5
```

| Style      | What you get                                                                 |
| ---------- | ---------------------------------------------------------------------------- |
| `bullets`  | one line per point, and nothing that does not fit on one                     |
| `normal`   | **default**. a one-sentence summary and 3 to 7 factual points                |
| `detailed` | 8 to 15 points with sub-points: the figures, the reasons, the open questions |
| `eli5`     | written for someone outside the subject; every acronym explained once        |

Pick it in the settings, or per run:

```powershell
.\godio.exe extract --style eli5              # the last meeting, re-read
.\godio.exe extract --day 2026-10-12 --style detailed
.\godio.exe extract --day hier --style bullets
```

## Transcription speed

Two settings in `config.toml`:

```toml
[whisper]
backend = "auto"    # auto | cuda | cpu
preset  = "fast"    # fast | balanced | accurate
threads = 0         # 0 = one per physical core
```

**`preset`** controls decoding. whisper.cpp defaults to a beam search of width
5, which costs several times what greedy decoding does:

| Preset     | Decoding    |                                 |
| ---------- | ----------- | ------------------------------- |
| `fast`     | `-bs 1 -nf` | **default** (roughly 2x faster) |
| `balanced` | `-bs 2`     |                                 |
| `accurate` | `-bs 5`     | whisper.cpp's own default       |

`fast` is the default because Claude rewrites the transcript afterwards: most
of greedy decoding's extra errors never reach the notes. If you find a decision
or an action going missing, move to `balanced`.

**`threads`** is one thread per **physical core**, not per logical one.
whisper.cpp's compute kernels already saturate each core's SIMD units;
hyperthreads add contention without adding throughput.

The model follows the backend: `setup` installs the full model for the GPU, and
its quantised `q5_0` version (three times smaller, markedly faster) for the
CPU, where memory bandwidth is the limiting factor.

## Command line

```powershell
.\godio.exe devices              # list the audio devices
.\godio.exe doctor               # check the configuration, the GPU, the preset
.\godio.exe setup [--dry-run]    # install the dependencies
.\godio.exe update [--check]     # update godio itself
.\godio.exe record -s 30         # record for 30 s, with VU meters
.\godio.exe transcribe           # transcribe the latest session
.\godio.exe extract [--style S]  # regenerate the notes through Claude
.\godio.exe purge [--dry-run]    # apply the retention policy
.\godio.exe write                # append to the daily note
.\godio.exe process              # all three in one go
.\godio.exe config [edit|ui]     # show, edit or open the settings
```

With no argument these commands act on the most recent session; a session path
can be passed explicitly, or `--day` to replay a whole day. `godio --help`
lists the commands and `godio <command> --help` details one of them.

## Files

| Path                                    | Contents                                |
| --------------------------------------- | --------------------------------------- |
| `%APPDATA%\godio\config.toml`           | configuration                           |
| `%LOCALAPPDATA%\godio\sessions\<date>\` | one session                             |
| └ `me.wav`, `them.wav`                  | the two tracks, 16 kHz mono             |
| └ `me.json`, `them.json`                | whisper.cpp's raw output                |
| └ `transcript.txt`                      | the merged, speaker-labelled transcript |
| └ `notes.md`                            | the notes produced by Claude            |
| └ `session.json`                        | timestamp, devices, per-track offsets   |
| `%LOCALAPPDATA%\godio\godio.db`         | index of the sessions, rebuilt if lost  |
| `%LOCALAPPDATA%\godio\tray.log`         | what the application did                |

### Retention

Recordings are kept forever by default. Three settings change that, and they are
separate because the costs are:

```toml
[sessions]
keep_audio_days = 0   # drop me.wav / them.wav after N days (0 = never)
keep_days       = 0   # delete the whole session folder after N days (0 = never)
max_size_gb     = 0   # drop the oldest audio above this total size (0 = no limit)
```

The WAV pair is about **115 MB per hour**; the transcript and the notes are a
few kilobytes.

The policy is applied at startup, every 24 hours and after each meeting, never
during one. A recording without notes is never deleted. The settings show what
would go before you save. By hand:

```powershell
.\godio.exe purge --dry-run                     # what the config would delete
.\godio.exe purge --keep-audio-days 7 --dry-run # try a policy without saving it
.\godio.exe purge                               # apply it
```

## Development

```bash
go test ./...                 # the pure logic is testable off Windows
go run ./scripts/genicons     # regenerate the icons

cd cmd/godio-tray
wails3 generate bindings -ts -d frontend/bindings   # after changing internal/gui
cd frontend && npm ci && npm run build              # the window's page
cd ../../..
go build -tags production -ldflags "-H windowsgui" ./cmd/godio-tray
go run ./scripts/checkpe godio.exe console godio-tray.exe gui
```
