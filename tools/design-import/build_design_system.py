"""Build the Diamond Accords design system as a FigCraft file through the figcraft MCP server.
Usage: build_design_system.py <extracted design-system dir> <fonts dir> <output .figcraft> <screenshot dir>"""
import json, re, sys, os
sys.path.insert(0, os.path.dirname(__file__))
from fc import FC

DS, FONTS, OUT, SHOTS = sys.argv[1:5]
tok = json.load(open(os.path.join(DS, "tokens.json")))
f = FC()
cmd, tool = f.cmd, f.tool

for fn in sorted(f for f in os.listdir(FONTS) if f.endswith(".ttf")):
    cmd("text.loadFont", path=os.path.join(FONTS, fn))

THEMES = [t["name"] for t in tok["color"]["themes"]]
TID = {t["id"]: t["name"] for t in tok["color"]["themes"]}
CHAR = {
    "Accord Arcade": "The League's neutral arcade look",
    "OmniDyne": "“Tomorrow, Bolted Down.” Biggest cuts",
    "Synthexa": "Light theme, black ink outlines",
    "NovaCast": "“Stay Tuned. Forever.”",
    "Aurelian": "Light, navy ink, smallest cuts",
    "Gulp": "Light, cola-brown ink",
    "Helios": "Night-game floodlights",
}
CUT = {"Accord Arcade": 16, "OmniDyne": 20, "Synthexa": 14, "NovaCast": 16, "Aurelian": 12, "Gulp": 14, "Helios": 18}

def hexa(v):
    m = re.match(r"rgba\((\d+),(\d+),(\d+),([\d.]+)\)", v.replace(" ", ""))
    if not m: return v.upper()
    r, g, b, a = int(m[1]), int(m[2]), int(m[3]), float(m[4])
    return "#%02X%02X%02X%02X" % (r, g, b, round(a * 255))

def px(v): return float(str(v).replace("px", ""))

# ---------------------------------------------------------------- variables
V = {}  # token name -> variable id
theme = cmd("variable.createCollection", name="Theme", modes=THEMES)["id"]
color_tokens = [t for t in tok["color"]["tokens"] if isinstance(t["value"], dict)]
team_tokens = [t for t in tok["color"]["tokens"] if not isinstance(t["value"], dict)]
for t in color_tokens:
    vid = cmd("variable.create", collection=theme, name="color/" + t["name"], type="color",
              values={TID[k]: hexa(v) for k, v in t["value"].items()}, description=t["usage"])["id"]
    cmd("variable.update", variable=vid, codeSyntax={"WEB": f"var(--{t['name']})"})
    V[t["name"]] = vid
cut_tok = next(t for t in tok["radius"]["tokens"] if t["name"] == "cut-card")
V["cut-card"] = cmd("variable.create", collection=theme, name="shape/cut-card", type="number",
                    values={k: v for k, v in CUT.items()}, description=cut_tok["usage"])["id"]
cmd("variable.update", variable=V["cut-card"], codeSyntax={"WEB": "var(--cut)"})
V["cut-card-in"] = cmd("variable.create", collection=theme, name="shape/cut-card-in", type="number",
                       values={k: round(v - 1.76, 2) for k, v in CUT.items()},
                       description="cut-card minus 1.76px (3px x (2 - sqrt 2)): the inner fill's cut, which keeps a 3px frame even along the diagonal.")["id"]
cmd("variable.update", variable=V["cut-card-in"], codeSyntax={"WEB": "var(--cut-in)"})

teams = cmd("variable.createCollection", name="Teams", modes=["Default"])["id"]
TEAM = []
for t in team_tokens:
    code = t["name"].split("-")[1]
    m = re.search(r"\. (.+?) \((.+?)\)\. Badge text (#[0-9A-Fa-f]{6})", t["usage"])
    name, faction, ink = m[1], m[2], m[3].upper()
    vid = cmd("variable.create", collection=teams, name=f"team/{code}/fill", type="color", value=t["value"].upper(), description=t["usage"])["id"]
    cmd("variable.update", variable=vid, codeSyntax={"WEB": f"var(--{t['name']})"})
    tid = cmd("variable.create", collection=teams, name=f"team/{code}/text", type="color", value=ink,
              description=f"Badge text on {t['name']}; passes 4.5:1 on the fill.")["id"]
    TEAM.append(dict(code=code.upper(), name=name, faction=faction, fill=vid, ink=tid, hex=t["value"].upper(), inkhex=ink))

