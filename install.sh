#!/bin/sh
# linkrr installer.
#
# Usage:
#   ./install.sh              install the latest binary (deb when possible)
#   ./install.sh v1.2.3       install a specific release
#   ./install.sh --repo       add the APT repository and install via apt
#   ./install.sh --uninstall  remove the installed binary and repo config
#
# Environment overrides:
#   LINKRR_REPO   GitHub repository as owner/name
#                 (default: fragoler/linkrr)
#   PREFIX        binary install prefix (default: /usr/local/bin,
#                 falls back to ~/.local/bin without write access)

set -eu

REPO="${LINKRR_REPO:-fragoler/linkrr}"
BASE="https://github.com/${REPO}"
# The APT repository lives on the gh-pages branch, served by GitHub Pages.
PAGES="https://${REPO%%/*}.github.io/${REPO##*/}"
PREFIX="${PREFIX:-}"
TAG="${1:-}"

log()  { printf '%s\n' "$*"; }
fail() { printf 'install.sh: %s\n' "$*" >&2; exit 1; }

# latest_tag resolves the newest release tag by following the
# /releases/latest redirect.
latest_tag() {
	curl -fsSLI -o /dev/null -w '%{url_effective}' "${BASE}/releases/latest" |
		sed 's|.*/tag/||'
}

# download_to <tag> <asset> <destination>
download_to() {
	curl -fsSL -o "$3" "${BASE}/releases/download/$1/$2"
}

detect_arch() {
	case "$(uname -m)" in
	x86_64 | amd64) echo "amd64" ;;
	aarch64 | arm64) echo "arm64" ;;
	*) fail "unsupported architecture: $(uname -m)" ;;
	esac
}

have() { command -v "$1" >/dev/null 2>&1; }

pick_prefix() {
	if [ -n "$PREFIX" ]; then
		echo "$PREFIX"
		return
	fi
	if [ -w /usr/local/bin ] 2>/dev/null || [ "$(id -u)" = "0" ]; then
		echo "/usr/local/bin"
	else
		echo "${HOME}/.local/bin"
	fi
}

sudo_run() {
	if [ "$(id -u)" = "0" ]; then
		sh -c "$*"
	elif have sudo; then
		sudo sh -c "$*"
	elif have doas; then
		doas sh -c "$*"
	else
		fail "need root privileges; install sudo or run as root"
	fi
}

# ---------------------------------------------------------------------------
# apt repository mode

setup_repo() {
	have apt-get || fail "--repo requires a Debian/Ubuntu-based system"
	have curl || fail "curl is required"

	arch=$(detect_arch)
	keyring="/etc/apt/keyrings/linkrr.gpg"

	# Signed repositories publish Release.gpg plus the armored public key
	# (linkrr.asc). Fall back to [trusted=yes] when they are absent.
	options="arch=${arch}"
	if curl -fsfSI "${PAGES}/dists/stable/Release.gpg" >/dev/null 2>&1; then
		log "Repository is signed; installing the public key..."
		sudo_run "mkdir -p /etc/apt/keyrings"
		tmp=$(mktemp)
		curl -fsSL "${PAGES}/linkrr.asc" >"$tmp"
		sudo_run "gpg --dearmor -o ${keyring} ${tmp}"
		rm -f "$tmp"
		options="${options} signed-by=${keyring}"
	else
		log "Repository is unsigned; using [trusted=yes]."
		options="${options} trusted=yes"
	fi

	echo "deb [${options}] ${PAGES} stable main" |
		sudo_run "tee /etc/apt/sources.list.d/linkrr.list >/dev/null"

	sudo_run "apt-get update"
	sudo_run "apt-get install -y linkrr"
	log "Installed linkrr via apt; future updates arrive with apt update."
}

uninstall() {
	if [ -f /etc/apt/sources.list.d/linkrr.list ]; then
		sudo_run "rm -f /etc/apt/sources.list.d/linkrr.list /etc/apt/keyrings/linkrr.gpg"
	fi
	if have apt-get && dpkg -s linkrr >/dev/null 2>&1; then
		sudo_run "apt-get remove -y linkrr"
	fi
	for p in /usr/local/bin/linkrr "${HOME}/.local/bin/linkrr"; do
		[ -f "$p" ] && rm -f "$p" && log "removed $p"
	done
	log "linkrr uninstalled (state in the config dir is kept)."
}

# ---------------------------------------------------------------------------
# direct binary install

install_binary() {
	have curl || fail "curl is required"

  if [ -n "$TAG" ]; then
    version="$TAG"
  else
    version="$(latest_tag)" || fail "could not resolve the latest release"
  fi
  ver="${version#v}"
  arch=$(detect_arch)
  
  # Debian/Ubuntu: install the deb from the release.
  if have dpkg; then
    tmp=$(mktemp -d)
    if download_to "$version" "linkrr_${ver}_${arch}.deb" "${tmp}/linkrr.deb" 2>/dev/null; then
      sudo_run "dpkg -i ${tmp}/linkrr.deb || apt-get install -f -y"
      rm -rf "$tmp"
      log "Installed linkrr deb ${version}. Verify with: linkrr -version"
      return
    fi
    rm -rf "$tmp"
  fi


	# Generic tarball fallback (any Linux distro, macOS).
	case "$(uname -s)" in
	Linux) os="linux" ;;
	Darwin) os="macOS" ;;
	*) fail "unsupported OS: $(uname -s); use the Windows zip from the releases page" ;;
	esac
	asset="linkrr_${version}_${os}_${arch}.tar.gz"
	tmp=$(mktemp -d)
	download_to "$version" "$asset" "${tmp}/linkrr.tar.gz" ||
		fail "release asset ${asset} not found"
	tar -xzf "${tmp}/linkrr.tar.gz" -C "$tmp"

	dest="$(pick_prefix)"
	mkdir -p "$dest"
	install -m 0755 "${tmp}/linkrr" "${dest}/linkrr"
	rm -rf "$tmp"
	log "Installed linkrr ${version} to ${dest}/linkrr"
	case ":${PATH}:" in
	*":${dest}:"*) ;;
	*) log "NOTE: ${dest} is not on your PATH." ;;
	esac
	log "Verify with: linkrr -version"
}

case "$TAG" in
--repo) setup_repo ;;
--uninstall) uninstall ;;
-h | --help)
	log "Usage: $0 [tag | --repo | --uninstall]"
	;;
*) install_binary ;;
esac
