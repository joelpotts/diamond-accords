"""Add one redesigned page (its boards) to the design-system .figcraft file, saving it in place.
Usage: build_page.py <design-system .figcraft> <ext dir> <tokens.json> <fonts dir> <shots dir> <page config .json>
<ext dir> is what import_page.py wrote: <board key>.json per board, plus teams.json if the page defines TEAMS."""
import json, math, os, re, sys
sys.path.insert(0, os.path.dirname(__file__))
from fc import FC

FILE, EXT, TOKENS, FONTS, SHOTS = sys.argv[1:6]
tok = json.load(open(TOKENS))
f = FC(); cmd, tool = f.cmd, f.tool
for fn in sorted(f for f in os.listdir(FONTS) if f.endswith(".ttf")):
    cmd("text.loadFont", path=os.path.join(FONTS, fn))
tool("open_file", {"path": FILE})

vl = cmd("variable.list")
VID = {v["name"]: v["id"] for v in vl["variables"]}
THEME_COLL = next(c["id"] for c in vl["collections"] if c["name"] == "Theme")
STY = {s["name"]: s["id"] for s in cmd("style.list")}
THEMES = {t["id"]: t["name"] for t in tok["color"]["themes"]}
CTOK = {t["name"]: t["value"] for t in tok["color"]["tokens"] if isinstance(t["value"], dict)}
TEAMS = {}
for t in tok["color"]["tokens"]:
    if isinstance(t["value"], str):
        code = t["name"].split("-")[1]
        ink = re.search(r"Badge text (#[0-9A-Fa-f]{6})", t["usage"])[1].upper()
        TEAMS[code] = (t["value"].upper(), ink)
CFG = json.load(open(sys.argv[6]))
# teams the page uses that the design system has no token for: add them to the Teams collection
TEAMS_FILE = os.path.join(EXT, "teams.json")
if os.path.exists(TEAMS_FILE):
    tcoll = next(c["id"] for c in vl["collections"] if c["name"] == "Teams")
    for code, (name, fill, ink) in json.load(open(TEAMS_FILE)).items():
        code = code.lower()
        if code in TEAMS: continue
        new = f"team/{code}/fill" not in VID
        fv = VID.get(f"team/{code}/fill") or cmd("variable.create", collection=tcoll, name=f"team/{code}/fill", type="color", value=fill.upper(),
                                                  description=f"{name}. Badge text {ink.upper()}")["id"]
        cmd("variable.update", variable=fv, codeSyntax={"WEB": f"var(--team-{code})"})
        tv = VID.get(f"team/{code}/text") or cmd("variable.create", collection=tcoll, name=f"team/{code}/text", type="color", value=ink.upper(),
                                                  description=f"Badge text on team-{code}.")["id"]
        VID[f"team/{code}/fill"], VID[f"team/{code}/text"] = fv, tv
        TEAMS[code] = (fill.upper(), ink.upper())
        if new: print("added team", code)
CSSMAP = {"accent2": "accent-2", "on-accent2": "on-accent-2", "shadow": "shadow-ink"}

def hexa(v):
    m = re.match(r"rgba\((\d+),(\d+),(\d+),([\d.]+)\)", v.replace(" ", ""))
    return "#%02X%02X%02X%02X" % (int(m[1]), int(m[2]), int(m[3]), round(float(m[4]) * 255)) if m else v.upper()

def to_hex(c):
    if not c: return None
    m = re.match(r"rgba?\(([\d.]+),\s*([\d.]+),\s*([\d.]+)(?:,\s*([\d.]+))?\)", c)
    if m:
        r, g, b = (round(float(m[i])) for i in (1, 2, 3)); a = float(m[4]) if m[4] else 1
    else:
        m = re.match(r"color\(srgb ([\d.]+) ([\d.]+) ([\d.]+)(?: / ([\d.]+))?\)", c)
        if not m: return None
        r, g, b = (round(float(m[i]) * 255) for i in (1, 2, 3)); a = float(m[4]) if m[4] else 1
    if a == 0: return None
    return "#%02X%02X%02X" % (r, g, b) + ("" if a >= 0.999 else "%02X" % round(a * 255))