scale = cmd("variable.createCollection", name="Tokens", modes=["Default"])["id"]
def numvar(group, t):
    vid = cmd("variable.create", collection=scale, name=f"{group}/{t['name']}", type="number", value=px(t["value"]), description=t["usage"])["id"]
    cmd("variable.update", variable=vid, codeSyntax={"WEB": f"var(--{t['name']})"})
    V[t["name"]] = vid
for t in tok["spacing"]["tokens"]: numvar("space", t)
for t in tok["radius"]["tokens"]:
    if t["name"] != "cut-card": numvar("shape", t)
for t in tok["borderWidth"]["tokens"]: numvar("border", t)
for t in tok["layout"]["tokens"]: numvar("layout", t)
for nm, off, use in [("shadow-card-offset", 5, "Hard shadow offset (x and y) under game cards. No blur."),
                     ("shadow-panel-offset", 6, "Hard shadow offset (x and y) under the next-up banner and empty-state panel. No blur.")]:
    V[nm] = cmd("variable.create", collection=scale, name=f"shadow/{nm}", type="number", value=off, description=use)["id"]
FAM = {}
for k, v in tok["type"]["families"].items():
    fam = v.split(",")[0].strip('" ')
    FAM[k] = fam
    V["font-" + k] = cmd("variable.create", collection=scale, name=f"font/{k}", type="string", value=fam,
                         description=f"CSS stack: {v}")["id"]
    cmd("variable.update", variable=V["font-" + k], codeSyntax={"WEB": f"var(--font-{k})"})

# ---------------------------------------------------------------- styles
WEIGHT = {400: "Regular", 500: "Medium", 600: "SemiBold", 700: "Bold"}
UPPER = {"display-xl", "display-lg", "nav", "tag", "label"}
S = {}
TS = []
for g in tok["type"]["groups"]:
    for s in g["styles"]:
        lh = s["lineHeight"]
        line = {"unit": "percent", "value": lh * 100} if isinstance(lh, (int, float)) else {"unit": "pixels", "value": px(lh)}
        ls = s.get("letterSpacing")
        letter = {"unit": "percent", "value": float(ls.replace("em", "")) * 100} if ls else {"unit": "percent", "value": 0.0}
        fam = FAM[g["family"]]
        style = fam == "Bungee" and "Regular" or WEIGHT[s["fontWeight"]]
        val = {"font_family": fam, "font_style": style, "font_size": px(s["fontSize"]), "line_height": line,
               "letter_spacing": letter, "case": "upper" if s["name"] in UPPER else "original", "decoration": "none"}
        sid = cmd("style.create", type="text", name=f"{g['name']}/{s['name']}", value=val, description=s["usage"])["id"]
        cmd("style.bind", style=sid, field="fontFamily", variable=V["font-" + g["family"]])
        S[s["name"]] = sid
        TS.append((g, s, sid))

EFFECTS = [("Shadow/card", 5, "Game cards and highlight cards. Hard offset, no blur, in shadow-ink."),
           ("Shadow/panel", 6, "Next-up banner and empty-state panel. Hard offset, no blur, in shadow-ink."),
           ("Shadow/h1", 5, "Page H1 text shadow on desktop (5px 5px 0 shadow-ink)."),
           ("Shadow/h1-mobile", 3, "Page H1 text shadow on mobile (3px).")]
for name, off, use in EFFECTS:
    sid = cmd("style.create", type="effect", name=name, description=use,
              value=[{"type": "dropShadow", "color": "#FF3DCB", "offset": [off, off], "radius": 0, "spread": 0}])["id"]
    cmd("style.bind", style=sid, field="effects/0/color", variable=V["shadow-ink"])
    S[name] = sid

# ---------------------------------------------------------------- drawing helpers
def paint(c):
    if c in V: return {"$var": V[c]}
    if str(c).startswith("VariableID:"): return {"$var": c}
    return c

