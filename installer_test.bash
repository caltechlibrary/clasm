#!/bin/bash
#
# Tests for installer.sh. Each case runs the real installer with HOME and TMPDIR
# pointed at a throwaway directory and a stub `curl` on PATH that serves a fake
# release zip, so nothing here reaches GitHub or touches the real home.
#
#   ./installer_test.bash
#   make test-installer
#
# What is pinned down: ~/.clasm is clasm's own config FILE. The installer once
# unpacked into ~/.clasm/installer and left an empty ~/.clasm directory behind,
# which made every clasm command fail with "is a directory" (2026-11-18 on
# datawork, two weeks of failed backups). The installer must never create it,
# must leave a real config file alone, and may remove the empty directory an
# older installer left.
#
set -u

HERE="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="${HERE}/installer.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT

PASS=0
FAIL=0
ok() { echo "ok   $1"; PASS=$((PASS + 1)); }
bad() { echo "FAIL $1"; FAIL=$((FAIL + 1)); [ -n "${2:-}" ] && echo "     ${2//$'\n'/$'\n'     }"; }

# The fake release: bin/clasm, bin/clmpm and a man page, zipped.
REL="${WORK}/release"
mkdir -p "${REL}/bin" "${REL}/man/man1"
printf '#!/bin/sh\necho "clasm 9.9.9 fake"\n' >"${REL}/bin/clasm"
printf '#!/bin/sh\necho "clmpm 9.9.9 fake"\n' >"${REL}/bin/clmpm"
echo ".TH CLASM 1" >"${REL}/man/man1/clasm.1"
chmod +x "${REL}/bin/clasm" "${REL}/bin/clmpm"
(cd "${REL}" && zip -q -r "${WORK}/fake.zip" bin man)

# The stub curl: for each URL ending in .zip it writes fake.zip to the -o path
# and remembers the zip's name; for a checksums URL it writes a matching line.
mkdir -p "${WORK}/stub"
cat >"${WORK}/stub/curl" <<'STUB'
#!/bin/sh
OUT=""
URL=""
while [ $# -gt 0 ]; do
	case "$1" in
	-o) OUT="$2"; shift ;;
	-*) ;;
	*) URL="$1" ;;
	esac
	shift
done
case "$URL" in
*.zip)
	cp "${FAKE_ZIP}" "${OUT}"
	basename "$URL" >"${FAKE_STATE}/zipname"
	;;
*checksums.txt)
	SUM="$(shasum -a 256 "${FAKE_ZIP}" 2>/dev/null | awk '{print $1}')"
	[ -z "${SUM}" ] && SUM="$(sha256sum "${FAKE_ZIP}" | awk '{print $1}')"
	echo "${SUM}  $(cat "${FAKE_STATE}/zipname")" >"${OUT}"
	;;
*) exit 22 ;;
esac
exit 0
STUB
chmod +x "${WORK}/stub/curl"

CASE=0
# new_home sets H to a fresh empty home, with its own TMPDIR.
new_home() {
	CASE=$((CASE + 1))
	H="${WORK}/home${CASE}"
	mkdir -p "${H}/tmp"
	: >"${H}/.bashrc"
}
# run_installer runs installer.sh in the case's home; sets OUT and RC.
run_installer() {
	OUT="$(cd "${H}" && HOME="${H}" TMPDIR="${H}/tmp" FAKE_ZIP="${WORK}/fake.zip" FAKE_STATE="${WORK}" \
		PATH="${WORK}/stub:${H}/bin:/usr/bin:/bin:/opt/local/bin" sh "${SCRIPT}" 2>&1)"
	RC=$?
}

# 1. A fresh home: the program is installed and runs, and there is no ~/.clasm.
new_home
run_installer
if [ "${RC}" -eq 0 ] && [ "$("${H}/bin/clasm" --version 2>&1)" = "clasm 9.9.9 fake" ] && [ -x "${H}/bin/clmpm" ] && [ -f "${H}/man/man1/clasm.1" ]; then
	ok "installs the programs and man page"
else
	bad "installs the programs and man page" "rc=${RC}: ${OUT}"
fi
if [ ! -e "${H}/.clasm" ]; then ok "creates no ~/.clasm"; else bad "creates no ~/.clasm" "$(ls -la "${H}/.clasm")"; fi

# 2. Nothing is left in the scratch area.
if [ -z "$(ls -A "${H}/tmp")" ]; then ok "removes its scratch directory"; else bad "removes its scratch directory" "$(ls -A "${H}/tmp")"; fi

# 3. A real config file is left exactly as it was.
new_home
printf 'regions:\n  - us-west-2\n' >"${H}/.clasm"
BEFORE="$(cat "${H}/.clasm")"
run_installer
if [ "${RC}" -eq 0 ] && [ -f "${H}/.clasm" ] && [ "$(cat "${H}/.clasm")" = "${BEFORE}" ]; then
	ok "leaves an existing ~/.clasm config file alone"
else
	bad "leaves an existing ~/.clasm config file alone" "rc=${RC}: ${OUT}"
fi

# 4. The empty ~/.clasm directory an older installer left is removed, since
#    it is exactly what breaks clasm.
new_home
mkdir "${H}/.clasm"
run_installer
if [ "${RC}" -eq 0 ] && [ ! -e "${H}/.clasm" ]; then
	ok "removes the empty ~/.clasm directory an older installer left"
else
	bad "removes the empty ~/.clasm directory an older installer left" "rc=${RC}: ${OUT}"
fi

# 5. A ~/.clasm directory with something in it is never touched.
new_home
mkdir "${H}/.clasm"
echo keep >"${H}/.clasm/keepme"
run_installer
if [ -f "${H}/.clasm/keepme" ]; then
	ok "never removes a non-empty ~/.clasm directory"
else
	bad "never removes a non-empty ~/.clasm directory" "rc=${RC}: ${OUT}"
fi

# 6. The state file is not clasm's installer's business either.
new_home
echo state >"${H}/.clasm_state"
run_installer
if [ "$(cat "${H}/.clasm_state")" = "state" ]; then ok "leaves ~/.clasm_state alone"; else bad "leaves ~/.clasm_state alone"; fi

echo "${PASS} passed, ${FAIL} failed"
[ "${FAIL}" -eq 0 ]
