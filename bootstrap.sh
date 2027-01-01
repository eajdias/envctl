#!/usr/bin/env bash
# bootstrap.sh - Universal bootstrap installer for envctl on Linux
# Usage:
#   curl -fsSL .../bootstrap.sh | bash                    # install + read-only doctor --diff (+ UI on desktop)
#   curl -fsSL .../bootstrap.sh | bash -s -- run all      # explicit provisioning (opt-in)
#   curl -fsSL .../bootstrap.sh | bash -s -- run shell
#   curl -fsSL .../bootstrap.sh | bash -s -- doctor --ui
#   curl -fsSL .../bootstrap.sh | bash -s -- --no-ui      # keep plain terminal on desktops
#
# Day-0 default is READ-ONLY: only envctl itself is installed; the audit
# snapshot is saved under ~/.envctl/audits/ for `envctl doctor --last`.
#
# CONTRACT (mirrored in bootstrap.ps1 — keep both in sync):
#   REPO=eajdias/envctl · VERSION from ${ENVCTL_VERSION:-latest} · asset name
#   envctl-<os>-<arch>.tar.gz (linux) / envctl-windows-<arch>.zip (windows)
#   from .goreleaser.yml · download ladder: local binary → gh release download →
#   direct HTTPS (+GITHUB_TOKEN) → go build from source · then ensure ~/.local/bin
#   on PATH and exec.

set -euo pipefail

REPO="eajdias/envctl"
VERSION="${ENVCTL_VERSION:-latest}"
INSTALL_DIR="${HOME}/.local/bin"
BINARY_NAME="envctl"
TARGET_PATH="${INSTALL_DIR}/${BINARY_NAME}"

# UI bootstrap-only flags: --no-ui keeps the plain terminal experience,
# --ui / --ui-no-open force the console on (and are forwarded to envctl).
UI_MODE="auto"
CMD_ARGS=()
UI_ARGS=()
for arg in "$@"; do
	case "$arg" in
	--no-ui)
		UI_MODE="off"
		UI_ARGS=()
		;;
	--ui)
		UI_MODE="on"
		UI_ARGS=(--ui)
		;;
	--ui-no-open)
		UI_MODE="on"
		UI_ARGS=(--ui-no-open)
		;;
	*) CMD_ARGS+=("$arg") ;;
	esac
done

is_interactive_gui() {
	if [ -n "${CI:-}" ] || [ -n "${GITHUB_ACTIONS:-}" ]; then return 1; fi
	if [ -n "${SSH_CONNECTION:-}" ] || [ -n "${SSH_TTY:-}" ]; then return 1; fi
	if [ ! -t 0 ] || [ ! -t 1 ]; then return 1; fi
	if [ -z "${DISPLAY:-}" ] && [ -z "${WAYLAND_DISPLAY:-}" ]; then return 1; fi
	return 0
}

if [ "$UI_MODE" = "auto" ] && is_interactive_gui; then
	UI_MODE="on"
fi

if [ "${#CMD_ARGS[@]}" -eq 0 ]; then
	FINAL_ARGS=(doctor --diff)
else
	FINAL_ARGS=("${CMD_ARGS[@]}")
	if [ "${CMD_ARGS[0]}" = "doctor" ]; then
		has_diff=0
		for a in "${CMD_ARGS[@]}"; do
			[ "$a" = "--diff" ] && has_diff=1
		done
		if [ "$has_diff" -eq 0 ]; then
			FINAL_ARGS+=(--diff)
		fi
	fi
fi
# UI flags only apply to the commands that expose the web console.
case "${FINAL_ARGS[0]}" in
doctor | run)
	if [ "${#UI_ARGS[@]}" -gt 0 ]; then
		FINAL_ARGS+=("${UI_ARGS[@]}")
	elif [ "$UI_MODE" = "on" ]; then
		FINAL_ARGS+=(--ui)
	fi
	;;
esac

if [ "${ENVCTL_BOOTSTRAP_PRINT_ARGS:-0}" = "1" ]; then
	printf '%s\n' "${FINAL_ARGS[*]}"
	exit 0
fi

echo "================================================================"
echo "  🚀 envctl: Universal Environment Provisioner Bootstrap (Linux)"
echo "================================================================"

# 1. Architecture and OS detection
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "${ARCH}" in
x86_64) ARCH="amd64" ;;
aarch64 | arm64) ARCH="arm64" ;;
*)
	echo "[-] Unsupported architecture: ${ARCH}" >&2
	exit 1
	;;