def node(kind, parent=None, **kw):
    args = {"type": kind, **kw}
    if parent is not None: args["parent"] = parent
    args.setdefault("select", False)
    return tool("create_node", args)["id"]

def frame(parent, name, layout="vertical", gap=0, pad=0, fill=None, width=None, height=None, x=0, y=0, **props):
    p = {"fills": []} if fill is None else {"fill": paint(fill)}
    if layout: p.update(layout=layout, gap=gap, padding=pad)
    if layout and height is None: p["sizingV"] = "hug"
    if layout and width is None: p["sizingH"] = "hug"
    p.update(props)
    return node("frame", parent, name=name, x=x, y=y, width=width or 100, height=height or 100, props=p)

def text(parent, s, style=None, color="text", width=None, fill_w=False, x=0, y=0, name=None, **props):
    p = {"fill": paint(color), **props}
    kw = {}
    if width: kw["width"] = width; p["textAutoResize"] = "height"
    if fill_w: p["sizingH"] = "fill"; p["textAutoResize"] = "height"
    if name: kw["name"] = name
    tid = node("text", parent, text=s, x=x, y=y, props=p, **kw)
    if style: cmd("style.apply", ids=[tid], style=S[style])
    return tid

def cutpoly(w, h, c, tab=False):
    if tab: return [[0, 0], [w - c, 0], [w, c], [w, h], [0, h]]
    return [[c, 0], [w, 0], [w, h - c], [w - c, h], [0, h], [0, c]]

def shape(parent, w, h, c, fill, stroke=None, sw=3, tab=False, x=0, y=0, name="Shape", **props):
    p = {"fill": paint(fill)}
    if stroke: p.update(stroke=paint(stroke), strokeWeight=sw, strokeAlign="inside")
    p.update(props)
    return node("vector", parent, name=name, points=cutpoly(w, h, c, tab), closed=True, x=x, y=y, props=p)

def mode(ids, m): cmd("variable.setMode", ids=ids, collection=theme, mode=m)

def md_blocks(src):
    """Markdown -> [(kind, text)] with inline marks stripped; tables become rows."""
    out, code, in_code = [], [], False
    for raw in src.splitlines():
        line = raw.rstrip()
        if line.startswith("```"):
            if in_code: out.append(("code", "\n".join(code))); code = []
            in_code = not in_code; continue
        if in_code: code.append(line); continue
        if not line.strip(): continue
        s = re.sub(r"\*\*(.+?)\*\*", r"\1", line); s = re.sub(r"\*(.+?)\*", r"\1", s); s = s.replace("`", "")
        s = re.sub(r"\[(.+?)\]\(.+?\)", r"\1", s)
        if s.startswith("# "): out.append(("h1", s[2:]))
        elif s.startswith("## "): out.append(("h2", s[3:]))
        elif s.startswith("|"):
            cells = [c.strip() for c in s.strip("|").split("|")]
            if all(set(c) <= set("-: ") for c in cells): continue
            out.append(("row", cells))
        elif re.match(r"^\s*(-|\d+\.)\s", s):
            m = re.match(r"^\s*(-|\d+\.)\s+(.*)", s)
            out.append(("li", ("• " if m[1] == "-" else m[1] + " ") + m[2]))
        else: out.append(("p", s))
    return out

def doc(parent, blocks, width=560, name="Doc", x=0, y=0, fill="surface"):
    fr = frame(parent, name, gap=10, pad=28, fill=fill, width=width, x=x, y=y, stroke={"$var": V["line"]}, strokeWeight=3, strokeAlign="inside")
    header = None
    for kind, s in blocks:
        if kind == "h1":
            text(fr, s, "heading", fill_w=True)
        elif kind == "h2":
            text(fr, s, "section", "link", fill_w=True)
        elif kind == "row":
            if header is None:
                header = s; text(fr, "  ·  ".join(s).upper(), "label", "muted", fill_w=True)
            else:
                text(fr, s[0] + " — " + " · ".join(s[1:]), "body-sm", fill_w=True)
            continue
        elif kind == "code":
            text(fr, s, None, "muted", fill_w=True, fontFamily="JetBrains Mono", fontStyle="Medium", fontSize=12, lineHeight=18)
        else:
            text(fr, s, "body-sm", "text" if kind == "p" else "text", fill_w=True)
        header = None
    return fr

