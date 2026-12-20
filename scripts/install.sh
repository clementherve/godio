#!/bin/sh
# Installs godio on macOS or Linux, for the current user.
#
#   curl -fsSL https://raw.githubusercontent.com/clementherve/godio/main/scripts/install.sh | sh
#   curl -fsSL .../install.sh | sh -s -- --version v1.4.0 --no-models
#
# Releases only carry Windows binaries, so godio is built from source here: it
# needs git, Go (see go.mod for the version) and a C compiler, because audio
# capture goes through miniaudio via cgo. On macOS the window also needs Node.
# On Linux only the command line is built.
#
# What works away from Windows is limited, and this script says so at the end:
# system-audio (loopback) capture, meeting detection and notifications are
# Windows features. The rest of the command line builds and runs, and so
# does the window on macOS.
#
# whisper.cpp comes from Homebrew where it is available, because `godio setup`
# downloads Windows builds. The models are fetched straight from Hugging Face.

set -eu

REPO="${GODIO_REPO:-https://github.com/clementherve/godio.git}"
HF="https://huggingface.co"
MODEL="ggml-large-v3-turbo.bin"
VAD="ggml-silero-v5.1.2.bin"

VERSION="main"
PREFIX="${XDG_DATA_HOME:-$HOME/.local/share}/godio"
BIN_DIR="$HOME/.local/bin"
MODELS=1
WHISPER=1

usage() {
	cat <<EOF
Usage: install.sh [options]

  --version REF   git tag or branch to build (default: main)
  --prefix DIR    where godio and its models live (default: $PREFIX)
  --bin-dir DIR   where the godio commands go (default: $BIN_DIR)
  --no-whisper    do not install whisper.cpp
  --no-models     do not download the models (about 1.6 GB)
  -h, --help      show this help
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
	--version) VERSION="$2"; shift 2 ;;
	--prefix) PREFIX="$2"; shift 2 ;;
	--bin-dir) BIN_DIR="$2"; shift 2 ;;
	--no-whisper) WHISPER=0; shift ;;
	--no-models) MODELS=0; shift ;;
	-h | --help) usage; exit 0 ;;
	*) echo "unknown option: $1" >&2; usage >&2; exit 2 ;;
	esac
done

step() { printf '\033[36m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[33mwarning:\033[0m %s\n' "$*" >&2; }
die() { printf '\033[31merror:\033[0m %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

case "$(uname -s)" in
Darwin | Linux) ;;
*) die "install.sh is for macOS and Linux; on Windows use scripts/install.ps1 or the installer." ;;
esac

# --- Prerequisites -------------------------------------------------------------

have git || die "git is required"
have go || die "Go is required to build godio: https://go.dev/dl/"
window=0
if [ "$(uname -s)" = Darwin ]; then
	have npm || die "Node.js is required to build the window: https://nodejs.org/ or brew install node"
	window=1
fi
have cc || have gcc || have clang || die "a C compiler is required (Xcode command line tools, or gcc)"
if have curl; then
	fetch() { curl -fL --progress-bar -o "$2" "$1"; }
elif have wget; then
	fetch() { wget -q --show-progress -O "$2" "$1"; }
else
	die "curl or wget is required"
fi

# --- Build ---------------------------------------------------------------------

src="$(mktemp -d "${TMPDIR:-/tmp}/godio-src.XXXXXX")"
trap 'rm -rf "$src"' EXIT INT TERM

step "Fetching godio $VERSION"
git clone --quiet --depth 1 --branch "$VERSION" "$REPO" "$src"

need="$(sed -n 's/^go \([0-9.]*\).*/\1/p' "$src/go.mod")"
have_go="$(go env GOVERSION | sed 's/^go//')"
# sort -V puts the older version first; if that is not the one required, the
# toolchain is too old (Go may still fetch a newer one itself via GOTOOLCHAIN).
if [ "$(printf '%s\n%s\n' "$need" "$have_go" | sort -V | head -n1)" != "$need" ]; then
	warn "Go $have_go is older than the $need godio needs; the build may download a newer toolchain"
fi

step "Building"
version="$(git -C "$src" describe --tags --always 2>/dev/null || echo dev)"
mkdir -p "$PREFIX"
(
	cd "$src"
	CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$PREFIX/godio" ./cmd/godio
	if [ "$window" = 1 ]; then
		(cd cmd/godio-tray/frontend && npm ci --silent && npm run --silent build)
		CGO_ENABLED=1 go build -tags production -trimpath -ldflags "-s -w -X main.version=$version" -o "$PREFIX/godio-tray" ./cmd/godio-tray
	fi
)

# Wrappers rather than symlinks: godio finds whisper and the models next to its
# own executable, and on macOS a process started through a symlink sees the
# symlink's directory as its own.
step "Installing the commands into $BIN_DIR"
mkdir -p "$BIN_DIR"
for name in godio godio-tray; do
	[ -x "$PREFIX/$name" ] || continue
	printf '#!/bin/sh\nexec "%s/%s" "$@"\n' "$PREFIX" "$name" >"$BIN_DIR/$name"
	chmod +x "$BIN_DIR/$name"
done

# --- whisper.cpp ---------------------------------------------------------------

if [ "$WHISPER" = 1 ]; then
	if ! have whisper-cli; then
		if have brew; then
			step "Installing whisper.cpp with Homebrew"
			brew install whisper-cpp
		else
			warn "whisper-cli not found and Homebrew is not available."
			warn "Build whisper.cpp (https://github.com/ggml-org/whisper.cpp), then link whisper-cli into $PREFIX/whisper/"
		fi
	fi
	if have whisper-cli; then
		mkdir -p "$PREFIX/whisper"
		ln -sf "$(command -v whisper-cli)" "$PREFIX/whisper/whisper-cli"
		step "whisper-cli: $(command -v whisper-cli)"
	fi
fi

# --- Models --------------------------------------------------------------------

if [ "$MODELS" = 1 ]; then
	mkdir -p "$PREFIX/models"
	for spec in "ggerganov/whisper.cpp:$MODEL" "ggml-org/whisper-vad:$VAD"; do
		repo="${spec%%:*}"
		file="${spec#*:}"
		if [ -s "$PREFIX/models/$file" ]; then
			step "$file already present"
			continue
		fi
		step "Downloading $file"
		fetch "$HF/$repo/resolve/main/$file" "$PREFIX/models/$file.part"
		mv "$PREFIX/models/$file.part" "$PREFIX/models/$file"
	done
fi

# --- Done ----------------------------------------------------------------------

echo
printf '\033[32mgodio %s is installed in %s\033[0m\n' "$version" "$PREFIX"
case ":$PATH:" in
*":$BIN_DIR:"*) ;;
*) warn "$BIN_DIR is not in your PATH; add it to your shell profile" ;;
esac
if [ "$window" = 1 ]; then configure="godio config ui   "; else configure="godio config edit "; fi
cat <<EOF

Next:
  $configure choose the Obsidian vault and the rest
  godio doctor       check the setup

Away from Windows, godio cannot capture system audio (loopback is a WASAPI
feature), so recording does not work yet; meeting detection and notifications
are Windows-only too. The rest (transcribe, extract, write, and the window on
macOS) works, but is mainly tested on Windows.
EOF