esac

if [ "${OS}" != "linux" ]; then
	echo "[-] Unsupported operating system: ${OS}. Use bootstrap.ps1 on Windows." >&2
	exit 1
fi

# 2. Check local binary in current directory
if [ -f "./envctl" ] && [ "${FORCE:-0}" -ne 1 ]; then
	echo "[+] Using local envctl binary found in current directory"
	TARGET_PATH="./envctl"
else
	mkdir -p "${INSTALL_DIR}"

	# 3. Download Release archive
	TMP_DIR="$(mktemp -d)"
	trap 'rm -rf "${TMP_DIR}"' EXIT

	DOWNLOADED=0

	# 3.1. Try GitHub CLI first (supports private repos seamlessly)
	if command -v gh >/dev/null 2>&1; then
		echo "[*] Downloading envctl via GitHub CLI..."
		TAG_ARGS=()
		if [ "${VERSION}" != "latest" ]; then
			TAG_ARGS=("${VERSION}")
		fi
		if gh release download ${TAG_ARGS[@]+"${TAG_ARGS[@]}"} --repo "${REPO}" --pattern "envctl-${OS}-${ARCH}.tar.gz" --dir "${TMP_DIR}" --clobber 2>/dev/null; then
			if [ -f "${TMP_DIR}/envctl-${OS}-${ARCH}.tar.gz" ]; then
				tar -xzf "${TMP_DIR}/envctl-${OS}-${ARCH}.tar.gz" -C "${TMP_DIR}"
				cp "${TMP_DIR}/envctl" "${TARGET_PATH}"
				chmod +x "${TARGET_PATH}"
				echo "[+] Successfully installed envctl to ${TARGET_PATH}"
				DOWNLOADED=1
			fi
		fi
	fi

	# 3.2. Try Direct curl download
	if [ "${DOWNLOADED}" -eq 0 ]; then
		if [ "${VERSION}" = "latest" ]; then
			DOWNLOAD_URL="https://github.com/${REPO}/releases/latest/download/envctl-${OS}-${ARCH}.tar.gz"
		else
			DOWNLOAD_URL="https://github.com/${REPO}/releases/download/${VERSION}/envctl-${OS}-${ARCH}.tar.gz"
		fi

		AUTH_HEADER=()
		if [ -n "${GITHUB_TOKEN:-}" ]; then
			AUTH_HEADER=(-H "Authorization: token ${GITHUB_TOKEN}")
		fi

		echo "[*] Downloading envctl (${VERSION}) for ${OS}-${ARCH}..."
		if curl -fsSL ${AUTH_HEADER[@]+"${AUTH_HEADER[@]}"} "${DOWNLOAD_URL}" -o "${TMP_DIR}/envctl.tar.gz" 2>/dev/null; then
			tar -xzf "${TMP_DIR}/envctl.tar.gz" -C "${TMP_DIR}"
			cp "${TMP_DIR}/envctl" "${TARGET_PATH}"
			chmod +x "${TARGET_PATH}"
			echo "[+] Successfully installed envctl to ${TARGET_PATH}"
			DOWNLOADED=1
		fi
	fi

	# 3.3. Fallback: Build from source if Go is present
	if [ "${DOWNLOADED}" -eq 0 ]; then
		echo "[!] Pre-built binary download failed. Checking for Go toolchain..."
		if command -v go >/dev/null 2>&1; then
			echo "[*] Building envctl from source via Go..."
			git clone --depth 1 "https://github.com/${REPO}.git" "${TMP_DIR}/source"
			(cd "${TMP_DIR}/source" && go build -ldflags "-s -w" -o "${TARGET_PATH}" ./cmd/envctl)
			chmod +x "${TARGET_PATH}"
			echo "[+] Successfully built and installed envctl to ${TARGET_PATH}"
		else
			echo "[-] Failed to download binary and Go is not installed. Please authenticate gh CLI or verify release." >&2
			exit 1
		fi
	fi
fi

# 4. Ensure ~/.local/bin in PATH
case ":${PATH}:" in
*:"${INSTALL_DIR}":*) ;;
*) export PATH="${INSTALL_DIR}:${PATH}" ;;
esac

# 5. Execute envctl (doctor --diff by default; UI auto-enabled on GUI desktops)
echo "[*] Executing: ${TARGET_PATH} ${FINAL_ARGS[*]}"
"${TARGET_PATH}" "${FINAL_ARGS[@]}"