def page(name, first=False):
    if first:
        pid = cmd("page.list")[0]["id"]
        cmd("page.rename", id=pid, name=name)
    else:
        pid = cmd("page.add", name=name)["id"]
    cmd("page.select", id=pid)
    cmd("page.setBackground", id=pid, color="#0B0720")
    return pid

README = open(os.path.join(DS, "README.md")).read()
def readme_section(title):
    m = re.search(r"^## " + re.escape(title) + r"\n(.*?)(?=^## |\Z)", README, re.S | re.M)
    return m[1]

# ---------------------------------------------------------------- page 1: cover
page("Cover", first=True)
# Logo mark component (bound to theme tokens)
mk = frame(None, "Logo/Mark", layout=None, width=34, height=34, x=1520, y=80)
node("vector", mk, name="Outer diamond", points=[[17, 2], [32, 17], [17, 32], [2, 17]], closed=True, x=2, y=2,
     props={"fill": {"$var": V["accent"]}, "stroke": {"$var": V["line"]}, "strokeWeight": 2, "strokeAlign": "center"})
node("vector", mk, name="Inner diamond", points=[[17, 10], [24, 17], [17, 24], [10, 17]], closed=True, x=10, y=10,
     props={"fill": {"$var": V["surface"]}})
node("rectangle", mk, name="Centre square", x=14.5, y=14.5, width=5, height=5, props={"fill": {"$var": V["accent-2"]}})
cmd("component.create", ids=[mk])
mode([mk], "Accord Arcade")
text(None, "LOGO / MARK  ·  34px source, min 24px. Colours follow the Theme mode.", None, "#C3B9F0", x=1520, y=48, fontFamily="JetBrains Mono", fontStyle="Bold", fontSize=11)
logo_doc = doc(None, md_blocks(open(os.path.join(DS, "assets/Logos/README.md")).read()), width=420, name="Logos", x=1520, y=150)
mode([logo_doc], "Accord Arcade")

cover = frame(None, "Cover", gap=0, pad=0, fill="bg", width=1440)
mode([cover], "Accord Arcade")
hdr = frame(cover, "Header", layout="horizontal", gap=12, pad=[18, 24, 18, 24], fill="surface", crossAlign="center", sizingH="fill")
inst = cmd("instance.create", component=mk, parent=hdr)
text(hdr, "Baseball Sim", "heading")
band = frame(cover, "Hazard band", layout=None, fill="bg", width=1440, height=13, clip=True)
stripes = " ".join(f"M{x} 10 L{x+10} 0 L{x+24} 0 L{x+14} 10 Z" for x in range(-14, 1460, 28))
node("vector", band, name="Stripes", path=stripes, x=0, y=0, props={"fill": {"$var": V["accent"]}})
node("rectangle", band, name="Edge", x=0, y=10, width=1440, height=3, props={"fill": {"$var": V["line"]}})
body = frame(cover, "Body", gap=28, pad=[56, 56, 56, 56], sizingH="fill")
h1 = text(body, "Diamond Accords", "display-xl")
cmd("style.apply", ids=[h1], style=S["Shadow/h1"])
text(body, "The design system for Baseball Sim. Version 1 · seven faction themes · 13 colour roles · 13 text styles.", "body-lg", "muted", width=900)
intro = README.split("## Principles")[0].split("\n", 2)[2].strip()
intro = re.sub(r"\*\*(.+?)\*\*", r"\1", intro).replace("*", "")
for para in intro.split("\n\n"):
    text(body, para, "play", width=1100)
cols = frame(body, "Columns", layout="horizontal", gap=28, crossAlign="min")
for title in ["Principles", "Voice"]:
    d = doc(cols, [("h2", title)] + md_blocks(readme_section(title)), width=636, name=title, fill="raised")
foot = frame(body, "Footer", layout="horizontal", gap=16, crossAlign="baseline")
text(foot, "Accord Arcade", "section")
text(foot, "Default theme. Switch the Theme variable mode on any frame to see another faction.", "body-sm", "muted")
tool("screenshot", {"ids": [cover], "scale": 1}, png=os.path.join(SHOTS, "1-cover.png"))