ROLE = {
    "fill": ["bg", "surface", "raised", "line", "accent", "accent-2", "text", "muted"],
    "text": ["text", "muted", "link", "on-accent", "on-accent-2", "accent", "accent-2"],
    "stroke": ["line", "text", "muted", "accent", "accent-2", "surface"],
    "shadow": ["shadow-ink", "accent", "accent-2"],
}

def token_for(hexv, role, theme, prefer=None):
    order = ([prefer] if prefer else []) + ROLE[role]
    for t in order:
        if t in CTOK and hexa(CTOK[t][theme]) == hexv: return t
    return None

def paint(cssvar, colour, role, theme, prefer=None, team=None, team_fill=None):
    if cssvar:
        t = CSSMAP.get(cssvar, cssvar)
        if "color/" + t in VID: return {"$var": VID["color/" + t]}
    h = to_hex(colour)
    if h is None: return None
    if team and role == "text" and TEAMS[team][1] == h: return {"$var": VID[f"team/{team}/text"]}
    if team and role == "text" and TEAMS[team][0] == h: return {"$var": VID[f"team/{team}/fill"]}
    if team and role == "fill" and TEAMS[team][1] == h: return {"$var": VID[f"team/{team}/text"]}
    if role == "fill" and team_fill and TEAMS[team_fill][0] == h:
        return {"$var": VID[f"team/{team_fill}/fill"]}
    t = token_for(h, role, theme, prefer)
    if t: return {"$var": VID["color/" + t]}
    if role == "fill":
        for code, (fill, ink) in TEAMS.items():
            if fill == h: return {"$var": VID[f"team/{code}/fill"]}
    return h

def team_of(colour):
    h = to_hex(colour)
    return next((c for c, (fill, _) in TEAMS.items() if fill == h), None)

# ---------------------------------------------------------------- geometry
def coord(s, size):
    s = s.strip()
    m = re.match(r"calc\(100% - ([\d.]+)px\)", s)
    if m: return size - float(m[1])
    if s.endswith("%"): return float(s[:-1]) / 100 * size
    return float(s.replace("px", ""))

def poly(clip, w, h):
    body = clip[clip.index("(") + 1: clip.rindex(")")]
    pts, depth, cur = [], 0, ""
    for ch in body:
        if ch == "(": depth += 1
        if ch == ")": depth -= 1
        if ch == "," and depth == 0: pts.append(cur); cur = ""
        else: cur += ch
    pts.append(cur)
    out = []
    for p in pts:
        p = p.strip()
        parts = re.findall(r"calc\([^)]*\)|[\d.]+%|[\d.]+px|0", p)
        out.append([round(coord(parts[0], w), 2), round(coord(parts[1], h), 2)])
    return out

def is_rot45(tf):
    m = re.match(r"matrix\(([-\d.e]+), ([-\d.e]+)", tf or "")
    return bool(m) and abs(abs(float(m[1])) - 0.7071) < 0.01 and abs(abs(float(m[2])) - 0.7071) < 0.01

def shadow_parts(s):
    m = re.match(r"(?:drop-shadow\()?(rgba?\([^)]*\)|color\([^)]*\))\s+(-?[\d.]+)px\s+(-?[\d.]+)px(?:\s+([\d.]+)px)?(?:\s+([\d.]+)px)?(\s+inset)?", s or "")
    if not m: return None
    return dict(color=m[1], x=float(m[2]), y=float(m[3]), blur=float(m[4] or 0), spread=float(m[5] or 0), inset=bool(m[6]))

