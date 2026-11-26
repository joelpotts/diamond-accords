"""Unpack a Claude design export (.html bundle), render each board in headless Chrome and extract its layers.
Usage: python3 -I import_page.py <page config .json> <work dir>
Writes <work dir>/bundle/...      unpacked bundle (b0, b1, ... one dir per board in page order)
       <work dir>/ext/<key>.json  extracted layers per board (input for build_page.py)
       <work dir>/ext/<key>.png   Chrome reference render per board
       <work dir>/ext/teams.json  the page's TEAMS table, if it has one
Paths in the config are relative to the repo root (two levels up from this file).
Optional "patches" in the config edit the base component before rendering (see below)."""
import base64, gzip, html, json, os, re, subprocess, sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
cfg = json.load(open(sys.argv[1]))
WORK = os.path.abspath(sys.argv[2])
BUNDLE, EXT = os.path.join(WORK, "bundle"), os.path.join(WORK, "ext")
os.makedirs(EXT, exist_ok=True)


def unpack(text, d):
    """A __bundler HTML holds a JSON template plus a manifest of base64 (optionally gzip) assets keyed by uuid."""
    blocks = {m[1]: m[2] for m in re.finditer(r'<script type="__bundler/(\w+)">(.*?)</script>', text, re.S)}
    t = json.loads(blocks["template"]); man = json.loads(blocks["manifest"])
    os.makedirs(d, exist_ok=True)
    for uid, v in man.items():
        b = base64.b64decode(v["data"])
        if v.get("compressed"): b = gzip.decompress(b)
        ext = v["mime"].split("/")[-1].replace("+xml", "")
        open(os.path.join(d, f"{uid}.{ext}"), "wb").write(b)
        t = t.replace(uid, f"{uid}.{ext}")
    open(os.path.join(d, "index.html"), "w").write(t)
    return t, json.loads(blocks.get("page_order", "[]"))


src = os.path.join(ROOT, cfg["source"])
outer, order = unpack(open(src).read(), os.path.join(BUNDLE, "outer"))
for i, k in enumerate(order):  # each board is itself a bundle
    unpack(open(os.path.join(BUNDLE, "outer", f"{k}.html")).read(), os.path.join(BUNDLE, f"b{i}"))
print("boards in export:", re.findall(r"<h2>(.*?)</h2>", outer))

# Boards made with <dc-import> render empty from file://, so every variant is the base component (b0 unless the
# config says otherwise) with the data-props defaults rewritten.
base_dir = os.path.join(BUNDLE, f"b{cfg.get('base', 0)}")
base = open(os.path.join(base_dir, "index.html")).read()
# "patches": [[find, replace, count?], ...] edit the base component before rendering, to bring a page's
# one-off pieces in line with the shared components (count = how many times find must occur; default 1).
for pt in cfg.get("patches", []):
    find, repl, n = pt[0], pt[1], (pt[2] if len(pt) > 2 else 1)
    if base.count(find) != n: sys.exit(f"patch expects {n}x, found {base.count(find)}x: {find[:80]!r}")
    base = base.replace(find, repl)
m = re.search(r'data-props="([^"]*)"', base)
props = json.loads(html.unescape(m[1])) if m else {}

tm = re.search(r"var TEAMS = \{(.*?)\n\};", base, re.S)
if tm:
    teams = {c: [n, col, fg] for c, n, col, fg in
             re.findall(r"(\w{3}): \{ name: '([^']+)', color: '(#\w+)', fg: '(#\w+)' \}", tm[1])}
    json.dump(teams, open(os.path.join(EXT, "teams.json"), "w"), indent=1)

render = os.path.join(HERE, "render.mjs")
for bd in cfg["boards"]:
    key, w = bd["key"], bd["width"]
    if "bundle" in bd:  # a board that is its own component (e.g. a theme sheet): render as is
        page = os.path.join(BUNDLE, f"b{bd['bundle']}", "index.html")
    else:
        q = json.loads(json.dumps(props))
        for k, v in bd.get("props", {}).items(): q[k]["default"] = v
        page = os.path.join(base_dir, f"{key}.html")
        open(page, "w").write(base.replace(m[0], 'data-props="' + html.escape(json.dumps(q)) + '"'))
    js, png = os.path.join(EXT, key + ".json"), os.path.join(EXT, key + ".png")
    h = bd.get("height")
    if not h:  # pages use min-height: 100vh, so render short first to learn the natural height
        subprocess.run(["node", render, page, str(w), "600", js, png], check=True, capture_output=True)
        h = int(json.load(open(js))[0]["rect"]["h"])
    subprocess.run(["node", render, page, str(w), str(h), js, png], check=True, capture_output=True)
    items = json.load(open(js))
    print(f"{key}: {w}x{h}, {len(items)} items, theme vars: {(items[0].get('rootVars') or '')[:28]}")
