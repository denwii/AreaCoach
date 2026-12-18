#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
APPIMAGETOOL="${APPIMAGETOOL:-appimagetool}"
APPDIR="${TMPDIR:-/tmp}/areacoach-appimage/AreaCoach.AppDir"
OUT="$ROOT/dist/AreaCoach-x86_64.AppImage"

if [[ "$APPIMAGETOOL" == */* ]]; then
	[[ -x "$APPIMAGETOOL" ]] || { echo "appimagetool is not executable: $APPIMAGETOOL" >&2; exit 1; }
else
	command -v "$APPIMAGETOOL" >/dev/null || { echo "Install appimagetool or set APPIMAGETOOL=/path/to/appimagetool" >&2; exit 1; }
fi

rm -rf "$APPDIR"
mkdir -p "$APPDIR/usr/bin" "$APPDIR/usr/share/applications" "$APPDIR/usr/share/icons/hicolor/256x256/apps" "$ROOT/dist"

cd "$ROOT"
go build -trimpath -o "$APPDIR/usr/bin/AreaCoach" .

cp "$ROOT/build/icon-256.png" "$APPDIR/AreaCoach.png"
cp "$ROOT/build/icon-256.png" "$APPDIR/usr/share/icons/hicolor/256x256/apps/AreaCoach.png"
cp "$ROOT/packaging/AreaCoach.desktop" "$APPDIR/AreaCoach.desktop"
cp "$ROOT/packaging/AreaCoach.desktop" "$APPDIR/usr/share/applications/AreaCoach.desktop"
ln -s AreaCoach.png "$APPDIR/.DirIcon"

cat > "$APPDIR/AppRun" <<'EOF'
#!/bin/sh
HERE="$(dirname "$(readlink -f "$0")")"
exec "$HERE/usr/bin/AreaCoach" "$@"
EOF
chmod +x "$APPDIR/AppRun" "$APPDIR/usr/bin/AreaCoach"

ARCH=x86_64 APPIMAGE_EXTRACT_AND_RUN=1 "$APPIMAGETOOL" "$APPDIR" "$OUT"
chmod +x "$OUT"
echo "Created $OUT"