# ---------------------------------------------------------------- text styles
FAMW = {400: "Regular", 500: "Medium", 600: "SemiBold", 700: "Bold", 800: "ExtraBold"}
DS_TEXT = []
for g in tok["type"]["groups"]:
    fam = tok["type"]["families"][g["family"]].split(",")[0].strip('" ')
    for s in g["styles"]:
        size = float(s["fontSize"].replace("px", ""))
        lh = s["lineHeight"]; lh = lh * size if isinstance(lh, (int, float)) else float(lh.replace("px", ""))
        ls = float(s.get("letterSpacing", "0em").replace("em", "")) * size
        DS_TEXT.append((fam, s["fontWeight"], size, lh, ls, f"{g['name']}/{s['name']}"))

def family(css):
    first = css.split(",")[0].strip().strip("'\"")
    return first if first in ("Bungee", "Barlow", "JetBrains Mono") else "Barlow"

# ---------------------------------------------------------------- emitter
class Board:
    def __init__(self, items, theme):
        self.items = {x["id"]: x for x in items}
        self.kids = {}
        for x in items:
            if x["parent"] is not None: self.kids.setdefault(x["parent"], []).append(x)
        self.theme = theme
        self.ctx = {}
        self.stats = {"vars": 0, "literal": 0}

    def P(self, *a, **k):
        p = paint(*a, **k)
        if isinstance(p, dict): self.stats["vars"] += 1
        elif p: self.stats["literal"] += 1; self.stats.setdefault("which", set()).add((a[2], p))
        return p

    def text_colours_in(self, i):
        for k in self.kids.get(i, []):
            if k["kind"] == "text": yield to_hex(k["color"])
            yield from self.text_colours_in(k["id"])

    def texts_in(self, i):
        for k in self.kids.get(i, []):
            if k["kind"] == "text": yield k["text"]
            yield from self.texts_in(k["id"])

    def assign_ctx(self, i, theme):
        """Themes board: a card that names a theme takes that theme for its subtree."""
        x = self.items[i]
        if x["kind"] == "box" and x.get("filter", "none") != "none":
            names = set(self.texts_in(i))
            for tid, nm in THEMES.items():
                if nm in names: theme = tid
        self.ctx[i] = theme
        for k in self.kids.get(i, []): self.assign_ctx(k["id"], theme)

    def node(self, kind, parent, **kw):
        kw.setdefault("select", False)
        return tool("create_node", {"type": kind, "parent": parent, **kw})["id"]

    def effects_for(self, sh, theme, fid, kind="card"):
        p = shadow_parts(sh)
        if not p or p["inset"]: return
        t = token_for(to_hex(p["color"]), "shadow", theme)
        name = {("card", 5): "Shadow/card", ("card", 6): "Shadow/panel", ("text", 5): "Shadow/h1", ("text", 3): "Shadow/h1-mobile"}.get((kind, p["x"]))
        if t == "shadow-ink" and name and p["x"] == p["y"] and p["blur"] == 0:
            cmd("style.apply", ids=[fid], style=STY[name]); return
        cmd("node.set", ids=[fid], effects=[{"type": "dropShadow", "color": to_hex(p["color"]), "offset": [p["x"], p["y"]], "radius": p["blur"], "spread": 0}])
        if t: cmd("variable.bind", ids=[fid], field="effects/0/color", variable=VID["color/" + t])

    def emit(self, x, parent_fig, prect, extra_shadow=None, team=None, pctx=None):
        k = x["kind"]
        theme = self.ctx.get(x["id"], self.theme)
        pctx = pctx or self.theme
        if k == "text": return self.emit_text(x, parent_fig, prect, theme, team)
        if k == "svgshape": return self.emit_svg(x, parent_fig, prect, theme)
        if k == "select": return self.emit_select(x, parent_fig, prect, theme)
        kids = self.kids.get(x["id"], [])
        r = x["rect"]
        hasbg = to_hex(x["bg"]) is not None or x["bgImage"] != "none"
        hasborder = any(b["w"] > 0 and b["style"] != "none" for b in x["borders"])
        clip = x["clip"].startswith("polygon")
        rot = is_rot45(x["transform"])
        # drop-shadow-only wrapper with a single child: push the shadow down, skip the wrapper
        if x["filter"].startswith("drop-shadow") and not hasbg and not hasborder and not clip and len(kids) == 1 and kids[0]["kind"] == "box":
            return self.emit(kids[0], parent_fig, prect, extra_shadow=x["filter"], team=team, pctx=pctx)
        code = team_of(x["bg"]) if x["bgVar"] is None and hasbg else None
        if code and (code.upper() in {t.strip().upper() for t in self.texts_in(x["id"])} or TEAMS[code][1] in set(self.text_colours_in(x["id"]))): team = code
        else: code = None
        fill_p = self.P(x["bgVar"], x["bg"], "fill", theme, team_fill=code, team=team) if to_hex(x["bg"]) else None
        stroke_p, sw = None, 0
        inner_kids = kids
        # 3-layer frame: outer filled with line + padding, inner clipped fill -> one shape with an inside stroke
        if clip and kids and len(kids) == 1 and kids[0]["kind"] == "box" and kids[0]["clip"].startswith("polygon") and to_hex(kids[0]["bg"]) \
                and abs(kids[0]["rect"]["x"] - r["x"] - x["pad"][3]) < 0.6 and x["pad"][3] > 0:
            inner = kids[0]
            stroke_p = self.P(x["bgVar"], x["bg"], "stroke", theme); sw = x["pad"][3]
            fill_p = self.P(inner["bgVar"], inner["bg"], "fill", theme)
            inner_kids = self.kids.get(inner["id"], [])
        if hasborder and stroke_p is None:
            b = x["borders"]
            if all(abs(bb["w"] - b[0]["w"]) < 0.01 and bb["style"] == b[0]["style"] for bb in b):
                stroke_p = self.P(x["borderVar"], b[0]["color"], "stroke", theme); sw = b[0]["w"]
        if x["boxShadow"] != "none":
            p = shadow_parts(x["boxShadow"])
            if p and p["inset"] and p["x"] == 0 and p["y"] == 0:
                stroke_p = self.P(x["boxShadowVar"], p["color"], "stroke", theme); sw = p["spread"]
        name = x["name"]
        rel = dict(x=round(r["x"] - prect["x"], 2), y=round(r["y"] - prect["y"], 2))
        shadow = extra_shadow or (x["filter"] if x["filter"].startswith("drop-shadow") else None)

        if clip or rot:
            pts = poly(x["clip"], r["w"], r["h"]) if clip else [[r["w"] / 2, 0], [r["w"], r["h"] / 2], [r["w"] / 2, r["h"]], [0, r["h"] / 2]]
            props = {"fill": fill_p} if fill_p else {"fills": []}
            if stroke_p: props.update(stroke=stroke_p, strokeWeight=sw, strokeAlign="inside")
            if not inner_kids:
                sid = self.node("vector", parent_fig, name=name, points=pts, closed=True, props=props, **rel)
                if shadow: self.effects_for(shadow, theme, sid)
                return sid
            fid = self.node("frame", parent_fig, name=name, width=r["w"], height=r["h"], props={"fills": [], "clip": False}, **rel)
            sid = self.node("vector", fid, name="Shape", points=pts, closed=True, props=props, x=0, y=0)
            if shadow: self.effects_for(shadow, theme, sid)
            # content is clipped to the (inner) cut shape, as clip-path does in the browser
            ins = sw if inner_kids is not kids else 0
            if clip:
                mpts = poly(kids[0]["clip"], r["w"] - 2 * ins, r["h"] - 2 * ins) if ins else pts
                mid = self.node("vector", fid, name="Cut mask", points=mpts, closed=True, x=ins, y=ins, props={"fill": "#000000"})
                cmd("node.set", ids=[mid], isMask=True)
        else:
            props = {"fill": fill_p} if fill_p else {"fills": []}
            props["clip"] = bool(x["clipsContent"])
            b = x["borders"]
            if stroke_p and sw:
                props.update(stroke=stroke_p, strokeWeight=sw, strokeAlign="inside")
                if b[0]["style"] == "dashed": props["dashes"] = [6, 4]
            dashed_sides = []
            if not (stroke_p and sw) and hasborder:
                side = next(bb for bb in b if bb["w"] > 0)
                if side["style"] == "dashed":
                    dashed_sides = [(i, bb) for i, bb in enumerate(b) if bb["w"] > 0]
                else:
                    props.update(stroke=self.P(x["borderVar"], side["color"], "stroke", theme), strokeAlign="inside",
                                 strokeTopWeight=b[0]["w"], strokeRightWeight=b[1]["w"], strokeBottomWeight=b[2]["w"], strokeLeftWeight=b[3]["w"])
            fid = self.node("frame", parent_fig, name=name, width=max(r["w"], 0.01), height=max(r["h"], 0.01), props=props, **rel)
            for i, bb in dashed_sides:  # FigCraft drops dashes on one-sided strokes: draw the rule as a dashed line
                w, h, t = r["w"], r["h"], bb["w"]
                path = {0: f"M0 {t/2} L{w} {t/2}", 2: f"M0 {h - t/2} L{w} {h - t/2}", 3: f"M{t/2} 0 L{t/2} {h}", 1: f"M{w - t/2} 0 L{w - t/2} {h}"}[i]
                lid = self.node("vector", fid, name="Dashed rule", path=path, props={"fills": [], "stroke": self.P(x["borderVar"], bb["color"], "stroke", theme), "strokeWeight": t, "dashes": [6, 4]})
                pos = {0: (0, t / 2), 2: (0, h - t / 2), 3: (t / 2, 0), 1: (w - t / 2, 0)}[i]
                cmd("node.set", ids=[lid], x=pos[0], y=pos[1])
            if shadow: self.effects_for(shadow, theme, fid)
            self.backgrounds(x, fid, r, theme)
        if theme != pctx:
            cmd("variable.setMode", ids=[fid], collection=THEME_COLL, mode=THEMES[theme])
        rot90 = {"matrix(0, 1, -1, 0, 0, 0)": -90, "matrix(0, -1, 1, 0, 0, 0)": 90}.get(x["transform"])
        for kid in inner_kids:
            kid_id = self.emit(kid, fid, r, team=team, pctx=theme)
            if rot90 and kid["kind"] == "text":  # CSS-rotated glyph (e.g. an open chevron): rotate, then re-centre on the rendered box
                cmd("node.set", ids=[kid_id], rotation=rot90)
                ab = tool("get_node", {"id": kid_id})["absoluteBounds"]; fb = tool("get_node", {"id": fid})["absoluteBounds"]
                bx = kid["box"]; nd = tool("get_node", {"id": kid_id})
                dx = (bx["x"] + bx["w"] / 2 - r["x"]) - (ab["x"] - fb["x"] + ab["width"] / 2)
                dy = (bx["y"] + bx["h"] / 2 - r["y"]) - (ab["y"] - fb["y"] + ab["height"] / 2)
                cmd("node.set", ids=[kid_id], x=nd["x"] + dx, y=nd["y"] + dy)
        return fid

    def backgrounds(self, x, fid, r, theme):
        img, raw = x["bgImage"], x["bgImageRaw"]
        if img.startswith("repeating-linear-gradient"):
            vars_ = re.findall(r"var\(--([\w-]+)\)", raw)
            cols = re.findall(r"rgba?\([^)]*\)", img)
            stripe = self.P(vars_[0] if vars_ else None, cols[0], "fill", theme)
            ground = self.P(vars_[1] if len(vars_) > 1 else None, cols[-1], "fill", theme)
            h = r["h"] - x["borders"][2]["w"]
            cmd("node.set", ids=[fid], fill=ground)
            sw, per = 14 * math.sqrt(2), 28 * math.sqrt(2)
            d = " ".join(f"M{x0:.2f} {h} L{x0 + sw:.2f} {h} L{x0 + sw + h:.2f} 0 L{x0 + h:.2f} 0 Z"
                         for x0 in [i * per - h for i in range(int(r["w"] / per) + 3)])
            self.node("vector", fid, name="Hazard stripes", path=d, x=0, y=0, props={"fill": stripe})
        elif "linear-gradient" in img and "40px" in x["bgSize"]:
            col = re.findall(r"rgba?\([^)]*\)", img)[0]
            hexv = to_hex(col)
            t = next((t for t in ["grid"] if hexa(CTOK[t][theme]) == hexv), None)
            gpaint = {"$var": VID["color/grid"]} if t else hexv
            w, h = r["w"], r["h"]
            d = " ".join([f"M{xx + 0.5} 0 L{xx + 0.5} {h}" for xx in range(0, int(w), 40)] +
                         [f"M0 {yy + 0.5} L{w} {yy + 0.5}" for yy in range(0, int(h), 40)])
            self.node("vector", fid, name="Backdrop grid", path=d, x=0, y=0, props={"fills": [], "stroke": gpaint, "strokeWeight": 1})

    def emit_text(self, x, parent_fig, prect, theme, team):
        fam = family(x["font"]); wt = int(x["weight"])
        style = "Regular" if fam == "Bungee" else FAMW.get(wt, "Regular")
        lh = x["firstLine"]["h"] if x["lineHeight"] == "normal" else float(x["lineHeight"].replace("px", ""))
        ls = 0.0 if x["letterSpacing"] == "normal" else float(x["letterSpacing"].replace("px", ""))
        bgv = x["bg"]["v"] if x["bg"] else None
        bgtok = CSSMAP.get(bgv, bgv) if bgv else (token_for(to_hex(x["bg"]["color"]), "fill", theme) if x["bg"] else None)
        prefer = {"accent": "on-accent", "accent-2": "on-accent-2"}.get(bgtok)
        if x["bg"] and not bgv and team_of(x["bg"]["color"]): team = team_of(x["bg"]["color"])
        col = self.P(x["colorVar"], x["color"], "text", theme, prefer=prefer, team=team)
        props = {"fill": col, "fontFamily": fam, "fontStyle": style, "fontSize": x["size"], "lineHeight": round(lh, 2), "letterSpacing": round(ls, 3)}
        if x["transform"] == "uppercase": props["textCase"] = "upper"
        if x["align"] == "center": props["textAlign"] = "center"
        kw = {}
        if x["lines"] > 1:
            kw["width"] = round(x["box"]["w"] + 2, 2); props["textAutoResize"] = "height"
        elif x.get("clipW"):  # text-overflow: ellipsis
            kw["width"] = round(x["clipW"], 2); kw["height"] = round(lh, 2); props["textAutoResize"] = "truncate"
        y = x["firstLine"]["y"] + (x["firstLine"]["h"] - lh) / 2
        tid = self.node("text", parent_fig, text=x["text"], name=x["text"][:40], x=round(x["box"]["x"] - prect["x"], 2),
                        y=round(y - prect["y"], 2), props=props, **kw)
        for fm, w, size, slh, sls, sname in DS_TEXT:
            if fm == fam and w == wt and abs(size - x["size"]) < 0.01 and abs(slh - lh) < 0.6 and abs(sls - ls) < 0.05:
                case_ok = (sname.split("/")[1] in ("display-xl", "display-lg", "nav", "tag", "label")) == (x["transform"] == "uppercase") or fam == "Bungee"
                if case_ok: cmd("style.apply", ids=[tid], style=STY[sname])
                break
        if x["textShadow"] and x["textShadow"] != "none":
            self.effects_for(x["textShadow"], theme, tid, kind="text")
        return tid

    def emit_svg(self, x, parent_fig, prect, theme):
        props = {}
        fp = self.P(x["fillVar"], x["fill"], "fill", theme) if x["fill"] not in ("none", None) else None
        props["fill"] = fp if fp else "none"
        if x["stroke"] not in ("none", None):
            props.update(stroke=self.P(x["strokeVar"], x["stroke"], "stroke", theme), strokeWeight=round(x["strokeWidth"], 2), strokeAlign="center")
            if x["cap"] == "square": props["strokeCap"] = "square"
        r = x["rect"]
        sid = self.node("vector", parent_fig, name="Icon path", path=x["d"], props=props)
        cmd("node.set", ids=[sid], x=round(r["x"] - prect["x"], 2), y=round(r["y"] - prect["y"], 2), width=max(r["w"], 0.01), height=max(r["h"], 0.01))
        return sid

    def emit_select(self, x, parent_fig, prect, theme):
        r = x["rect"]; fam = family(x["font"])
        col = self.P(x["colorVar"], x["color"], "text", theme)
        tid = self.node("text", parent_fig, text=x["text"], name=x["text"], x=2 + x["padL"], y=0,
                        props={"fill": col, "fontFamily": fam, "fontStyle": FAMW.get(int(x["weight"]), "Regular"), "fontSize": x["size"]})
        h = tool("get_node", {"id": tid})["height"]
        cmd("node.set", ids=[tid], y=round((r["h"] - h) / 2, 2))
        self.node("vector", parent_fig, name="Chevron", path="M0 0 L4 4 L8 0", x=round(r["w"] - 2 - 16, 2), y=round(r["h"] / 2 - 2, 2),
                  props={"fills": [], "stroke": col, "strokeWeight": 1.5})
        return tid

