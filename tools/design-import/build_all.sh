#!/usr/bin/env bash
# Rebuild the whole FigCraft file from scratch: design system from the exported zip, then every page in pages/.
# Usage: tools/design-import/build_all.sh <out .figcraft> <work dir> [page ...]   (default: all pages, in order)
# Env:   FIGCRAFT_CLI (figcraft-cli path), CHROME (Chrome binary). Run from anywhere; paths resolve from the repo root.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"; ROOT="$(cd "$HERE/../.." && pwd)"
OUT="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"; WORK="$(mkdir -p "$2" && cd "$2" && pwd)"; shift 2
PAGES=("$@"); [ ${#PAGES[@]} -eq 0 ] && PAGES=(live schedule standings team leaders player game replay)
ZIP="$ROOT/docs/design/Baseball Sim — Diamond Accords Design System.zip"

rm -rf "$WORK/ds" && mkdir -p "$WORK/ds" "$WORK/shots"
ditto -x -k "$ZIP" "$WORK/ds"            # unzip chokes on the em dash in the name; ditto doesn't
DS="$(dirname "$(find "$WORK/ds" -name tokens.json -maxdepth 3 | head -1)")"
rm -f "$OUT"
python3 "$HERE/build_design_system.py" "$DS" "$HERE/fonts" "$OUT" "$WORK/shots" | tail -1
for p in "${PAGES[@]}"; do
  echo "== $p"
  python3 -I "$HERE/import_page.py" "$HERE/pages/$p.json" "$WORK/$p"
  python3 "$HERE/build_page.py" "$OUT" "$WORK/$p/ext" "$DS/tokens.json" "$HERE/fonts" "$WORK/shots" "$HERE/pages/$p.json" | grep -v '^{'
done
echo "== components"
python3 "$HERE/build_components.py" "$OUT" "$OUT" "$HERE/fonts" | grep -E 'linked|skipped'
# a new file is named after its path; give the document its real name
python3 - "$OUT" "$HERE" <<'EOF'
import os, sys
sys.path.insert(0, sys.argv[2]); from fc import FC
f = FC()
for fn in sorted(f for f in os.listdir(os.path.join(sys.argv[2], "fonts")) if f.endswith(".ttf")): f.cmd("text.loadFont", path=os.path.join(sys.argv[2], "fonts", fn))
f.tool("open_file", {"path": sys.argv[1]})
f.cmd("file.rename", name="Baseball Sim — Diamond Accords Design System")
f.tool("save_file", {"path": sys.argv[1]})
EOF
"${FIGCRAFT_CLI:-figcraft-cli}" info "$OUT" | grep -E 'nodes|^page'