# ---------------------------------------------------------------- page 2: colour
page("Colour")
xoff = 0
theme_frames = []
color_names = [t["name"] for t in color_tokens]
for th in THEMES:
    fr = frame(None, th, gap=14, pad=28, fill="bg", width=400, x=xoff, y=0)
    theme_frames.append(fr)
    text(fr, th, "section")
    tid = [k for k, v in TID.items() if v == th][0]
    text(fr, f"{CHAR[th]}. data-theme=\"{tid}\" · card cut {CUT[th]}px", "body-sm", "muted", fill_w=True)
    for t in color_tokens:
        row = frame(fr, t["name"], layout="horizontal", gap=12, crossAlign="center")
        node("rectangle", row, name="Swatch", width=44, height=44,
             props={"fill": {"$var": V[t["name"]]}, "stroke": {"$var": V["line"]}, "strokeWeight": 2, "strokeAlign": "inside"})
        lab = frame(row, "Label", gap=2)
        text(lab, t["name"], "play")
        text(lab, hexa(t["value"][tid]), "label", "muted")
    # sample card in this theme
    c = CUT[th]
    wrap = frame(fr, "Sample card", layout=None, width=330, height=124)
    sc = shape(wrap, 324, 118, c, "surface", "line", 3, name="Frame")
    cmd("style.apply", ids=[sc], style=S["Shadow/card"])
    shape(wrap, 52, 22, 6, "accent", x=24, y=20, name="Tag")
    text(wrap, "LIVE", "tag", "on-accent", x=31, y=23)
    text(wrap, "Bot 9th", "card-title", x=88, y=21)
    text(wrap, "Fouled off, into the cheese fountain!", "play", x=24, y=56)
    shape(wrap, 150, 30, 8, "accent-2", x=24, y=82, name="Button")
    text(wrap, "BOX SCORE", "nav", "on-accent-2", x=40, y=87)
    text(wrap, "More highlights →", "body-sm", "link", x=190, y=88)
    mode([fr], th)
    xoff += 440

# token reference + team colours
ref = frame(None, "Colour roles", gap=12, pad=28, fill="surface", width=1300, x=0, y=1260,
            stroke={"$var": V["line"]}, strokeWeight=3, strokeAlign="inside")
mode([ref], "Accord Arcade")
text(ref, "Colour roles", "heading")
text(ref, "Each theme sets the same 13 roles as the Theme variable collection (one mode per faction). The CSS name of each variable is its code syntax.", "body-sm", "muted", fill_w=True)
for t in color_tokens:
    row = frame(ref, t["name"], layout="horizontal", gap=20, crossAlign="min", sizingH="fill")
    text(row, t["name"], "play", width=150)
    text(row, f"--{t['name']}", "label", "link", width=130)
    text(row, t["usage"], "body-sm", "muted", fill_w=True)
text(ref, "Usage rules", "section", "link")
for kind, s in md_blocks(readme_section("Colour and themes").split("Usage rules:")[1]):
    text(ref, s, "body-sm", fill_w=True)

tm = frame(None, "Team colours", gap=16, pad=28, fill="surface", width=1300, x=0, y=2200,
           stroke={"$var": V["line"]}, strokeWeight=3, strokeAlign="inside")
mode([tm], "Accord Arcade")
text(tm, "Team colours", "heading")
text(tm, "Fixed across every theme (Teams collection), so a team looks the same everywhere. Badges are 68×42 with cut-sm corners; the code is in display on the team's text colour, which passes 4.5:1.", "body-sm", "muted", fill_w=True)
grid = frame(tm, "Badges", layout="horizontal", gap=24, crossGap=20, wrap=True, sizingH="fill")
for t in TEAM:
    cell = frame(grid, t["code"], layout="horizontal", gap=12, crossAlign="center", width=390, sizingH="fixed")
    b = frame(cell, "TeamBadge", layout="horizontal", width=68, height=42, mainAlign="center", crossAlign="center", sizingH="fixed", sizingV="fixed")
    shape(b, 68, 42, 6, t["fill"], name="Fill", absolute=True)
    text(b, t["code"], "card-title", t["ink"], name="Code")
    lab = frame(cell, "Label", gap=2)
    text(lab, t["name"], "play")
    text(lab, f"team-{t['code'].lower()}  {t['hex']}  \u00b7  text {t['inkhex']}", "label", "muted")
    text(lab, t["faction"], "label", "muted")