# ---------------------------------------------------------------- boards
PAGE = CFG["page"]
pid = cmd("page.add", name=PAGE)["id"]
cmd("page.select", id=pid)
cmd("page.setBackground", id=pid, color="#0B0720")
summary = []
for bd in CFG["boards"]:
    key, title = bd["key"], bd["label"]
    items = json.load(open(os.path.join(EXT, key + ".json")))
    root = items[0]
    rv = root.get("rootVars") or ""
    acc = re.search(r"--accent:\s*(#[0-9A-Fa-f]{6})", rv); bgc = re.search(r"--bg:\s*(#[0-9A-Fa-f]{6})", rv)
    theme = "accord"
    if acc and bgc:
        theme = next(t for t in THEMES if CTOK["accent"][t].upper() == acc[1].upper() and CTOK["bg"][t].upper() == bgc[1].upper())
    b = Board(items, theme)
    b.assign_ctx(0, theme)
    bx, by = bd["at"]
    W, H = root["rect"]["w"], root["rect"]["h"]
    cap = tool("create_node", {"type": "text", "text": f"{title}  ·  {'all seven' if bd.get('allThemes') else THEMES[theme]}", "x": bx, "y": by - 44,
                               "props": {"fill": "#C3B9F0", "fontFamily": "Barlow", "fontStyle": "SemiBold", "fontSize": 20}, "select": False})["id"]
    board = tool("create_node", {"type": "frame", "name": title, "x": bx, "y": by, "width": W, "height": H,
                                 "props": {"fill": {"$var": VID["color/bg"]}, "clip": True}, "select": False})["id"]
    cmd("variable.setMode", ids=[board], collection=THEME_COLL, mode=THEMES[theme])
    for kid in b.kids.get(0, []):
        b.emit(kid, board, root["rect"])
    tool("screenshot", {"ids": [board], "scale": 1, "maxSize": 6000}, png=os.path.join(SHOTS, f"{key}.png"))
    summary.append((key, THEMES[theme], len(items), b.stats))
    print(key, THEMES[theme], b.stats, flush=True)

cmd("page.select", id=cmd("page.list")[0]["id"])
print(json.dumps(tool("save_file", {"path": FILE})))
print(cmd("text.missingFonts"))
