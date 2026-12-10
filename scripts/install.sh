#!/bin/sh
# Installs lds from the latest GitHub release of procrastivity/lds, or
# from the release named by LDS_VERSION. The release workflow publishes
# this file as lds-install.sh. Environment: LDS_VERSION,
# LDS_INSTALL_DIR, LDS_BASE_URL.
# Everything runs inside main, called on the last line, so a truncated
# `curl | sh` download runs nothing.
set -eu

die() {
	printf '%s\n' "lds: $*" >&2
	exit 1
}

main() {
	if [ -z "${LDS_INSTALL_DIR:-}" ]; then
		[ -n "${HOME:-}" ] || die 'HOME is not set; set LDS_INSTALL_DIR explicitly'
		LDS_INSTALL_DIR=$HOME/.local/bin
	fi
	LDS_VERSION=${LDS_VERSION:-}
	LDS_BASE_URL=${LDS_BASE_URL:-https://github.com/procrastivity/lds}

	while [ "${LDS_BASE_URL%/}" != "$LDS_BASE_URL" ]; do
		LDS_BASE_URL=${LDS_BASE_URL%/}
	done
	[ -n "$LDS_BASE_URL" ] || die 'LDS_BASE_URL must not be empty'

	if [ -n "$LDS_VERSION" ]; then
		case "$LDS_VERSION" in
		*/*) die "LDS_VERSION must be a release tag like v1.2.3, not a path: $LDS_VERSION" ;;
		esac
		printf '%s\n' "$LDS_VERSION" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' ||
			die "LDS_VERSION must be a release tag like v1.2.3: $LDS_VERSION"
	fi

	os=$(uname -s)
	arch=$(uname -m)
	case "$os:$arch" in
	Linux:x86_64 | Linux:amd64) platform=linux-amd64 ;;
	Darwin:arm64) platform=darwin-arm64 ;;
	MINGW*:* | MSYS*:* | CYGWIN*:* | Windows_NT:*)
		die 'Windows is not supported by this installer. It does not publish a Windows .exe; if you have a compatible .exe from another source, put it in a directory on PATH.'
		;;
	Linux:*) die "unsupported Linux architecture: $arch (supported: amd64)" ;;
	Darwin:*) die "unsupported macOS architecture: $arch (supported: arm64)" ;;
	*) die "unsupported platform: $os/$arch (supported: Linux amd64 and macOS arm64)" ;;
	esac
	asset=lds-$platform

	command -v curl >/dev/null 2>&1 || die 'curl is required'
	if command -v sha256sum >/dev/null 2>&1; then
		checksum_tool=sha256sum
	elif command -v shasum >/dev/null 2>&1; then
		checksum_tool=shasum
	else
		die 'sha256sum or shasum is required to verify the download'
	fi

	if [ -n "$LDS_VERSION" ]; then
		download_url=$LDS_BASE_URL/releases/download/$LDS_VERSION
	else
		download_url=$LDS_BASE_URL/releases/latest/download
	fi

	if ! tmp=$(mktemp -d "${TMPDIR:-/tmp}/lds-install.XXXXXX"); then
		die 'could not create a temporary directory'
	fi
	install_tmp=
	cleanup() {
		rm -rf "$tmp"
		if [ -n "$install_tmp" ]; then
			rm -f "$install_tmp"
		fi
	}
	trap cleanup 0
	trap 'exit 1' HUP INT TERM

	printf 'Downloading %s...\n' "$asset"
	curl -fsSL "$download_url/$asset" -o "$tmp/$asset" || die "download failed for $asset"
	curl -fsSL "$download_url/SHA256SUMS" -o "$tmp/SHA256SUMS" || die 'download failed for SHA256SUMS'

	status=0
	checksum=$(grep "  ${asset}\$" "$tmp/SHA256SUMS") || status=$?
	[ "$status" -lt 2 ] || die "could not search SHA256SUMS (grep exit $status)"
	[ -n "$checksum" ] || die "SHA256SUMS has no entry for $asset"
	if [ "$checksum_tool" = sha256sum ]; then
		if ! printf '%s\n' "$checksum" | (cd "$tmp" && sha256sum -c -); then
			die "checksum verification failed for $asset"
		fi
	else
		if ! printf '%s\n' "$checksum" | (cd "$tmp" && shasum -a 256 -c -); then
			die "checksum verification failed for $asset"
		fi
	fi

	install_dir=$LDS_INSTALL_DIR
	case "$install_dir" in
	/*) ;;
	*) install_dir=./$install_dir ;;
	esac
	mkdir -p "$install_dir" || die "could not create install directory: $LDS_INSTALL_DIR"
	install_dir=$(cd "$install_dir" && pwd) || die "could not enter install directory: $LDS_INSTALL_DIR"
	destination=$install_dir/lds
	[ ! -d "$destination" ] || die "install destination is a directory: $destination"

	# Stage the file beside its destination, then move it into place.
	if ! install_tmp=$(mktemp "$install_dir/.lds.XXXXXX"); then
		die "could not create a temporary file in $install_dir"
	fi
	cp "$tmp/$asset" "$install_tmp" || die 'could not copy the verified binary'
	chmod 755 "$install_tmp" || die 'could not make the installed binary executable'
	mv -f "$install_tmp" "$destination" || die "could not install to $destination"
	install_tmp=

	printf 'Installed %s to %s\n' lds "$destination"
	# Capture first: a pipe could SIGPIPE the binary. A failure here is not an install failure.
	version_line=$("$destination" version 2>&1 || true)
	printf '%s\n' "$version_line" | sed -n '1p'
	case ":${PATH:-}:" in
	*":$install_dir:"*) ;;
	*) printf 'Note: %s is not on your PATH; add it to run lds.\n' "$install_dir" ;;
	esac
	printf 'Next: lds install <harness>\n'
}

main "$@"