tool("screenshot", {"ids": theme_frames[:3], "scale": 1}, png=os.path.join(SHOTS, "2-colour.png"))
tool("screenshot", {"ids": [tm], "scale": 1}, png=os.path.join(SHOTS, "2b-teams.png"))

# ---------------------------------------------------------------- page 3: typography
page("Typography")
ty = frame(None, "Typography", gap=22, pad=40, fill="bg", width=1280)
mode([ty], "Accord Arcade")
text(ty, "Typography", "display-lg")
for kind, s in md_blocks(readme_section("Typography")):
    text(ty, s, "body-sm", "muted", fill_w=True)
for g in tok["type"]["groups"]:
    text(ty, f"{g['name']}  ·  {FAM[g['family']]}", "section", "link")
    for gg, s, sid in [x for x in TS if x[0] is g]:
        row = frame(ty, s["name"], layout="horizontal", gap=28, crossAlign="min", sizingH="fill", pad=[16, 20, 16, 20], fill="surface",
                    stroke={"$var": V["line"]}, strokeWeight=2, strokeAlign="inside")
        meta = frame(row, "Meta", gap=4, width=300, sizingH="fixed")
        text(meta, f"{g['name']}/{s['name']}", "label", "link")
        lh = s["lineHeight"]; lh = f"{int(lh*100)}%" if isinstance(lh, (int, float)) else lh
        spec = f"{px(s['fontSize']):g}px / {lh} · {s['fontWeight']}" + (f" · +{s['letterSpacing']}" if s.get("letterSpacing") else "") + (" · uppercase" if s["name"] in UPPER else "")
        text(meta, spec, "body-sm", "muted", fill_w=True)
        right = frame(row, "Sample", gap=8, sizingH="fill")
        sm = text(right, s["sample"], s["name"])
        if s["name"] in ("display-xl", "display-lg"): cmd("style.apply", ids=[sm], style=S["Shadow/h1" if s["name"] == "display-xl" else "Shadow/h1-mobile"])
        text(right, s["usage"], "body-sm", "muted", fill_w=True)
tool("screenshot", {"ids": [ty], "scale": 0.5}, png=os.path.join(SHOTS, "3-type.png"))

# ---------------------------------------------------------------- page 4: spacing, shape, effects, layout
page("Spacing & shape")
sp = frame(None, "Spacing & shape", gap=22, pad=40, fill="bg", width=1280)
mode([sp], "Accord Arcade")
text(sp, "Spacing & shape", "display-lg")
text(sp, "Spacing", "section", "link")
for t in tok["spacing"]["tokens"]:
    row = frame(sp, t["name"], layout="horizontal", gap=20, crossAlign="center", sizingH="fill")
    text(row, f"{t['name']}  {t['value']}", "label", "muted", width=130)
    r = node("rectangle", row, name="Bar", width=px(t["value"]), height=20, props={"fill": {"$var": V["accent"]}})
    cmd("variable.bind", ids=[r], field="width", variable=V[t["name"]])
    text(row, t["usage"], "body-sm", fill_w=True)
text(sp, "Cuts, not corners", "section", "link")
text(sp, tok["radius"]["note"], "body-sm", "muted", fill_w=True)
cuts = frame(sp, "Cuts", layout="horizontal", gap=32, crossAlign="min")
for t in tok["radius"]["tokens"]:
    cell = frame(cuts, t["name"], gap=10, width=160, sizingH="fixed")
    holder = frame(cell, "Shape", layout=None, width=110, height=110)
    shape(holder, 104, 104, px(t["value"]), "surface", "line", 3, tab=(t["name"] == "cut-tab"))
    text(cell, f"{t['name']}  {t['value']}", "label", "link")
    text(cell, t["usage"], "body-sm", "muted", fill_w=True)
text(sp, "Borders", "section", "link")
for t in tok["borderWidth"]["tokens"]:
    row = frame(sp, t["name"], layout="horizontal", gap=20, crossAlign="center", sizingH="fill")
    text(row, f"{t['name']}  {t['value']}", "label", "muted", width=160)
    node("rectangle", row, name="Line", width=240, height=px(t["value"]), props={"fill": {"$var": V["line"]}})
    text(row, t["usage"], "body-sm", fill_w=True)
text(sp, "Shadows", "section", "link")
text(sp, tok["shadow"]["note"], "body-sm", "muted", fill_w=True)
shs = frame(sp, "Shadows", layout="horizontal", gap=48, crossAlign="min", pad=[0, 0, 12, 0])
for name, off, use in EFFECTS[:2]:
    cell = frame(shs, name, gap=16, width=360, sizingH="fixed")
    holder = frame(cell, "Shape", layout=None, width=330, height=110)
    s_ = shape(holder, 320, 100, 16, "surface", "line", 3)
    cmd("style.apply", ids=[s_], style=S[name])
    text(cell, f"{name}  {off}px {off}px 0", "label", "link")
    text(cell, use, "body-sm", "muted", fill_w=True)
text(sp, "Layout", "section", "link")
for t in tok["layout"]["tokens"]:
    row = frame(sp, t["name"], layout="horizontal", gap=20, crossAlign="min", sizingH="fill")
    text(row, f"{t['name']}  {t['value']}", "label", "muted", width=180)
    text(row, t["usage"], "body-sm", fill_w=True)
shape_doc = doc(sp, [("h2", "Shape")] + md_blocks(readme_section("Shape")) + md_blocks(open(os.path.join(DS, "components/Frame/README.md")).read()), width=1200, name="Shape guidance")
tool("screenshot", {"ids": [sp], "scale": 0.5}, png=os.path.join(SHOTS, "4-spacing.png"))

# ---------------------------------------------------------------- page 5: guidelines
page("Guidelines")
guides = [("Colour and themes", None), ("Backdrop and decoration", None), ("Iconography", None),
          ("Layout and spacing", None), ("Accessibility", None), ("Using this system", None)]
frames = []
for title, _ in guides:
    frames.append(doc(None, [("h1", title)] + md_blocks(readme_section(title)), width=560, name=title))
frames.append(doc(None, md_blocks(open(os.path.join(DS, "Live-page.md")).read()), width=560, name="Live page"))
comp_blocks = [("h1", "Components")]
comp_blocks.append(("p", "HTML and CSS components (bs- classes in components/bundle.css). Groups: " +
                    ", ".join(sorted({c['group'] for c in json.load(open(os.path.join(DS, 'manifest.json')))['components']})) + "."))
for c in json.load(open(os.path.join(DS, "manifest.json")))["components"]:
    if c["name"] == "Frame": continue
    blocks = md_blocks(open(os.path.join(DS, "components", c["name"], "README.md")).read())
    blocks = [("h2", f"{c['name']}  ·  {c['group']}") if k == "h1" else (("p", "— " + s) if k == "h2" else (k, s)) for k, s in blocks]
    comp_blocks += blocks
frames.append(doc(None, comp_blocks, width=760, name="Components"))
mode(frames, "Accord Arcade")
# arrange in columns
x = 0; colx = []
heights = []
for fr_ in frames:
    heights.append(tool("get_node", {"id": fr_, "depth": 0})["height"])
col_y = [0, 0, 0]
for i, fr_ in enumerate(frames[:6]):
    c = min(range(3), key=lambda k: col_y[k])
    cmd("node.set", ids=[fr_], x=c * 600, y=col_y[c]); col_y[c] += heights[i] + 40
cmd("node.set", ids=[frames[6]], x=1800, y=0)
cmd("node.set", ids=[frames[7]], x=2400, y=0)
tool("screenshot", {"ids": frames[:4], "scale": 0.5}, png=os.path.join(SHOTS, "5-guides.png"))

cmd("page.select", id=cmd("page.list")[0]["id"])
print(json.dumps(tool("save_file", {"path": OUT})))
print("missing fonts:", cmd("text.missingFonts"))
print("styles:", len(cmd("style.list")), "variables:", len(cmd("variable.list")["variables"]))
