#!/usr/bin/env python3
"""Add a "Components" page to the FigCraft file and link the redesign boards to it.

usage: build_components.py <in.figcraft> <out.figcraft> <fonts dir> [log.json]

Pass 1 builds the small components (badges, tags, buttons, nav links...) from one
occurrence each and replaces every matching occurrence on the redesign pages with an
instance: same position and size, with the original's text, colour bindings and
nested sizes carried over as overrides. Pass 2 does the same for composites (glossary
card, header), whose occurrences by then already hold pass-1 instances.

Instance sublayers can't be moved, only resized, so every component with
content-dependent layout gets auto layout. Main-only wrapper frames are named with a
leading "_" and are skipped when pairing an occurrence with its instance.

Each swap is checked before the original is deleted: every text layer's page bounds
(x, y, height) in the instance must be within TOL px of the original's. Swaps that
fail the structure match are skipped and logged.
"""
import sys, os, json, zipfile, re, collections, time, math
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from fc import FC

TOL = 1.5
REDESIGN = ('Live', 'Schedule', 'Standings', 'Team', 'Leaders', 'Player', 'Game', 'Replay')
FIELDS = ["sizing", "type", "name", "characters", "fontStyle", "textAlign", "boundVariables", "fills", "strokes", "width", "height",
          "x", "y", "mainComponent", "visible", "textAutoResize", "absoluteBounds"]
VAR_BG, VAR_TEXT, VAR_MUTED, VAR_LINK, VAR_LINE = "VariableID:1", "VariableID:6", "VariableID:7", "VariableID:12", "VariableID:5"


# ---------------------------------------------------------------- original document
class Doc:
    def __init__(s, path):
        with zipfile.ZipFile(path) as z:
            s.d = json.loads(z.read('document.json'))
        s.N = {int(k): v for k, v in s.d['nodes'].items()}
        s.VN = {v['id']: v['name'] for v in s.d['variables']['variables']}
        s._sig = {}

    def page(s, i):
        while s.N[i]['type'] != 'page': i = s.N[i]['parent']
        return s.N[i]['name'].split()[0]

    def kind(s, i): return s.N[i]['name'].split(' · ')[0].split(' ')[0]
    def kids(s, i): return s.N[i].get('children', [])
    def fillvar(s, i): return s.VN.get((s.N[i].get('bound') or {}).get('fill'))
    def parentkind(s, i): return s.kind(s.N[i]['parent'])
    def text(s, i):
        for c in s.kids(i):
            if s.N[c]['type'] == 'text': return s.N[c]['characters']
        return ''
    def box(s, i):
        n = s.N[i]; t = n.get('transform') or [1, 0, 0, 1, 0, 0]
        return t[4], t[5], n['width'], n['height']

    def sig(s, i):
        """Structure signature: element kinds, text fonts and vector names; no text, no colours."""
        if i in s._sig: return s._sig[i]
        n = s.N[i]
        if n['type'] == 'text':
            st = n.get('style') or {}
            r = f"T{st.get('font_family', '')[:3]}{st.get('font_style', '')[:2]}{st.get('font_size')}"
        elif n['type'] == 'vector': r = 'V' + n['name'][:4]
        else: r = s.kind(i) + '(' + ','.join(s.sig(c) for c in s.kids(i)) + ')'
        s._sig[i] = r
        return r


TONE = {'color/accent': 'Accent', 'color/accent-2': 'Accent 2', 'color/text': 'Inverse', 'color/raised': 'Muted', None: 'Muted'}
BADGE = {11: '48×30', 12: '48×28', 13: '52×30', 14: '56×34', 15: '60×36', 17: '68×42', 20: '72×50', 26: '96×64'}
CHIP = {13: '28', 14: '26', 15: '30', 16: '32', 20: '40'}


def game_card_kind(D, i, sg):
    """Live and Schedule game cards: cut frame, status header, two team rows."""
    if not re.match(r'(a|article)\(VShap,VCut ,div\(span\(VShap,VCut ,TJetBo12\.0\)', sg): return None
    if D.page(i) not in ('Live', 'Schedule') or D.N[i]['height'] < 200: return None
    if 'VDash,VDash' in sg: return 'Live'
    if sg.startswith('a('): return 'Live final'
    return 'Schedule played' if 'TBunRe34' in sg else 'Schedule upcoming'


def bar_kind(D, i):
    k = D.kids(i); B = {j: D.box(j) for j in k}
    if len(k) == 1: return 'Style=Plain'
    marker = min(k, key=lambda j: B[j][2]); fill = next(j for j in k if j != marker)
    mx = B[marker][0] + B[marker][2] / 2
    if B[fill][0] < .5: return 'Style=Marker'
    return 'Style=Diverging up' if abs(B[fill][0] - mx) < 1.5 else 'Style=Diverging down'


TAB_STATE = {'color/accent': 'Active'}


def new_family(D, i, n, sg, k, pk, txt):
    """Families added after the first pass of components. Returns (family, variant) or None."""
    pg = D.page(i)
    if k == 'span' and n['height'] <= 14 and 1 <= len(D.kids(i)) <= 2 and all(
            D.N[c]['type'] == 'frame' and not D.kids(c) for c in D.kids(i)):
        return 'Rating bar', bar_kind(D, i)
    if sg == 'button(VShap,VCut ,TJetBo10.0,TBunRe19.0)':
        sh = D.kids(i)[0]; f = D.fillvar(sh); st = D.VN.get((D.N[sh].get('bound') or {}).get('stroke'))
        state = 'Selected' if f == 'color/accent' else 'Up next' if st == 'color/accent-2' else 'Played' if f == 'color/raised' else 'Upcoming'
        return 'Game-day button', f'State={state}'
    if sg == 'button(VShap,VCut ,TBunRe17.0)': return 'Team button', ''
    if sg == 'button(VShap,VCut ,TJetBo12.0,TBarSe14.0)':
        return 'Category tab', f"State={TAB_STATE.get(D.fillvar(D.kids(i)[0]), 'Default')}"
    if sg == 'li(TBunRe13.0,TBarSe15.0,TJetBo11.0,TBunRe15.0)': return 'Leader mini row', ''
    if sg == 'div(TBarBo15.0,TJetBo11.0,TBunRe30.0)': return 'Stat tile', 'Style=Season'
    if re.fullmatch(r'label\(TJetBo12\.0,select\(TBarSe1[45]\.0,VChev\)\)', sg): return 'Select field', ''
    if sg.startswith('a(VShap,VCut ,TJetBo11.0,TJetBo11.0,') and pg in ('Player', 'Schedule'):
        kind = 'Player' if pg == 'Player' else ('Team result' if 'TBunRe18' in sg else 'Team upcoming')
        return 'Game-log card', f"Kind={kind}, Size={'Desktop' if n['width'] > 130 else 'Mobile'}"
    if sg == 'a(VShap,VCut ,span(VShap,VCut ,TJetBo12.0),TBarSe17.0)': return 'Highlight card', ''
    if sg == 'li(span(VShap,VCut ,TBunRe13.0),TBarBo14.0,span(VShap,VCut ,TBunRe13.0),TBarMe14.0)': return 'Matchup chip', ''
    div = 'Divider=Yes' if n.get('strokes') else 'Divider=No'  # list items after the first have a top rule
    if sg == 'li(Vspan,TBunRe16.0,span(TJetBo10.0),p(TBarSe15.0),button(TBunRe16.0))':
        w = n['width']
        return 'Ability item', f"Size={'Desktop list' if w > 450 else 'Desktop grid' if w > 380 else 'Mobile'}, {div}"
    if sg == 'div(TBarBo16.0,TBarMe13.0,span(span(),span()),TJetBo12.0,TBunRe26.0)':
        return 'Rating row', f"Size={'Desktop' if n['width'] > 500 else 'Mobile'}, {div}"
    if re.fullmatch(r'li\(TBunRe16\.0,span\(VShap,VCut ,TBunRe1[24]\.0\),a\(TBarBo17\.0\),TBunRe20\.0,span\(span\(\)\)\)', sg):
        return 'Leader row', f"Size={'Desktop' if n['width'] > 500 else 'Mobile'}"
    if sg.startswith('article(VShap,VCut ,div(TBarBo16.0,TJetBo12.0),'): return 'Leader card', ''
    return None


def families(D):
    """{family: {variant name: [occurrence ids]}} over the redesign pages."""
    out = collections.defaultdict(lambda: collections.defaultdict(list))
    for i, n in D.N.items():
        if n['type'] != 'frame' or D.page(i) not in REDESIGN: continue
        sg, k, pk, txt = D.sig(i), D.kind(i), D.parentkind(i), D.text(i)
        add = lambda f, v: out[f][v].append(i)
        if (v := new_family(D, i, n, sg, k, pk, txt)):
            add(*v); continue
        if m := re.fullmatch(r'a\(VIcon,VIcon,VIcon,TBunRe(\d+)\.0\)', sg):
            add('Logo', {'22': 'Size=Desktop', '18': 'Size=Mobile'}[m[1]]); continue
        if pk == 'nav' and k == 'a' and (m := re.fullmatch(r'a\((VShap,VCut ,)?TBar(Se|Bo)(\d+)\.0\)', sg)):
            add('Nav link', f"Size={'Desktop' if m[3] == '16' else 'Mobile'}, State={'Active' if m[1] else 'Default'}"); continue
        if m := re.fullmatch(r'select\(TBarSe(1[45])\.0,VChev\)', sg):
            add('Select', {'15': 'Size=Default', '14': 'Size=Compact'}[m[1]]); continue
        if sg == 'div(VHaza)':
            add('Hazard stripes', f"Width={'Desktop' if n['width'] > 1000 else 'Mobile'}"); continue
        if m := re.fullmatch(r'span\(VShap,VCut ,TBunRe(\d+)\.0\)', sg):
            f = int(m[1])
            if re.fullmatch(r'[A-Z]{3}', txt) and f in BADGE:
                outl = f in (13, 17) and D.box(D.kids(i)[1])[0] > .5  # inset cut mask: the outlined style
                add('Team badge', f"Size={BADGE[f]}{' outlined' if outl else ''}")
            elif re.fullmatch(r'T?\d+', txt) and f in CHIP: add('Number chip', f"Size={CHIP[f]}")
            continue
        if sg == 'span(VShap,VCut ,TJetBo12.0)':
            if round(n['height']) == 22:  # Around-the-League ticker: tighter tracking, 22px
                add('Highlight tag', f"State={'Final' if D.fillvar(D.kids(i)[0]) == 'color/accent-2' else 'In progress'}")
            else:
                add('Status tag', f"Tone={'Plain' if txt == 'SCHEDULED' else TONE[D.fillvar(D.kids(i)[0])]}")
            continue
        if m := re.fullmatch(r'(?:span|dt)\(TJetBo(1[01])\.0\)', sg):  # dt: the Game page's W / L / HR chips
            add('Mono tag', {'11': 'Size=Default', '10': 'Size=Small'}[m[1]]); continue
        if sg == 'span(TBarBo13.0)': add('Ability tag', ''); continue
        if sg == 'span(VShap,VCut ,TJetBo13.0)': add('Pill', f"Tone={TONE[D.fillvar(D.kids(i)[0])]}"); continue
        if sg == 'button(VShap,VCut ,TBarBo15.0)':
            add('Toggle button', f"State={'Active' if D.fillvar(D.kids(i)[0]) == 'color/accent' else 'Default'}"); continue
        if sg == 'button(TBarSe14.0)': add('Ghost button', ''); continue
        if pk != 'nav' and re.fullmatch(r'(a|span)\(VShap,VCut ,TBarBo1[56]\.0\)|button\(VShap,VCut ,TBarBo16\.0\)', sg):  # button: Replay's Play
            add('Primary button', {38: 'Size=Small', 44: 'Size=Medium', 48: 'Size=Large'}[round(n['height'])]); continue
        if sg == 'a(TBarBo15.0)': add('Text link', 'Style=Outlined' if n.get('strokes') else 'Style=Plain'); continue
        if sg == 'h2(Vspan,TBunRe20.0)':
            add('Section title', f"Line height={round(D.N[D.kids(i)[1]]['height'])}"); continue
        if (m := re.fullmatch(r'h1\(TBunRe(\d+)\.0\)', sg)) and n['name'].startswith('h1 · ') and 'Faction' not in n['name']:
            pt = {'64': 'Size=Desktop', '44': 'Size=Mobile large', '40': 'Size=Mobile'}.get(m[1])
            if pt: add('Page title', pt)  # other sizes (Replay's 26px game title) aren't page titles
            continue
        if m := re.fullmatch(r'div\(TBunRe(\d+)\.0,TBarSe1[23]\.0(,TJetBo10\.0)?\)', sg):
            add('Stat tile', {'22': 'Style=Compact', '24': 'Style=Abbreviated', '28': 'Style=Highlight', '30': 'Style=Highlight large'}[m[1]]); continue
        if k == 'footer':
            add('Footer', 'Layout=Desktop' if n['width'] > 1000 else ('Layout=Mobile' if len(D.kids(i)) == 3 else 'Layout=Mobile wrapped')); continue
        if sg == 'div(TBarBo16.0,span(TJetBo11.0),TBarMe15.0)': add('Glossary card', ''); continue
        if k == 'header': add('Header', 'Layout=Desktop' if n['width'] > 1000 else 'Layout=Mobile'); continue
        if (gk := game_card_kind(D, i, sg)):
            add('Game card', f"Kind={gk}, Size={'Desktop' if n['width'] > 380 else 'Mobile'}"); continue
    return out


# ---------------------------------------------------------------- page copy
GROUPS = [
    ('Navigation and chrome', ['Header', 'Logo', 'Nav link', 'Select', 'Select field', 'Hazard stripes', 'Footer']),
    ('Titles', ['Page title', 'Section title']),
    ('Buttons and links', ['Toggle button', 'Primary button', 'Ghost button', 'Text link', 'Game-day button', 'Team button', 'Category tab']),
    ('Badges and tags', ['Team badge', 'Number chip', 'Status tag', 'Highlight tag', 'Pill', 'Mono tag', 'Ability tag']),
    ('Bars and rows', ['Rating bar', 'Rating row', 'Leader row', 'Leader mini row']),
    ('Cards and tiles', ['Game card', 'Game-log card', 'Highlight card', 'Matchup chip', 'Leader card', 'Ability item', 'Stat tile', 'Glossary card']),
]
ABOUT = {
    'Header': 'App header: logo, main nav and theme select. Desktop is one row; mobile puts the nav on a second, scrolling row.',
    'Logo': 'Diamond mark and wordmark, linking home.',
    'Nav link': 'Main-nav item. Active is the current page: accent fill with a cut corner.',
    'Select': 'Native select with a chevron. Default for the season and sort pickers; Compact for the mobile theme picker.',
    'Hazard stripes': 'The 10px hazard band under the header.',
    'Footer': 'League footer: house name and slogan. Mobile wrapped is the same footer when the slogan runs onto a second line.',
    'Page title': 'Page heading with the hard h1 shadow.',
    'Section title': 'Section heading with the accent-2 diamond. The Live page uses a 26px line height, the other pages 24px.',
    'Toggle button': 'Segmented view switch (By game-day / By team, league tabs, Lineup / Stats). Active is the selected view.',
    'Primary button': 'Solid call to action with a cut corner (Box score / Replay, View schedule).',
    'Ghost button': 'Outline button for secondary actions (Hide, Show all, Mute announcements).',
    'Text link': 'Link in bold caps. Outlined for Box score, Matchup and ← Leaders; Plain for Full leaderboard →.',
    'Team badge': 'Team code on its team colour. Bind Shape to team/<code>/fill and the code to team/<code>/text.',
    'Number chip': 'Rank and batting-order number.',
    'Status tag': 'Game and leader state: Accent = live, Accent 2 = next up / leader, Inverse = final, Plain = scheduled.',
    'Highlight tag': 'Score line on an Around the League highlight card. Final has the accent-2 fill; In progress is muted text only.',
    'Pill': 'Small cut-corner pill: streaks (Accent 2 = win, Muted = loss) and stat-category chips (Accent).',
    'Mono tag': 'Stat abbreviation and event chip in JetBrains Mono.',
    'Ability tag': 'Player ability, outlined in accent 2.',
    'Stat tile': 'Number with a label. Abbreviated adds the stat code; Highlight is the team and player header tile; Season puts the label and code left of a big number.',
    'Game card': 'Game on the Live and Schedule pages: status header, two team rows (the leader or winner in bold), then the situation and play-by-play (Live), play-by-play with Box score / Replay (Live final), or the box-score and replay links / first pitch (Schedule).',
    'Select field': 'Mono label next to a Select (Season, Sort, Theme).',
    'Game-day button': 'Day picker on the Schedule page: Played, Selected, Up next (accent-2 outline) or Upcoming.',
    'Team button': 'Team picker on the Schedule page: a big team badge as a button; the selected team gets an outline.',
    'Category tab': 'Stat-category switch on mobile Leaders: code and name. Active is the selected category.',
    'Rating bar': 'Thin bar. Plain is a progress bar; Marker adds the league-average tick; Diverging grows up or down from the centre tick (run differential). The fill width is per instance.',
    'Rating row': 'Player rating: name and blurb, the bar with its verdict, the 1-100 number.',
    'Leader row': 'Leaderboard row: rank, team badge, player, value, and a bar under it.',
    'Leader mini row': 'Runner-up row inside a leader card: rank, player, team code, value.',
    'Game-log card': 'One game in a log. Player has the line and up to three event chips (the second and third are optional layers); Team result and Team upcoming are the Schedule by-team tiles.',
    'Highlight card': 'Around the League card: highlight tag over the call.',
    'Matchup chip': 'Next game-day matchup: away badge, at, home badge, first pitch.',
    'Leader card': 'Category leader card: category header, the leader, two runners-up and Top 10.',
    'Ability item': 'Ability on the player page: diamond, name and kind tag, effect, and the story button.',
    'Glossary card': '"Reading this page" card: term, abbreviation tag and explanation.',
}


class Builder:
    def __init__(s, fc, D, log):
        s.fc, s.D, s.log = fc, D, log
        s.created = []
        s.parent_of = {i: n['parent'] for i, n in D.N.items() if 'parent' in n}

    # --- small helpers
    def cmd(s, command, **p): return s.fc.cmd(command, **p)
    def batch(s, cmds, cont=False):
        if not cmds: return []
        args = {'commands': cmds}
        if cont: args['onError'] = 'continue'
        return s.fc.tool('batch', args)
    def get(s, i, depth=10): return s.fc.tool('get_node', {'id': i, 'depth': depth, 'fields': FIELDS})
    # live reads: pass-2 sources hold pass-1 instances, so the original JSON ids are stale there
    def kids(s, i): return [c['id'] for c in s.fc.tool('get_node', {'id': i, 'depth': 1, 'fields': ['type']}).get('children', [])]
    def box(s, i):
        n = s.fc.tool('get_node', {'id': i, 'depth': 0, 'fields': ['x', 'y', 'width', 'height']})
        return n['x'], n['y'], n['width'], n['height']
    def lname(s, i): return s.fc.tool('get_node', {'id': i, 'depth': 0, 'fields': ['name']})['name']
    def ltype(s, i): return s.fc.tool('get_node', {'id': i, 'depth': 0, 'fields': ['type']})['type']

    # --- page scaffold
    def scaffold(s, F):
        pg = s.cmd('page.add', name='Components')['id']
        s.cmd('page.move', id=pg, index=5)
        s.cmd('page.select', id=pg)
        s.page = pg
        root = s.cmd('frame.create', parent=pg, x=0, y=0, width=1680, height=400, name='Components')['id']
        s.cmd('node.set', ids=[root], layout='vertical', padding=40, gap=22, sizingV='hug', fill={'$var': VAR_BG}, clip=False)
        s.root = root
        s.text(root, 'Components', 'Display/display-lg', VAR_TEXT)
        s.text(root, 'Pieces reused across the redesign pages. The boards use instances of these, so a change here '
                     'reaches every page. Colours are bound to the Theme variables: each board picks its faction with '
                     'its Theme mode, and instances follow it.', 'Text/body-sm', VAR_MUTED, width=1200)
        s.slots = {}
        for title, fams in GROUPS:
            s.text(root, title, 'Display/section', VAR_LINK)
            for f in fams:
                if not F[f]: continue
                blk = s.cmd('frame.create', parent=root, width=1600, height=10, name=f)['id']
                s.cmd('node.set', ids=[blk], layout='vertical', gap=8, sizingV='hug', fill='none', clip=False)
                s.text(blk, f.upper(), 'Mono/label', VAR_TEXT)
                ids = [i for v in F[f].values() for i in v]
                pages = sorted({s.D.page(i) for i in ids}, key=REDESIGN.index)
                vs = sorted(v for v in F[f] if v)
                variants = f"  Variants: {' · '.join(vs)}." if vs else ''
                s.text(blk, f"{ABOUT[f]}{variants}  Used on {', '.join(pages)} ({len(ids)} instances).", 'Text/body-sm', VAR_MUTED, width=1200)
                s.slots[f] = blk

    def text(s, parent, chars, style, var, width=None):
        p = dict(parent=parent, text=chars, x=0, y=0)
        if width: p['width'] = width
        t = s.cmd('text.create', **p)['id']
        s.cmd('style.apply', ids=[t], style=style)
        s.cmd('variable.bind', ids=[t], field='fill', variable=var)
        if width: s.cmd('node.set', ids=[t], textAutoResize='height')
        return t

    # --- building one main component from an occurrence
    def make_main(s, fam, variant, src):
        D = s.D
        r = s.cmd('edit.duplicate', ids=[src], map=True)
        M = {int(k): v for k, v in r['map'].items()}
        c = M[src]
        s.cmd('node.reparent', ids=[c], parent=s.page)
        s.cmd('component.create', ids=[c])
        s.cmd('node.set', ids=[c], name=variant or fam, x=0, y=0)
        CONF[fam](s, c, M, src, variant)
        return c

    def vectors_absolute(s, M, src):
        """Shape / mask vectors: out of the auto layout, scaled with the frame."""
        D = s.D
        vs = [k for k in s.kids(src) if s.ltype(k) == 'VECTOR' and s.lname(k) in ('Shape', 'Cut mask')]
        if vs: s.cmd('node.set', ids=[M[k] for k in vs], absolute=True)
        return vs

    def vectors_restore(s, M, vs):
        for k in vs:
            x, y, w, h = s.box(k)
            s.cmd('node.set', ids=[M[k]], x=x, y=y, width=w, height=h, constraints={'horizontal': 'leftRight', 'vertical': 'topBottom'})

    def layout(s, c, **p):
        p.setdefault('strokesIncluded', False)
        p.setdefault('sizingH', 'fixed'); p.setdefault('sizingV', 'fixed')
        s.cmd('node.set', ids=[c], **p)

    def wrap_row(s, parent, members, index, **p):
        """Main-only wrapper (named _row) around some children, so they flow on one line."""
        row = s.cmd('frame.create', parent=parent, width=10, height=10, name='_row')['id']
        s.cmd('node.set', ids=[row], fill='none', clip=False, layout='horizontal', **p)
        for j, m in enumerate(members):
            s.cmd('node.reparent', ids=[m], parent=row, index=j)
        s.cmd('node.reparent', ids=[row], parent=parent, index=index)
        return row

    def D_parent(s, i):
        return s.parent_of[i]

    def grow(s, parent, below, d, skip=()):
        """Move parent's children that start at or below `below` down by d, then grow parent by d and repeat
        one level up, until the board frame (a direct child of the page)."""
        while True:
            n = s.fc.tool('get_node', {'id': parent, 'depth': 1, 'fields': ['type', 'y', 'height', 'name']})
            for c in n.get('children', []):
                if c['id'] in skip: continue
                if c['y'] >= below - .5:
                    s.cmd('node.set', ids=[c['id']], y=c['y'] + d)
                elif c['y'] <= .5 and abs(c['height'] - n['height']) < .5:  # full-height backdrop
                    s.cmd('node.set', ids=[c['id']], height=c['height'] + d)
            s.cmd('node.set', ids=[parent], height=n['height'] + d)
            up = s.parent_of.get(parent)
            if up is None or s.D.N.get(up, {}).get('type') == 'page': return
            below, skip, parent = n['y'] + n['height'], (), up

    def wrapper(s, parent, index, members=(), name='_row', **p):
        """Main-only frame (name starts with _), optionally around some existing children."""
        f = s.cmd('frame.create', parent=parent, width=10, height=10, name=name)['id']
        p.setdefault('strokesIncluded', False)
        if p.get('layout'): p.setdefault('sizingH', 'hug'); p.setdefault('sizingV', 'hug')
        s.cmd('node.set', ids=[f], fill='none', clip=False, **p)
        for j, m in enumerate(members):
            s.cmd('node.reparent', ids=[m], parent=f, index=j)
        s.cmd('node.reparent', ids=[f], parent=parent, index=index)
        return f

    def build_family(s, fam, variants):
        mains = {}
        x, widest = 0, 0
        for v, occ in sorted(variants.items()):
            src = PICK[fam](s.D, v, occ) if fam in PICK else SOURCE.get((fam, v), occ[0])
            c = s.make_main(fam, v, src)
            s.cmd('node.set', ids=[c], x=x, y=0)
            w = s.box(src)[2]
            x += w + 40; widest = max(widest, w)
            mains[v] = c
        if len(mains) > 1:
            st = s.cmd('component.combineVariants', ids=list(mains.values()))['id']
            s.cmd('node.set', ids=[st], name=fam)
            holder = st
        else:
            holder = next(iter(mains.values()))
        s.cmd('node.reparent', ids=[holder], parent=s.slots[fam])
        if len(mains) > 1:
            # one wide variant (header, footer, stripes): stack; many narrow ones: wrap rows at the page width
            p = dict(gap=24, padding=24, crossAlign='min', sizingV='hug', fill='none', stroke={'$var': VAR_LINE},
                     strokeWeight=1, dashes=[6, 4])
            if widest > 800: p.update(layout='vertical', sizingH='hug')
            elif x > 1500: p.update(layout='horizontal', wrap=True, crossGap=24, sizingH='fixed', width=1600)
            else: p.update(layout='horizontal', sizingH='hug')
            s.cmd('node.set', ids=[holder], **p)
        return mains

    # --- replacing occurrences
    def flatten(s, kids):
        out = []
        for k in kids or []:
            if k['type'] == 'FRAME' and k['name'].startswith('_'): out += s.flatten(k.get('children'))
            else: out.append(k)
        return out

    def paint_cmds(s, o, m, field, plural, cmds):
        ob = (o.get('boundVariables') or {}).get(field)
        mb = (m.get('boundVariables') or {}).get(field)
        if ob:
            if ob != mb: cmds.append({'command': 'variable.bind', 'params': {'ids': [m['id']], 'field': field, 'variable': ob}})
        elif o.get(plural):
            if mb or json.dumps(o.get(plural)) != json.dumps(m.get(plural)):
                cmds.append({'command': 'node.set', 'params': {'ids': [m['id']], plural: o[plural]}})
        elif m.get(plural):
            cmds.append({'command': 'node.set', 'params': {'ids': [m['id']], field: 'none'}})

    def walk(s, o, m, cmds, top=False, fixed=False):
        """Queue the overrides that make instance subtree m look like original subtree o.
        Under a main layer named '!…' only text, paint and visibility carry over: its sizes are the main's."""
        if o['type'] == 'INSTANCE' and m['type'] == 'INSTANCE' and o.get('mainComponent') != m.get('mainComponent'):
            s.batch(cmds); cmds.clear()
            s.cmd('instance.swap', ids=[m['id']], component=o['mainComponent'])
            m = s.get(m['id'])
        if o['type'] != m['type'] and not top: return f"type {o['type']} vs {m['type']} at {o['name']!r}"
        fixed = fixed or m['name'].startswith('!')
        if not top and not fixed and o['type'] in ('FRAME', 'INSTANCE') and (abs(o['width'] - m['width']) > .5 or abs(o['height'] - m['height']) > .5):
            cmds.append({'command': 'node.set', 'params': {'ids': [m['id']], 'width': o['width'], 'height': o['height']}})
        if not (o.get('children') or m.get('children')) or o['type'] == 'TEXT':
            s.pairs.append((o, m['id'], fixed))
        if o['type'] == 'TEXT':
            p = {}
            if o['characters'] != m['characters']: p['characters'] = o['characters']
            if o.get('fontStyle') != m.get('fontStyle'): p['fontStyle'] = o['fontStyle']
            if fixed or m.get('textAlign') in ('right', 'center') and m.get('textAutoResize') != 'widthAndHeight' or m.get('sizing', {}).get('horizontal') == 'fill':
                pass  # width comes from the layout
            elif o.get('textAutoResize') != m.get('textAutoResize'):
                p['textAutoResize'] = o['textAutoResize']
                if o['textAutoResize'] != 'widthAndHeight': p['width'] = o['width']
            elif m.get('textAutoResize') == 'widthAndHeight' and abs(o['height'] - m['height']) > 1:
                p['width'] = o['width']; p['textAutoResize'] = 'height'
            if p: cmds.append({'command': 'node.set', 'params': {'ids': [m['id']], **p}})
        s.paint_cmds(o, m, 'fill', 'fills', cmds)
        s.paint_cmds(o, m, 'stroke', 'strokes', cmds)
        if o.get('visible', True) != m.get('visible', True):
            cmds.append({'command': 'node.set', 'params': {'ids': [m['id']], 'visible': o.get('visible', True)}})
        oc, mc = s.flatten(o.get('children')), s.flatten(m.get('children'))
        opt = [x for x in mc if x['name'].startswith('?')]  # optional layers: hidden unless the original has them
        if opt and 0 < len(mc) - len(oc) <= len(opt):
            drop = {x['id'] for x in opt[len(opt) - (len(mc) - len(oc)):]}  # the last ones go first
            for x in opt:
                if x['id'] in drop and x.get('visible', True):
                    cmds.append({'command': 'node.set', 'params': {'ids': [x['id']], 'visible': False}})
            mc = [x for x in mc if x['id'] not in drop]
        if len(oc) != len(mc): return f"{len(oc)} vs {len(mc)} children at {o['name']!r}"
        for a, b in zip(oc, mc):
            err = s.walk(a, b, cmds, fixed=fixed)
            if err: return err
        return None

    def leaves(s, n, out=None):
        out = [] if out is None else out
        if not n.get('visible', True): return out
        kids = s.flatten(n.get('children'))
        if not kids or n['type'] == 'TEXT': out.append(n)
        for c in kids: s.leaves(c, out)
        return out

    def texts(s, n, out=None):
        out = [] if out is None else out
        if not n.get('visible', True): return out
        if n['type'] == 'TEXT': out.append(n)
        for c in s.flatten(n.get('children')): s.texts(c, out)
        return out

    def replace(s, fam, o_id, main):
        D = s.D
        P = D.N[o_id]['parent']
        sib = [c['id'] for c in s.fc.tool('get_node', {'id': P, 'depth': 1, 'fields': ['name']})['children']]
        idx = sib.index(o_id)
        o = s.get(o_id)
        if fam in OCC_FILTER: OCC_FILTER[fam](o)
        r = s.batch([
            {'command': 'instance.create', 'as': 'i', 'params': {'component': main, 'parent': P}},
            {'command': 'node.set', 'params': {'ids': [{'$ref': 'i'}], 'x': o['x'], 'y': o['y'], 'width': o['width'], 'height': o['height'], 'name': fam}},
            {'command': 'node.reparent', 'params': {'ids': [{'$ref': 'i'}], 'parent': P, 'index': idx}},
        ])
        iid = r[0]['id']
        cmds, s.pairs = [], []
        err = s.walk(o, s.get(iid), cmds, top=True)
        if not err:
            res = s.batch(cmds, cont=True)
            bad = [x for x in res if not x.get('ok', True)]
            if bad: err = f"override failed: {bad[0].get('error')}"
        if not err:
            now = {t['id']: t for t in s.leaves(s.get(iid))}
            dev, worst = 0.0, ''
            for a, bid, fixed in s.pairs:
                b = now.get(bid)
                if fixed or b is None or not a.get('visible', True): continue
                A, B = a['absoluteBounds'], b['absoluteBounds']
                al = b.get('textAlign') if b['type'] == 'TEXT' else None
                if al == 'right': dx = abs(A['x'] + A['width'] - B['x'] - B['width'])
                elif al == 'center': dx = abs(A['x'] + A['width'] / 2 - B['x'] - B['width'] / 2)
                else: dx = abs(A['x'] - B['x'])
                d = max(dx, abs(A['y'] - B['y']), abs(A['height'] - B['height']))
                if b['type'] != 'TEXT': d = max(d, abs(A['width'] - B['width']))
                if d > dev:
                    dev = d
                    worst = (f"{(a.get('characters') or a['name'])[:24]!r} at {A['x'] - o['absoluteBounds']['x']:.1f},{A['y'] - o['absoluteBounds']['y']:.1f} {A['width']:.1f}x{A['height']:.1f}"
                             f" -> {B['x'] - o['absoluteBounds']['x']:.1f},{B['y'] - o['absoluteBounds']['y']:.1f} {B['width']:.1f}x{B['height']:.1f}")
            if dev > TOL: err = f"text off by {dev:.1f}px: {worst}"
            else: s.log['dev'].append(dev)
        if err:
            s.cmd('edit.delete', ids=[iid])
            s.log['skipped'].append({'family': fam, 'id': o_id, 'name': D.N[o_id]['name'], 'page': D.page(o_id), 'why': err})
            return False
        s.cmd('edit.delete', ids=[o_id])
        s.created.append(iid); s.parent_of[iid] = P
        return True


# ---------------------------------------------------------------- per-family main setup
def conf_none(b, c, M, src, v):
    pass

def conf_chip(b, c, M, src, v, main='center'):
    vs = b.vectors_absolute(M, src)
    b.layout(c, layout='horizontal', mainAlign=main, crossAlign='center', padding=0)
    b.vectors_restore(M, vs)

def conf_status(b, c, M, src, v):
    conf_chip(b, c, M, src, v, main='min' if v == 'Tone=Plain' else 'center')

def conf_text(b, c, M, src, v):
    b.layout(c, layout='horizontal', mainAlign='center', crossAlign='center', padding=0)

def conf_nav(b, c, M, src, v):
    (conf_chip if 'Active' in v else conf_text)(b, c, M, src, v)

def conf_select(b, c, M, src, v):
    D = b.D
    t, ch = b.kids(src)
    tx, _, _, _ = b.box(t); cx, _, cw, _ = b.box(ch)
    b.layout(c, layout='horizontal', mainAlign='spaceBetween', crossAlign='center',
             padding=[0, b.box(src)[2] - cx - cw, 0, tx])

def conf_stat(b, c, M, src, v):
    D = b.D
    k = b.kids(src)
    vx, vy, vw, vh = b.box(k[0]); lx, ly, lw, lh = b.box(k[1])
    b.layout(c, layout='vertical', mainAlign='min', crossAlign='min', padding=[vy, vx, 0, vx], gap=ly - (vy + vh))
    if len(k) == 3:
        ax, ay, aw, ah = b.box(k[2])
        row = b.wrap_row(c, [M[k[1]], M[k[2]]], 1, wrap=True, gap=round(ax - (lx + lw), 1), crossGap=2.4, crossAlign='max')
        b.cmd('node.set', ids=[row], sizingH='fill', sizingV='hug')

def conf_footer(b, c, M, src, v):
    D = b.D
    k = b.kids(src)
    x0, _, w0, _ = b.box(k[0]); x1, _, _, _ = b.box(k[1])
    b.layout(c, layout='horizontal', wrap=True, mainAlign='min', crossAlign='min',
             padding=[0, x0, 0, x0], gap=round(x1 - (x0 + w0), 1), crossGap=1)

def conf_glossary(b, c, M, src, v):
    D = b.D
    t, tag, body = b.kids(src)
    tx, ty, tw, th = b.box(t); gx, gy, gw, gh = b.box(tag); bx, by, bw, bh = b.box(body)
    b.layout(c, layout='vertical', mainAlign='min', crossAlign='min', padding=[ty, tx, 0, tx], gap=round(by - (ty + max(th, gh)), 1))
    b.wrap_row(c, [M[t], M[tag]], 0, gap=round(gx - (tx + tw), 1), crossAlign='center', sizingH='hug', sizingV='hug')
    b.cmd('node.set', ids=[M[body]], sizingH='fill', textAutoResize='height')

def conf_header(b, c, M, src, v):
    D = b.D
    if v == 'Layout=Desktop':
        logo, nav, label = b.kids(src)
        lx, ly, lw, _ = b.box(logo); nx, _, _, _ = b.box(nav)
        b.layout(c, layout='horizontal', mainAlign='min', crossAlign='min', padding=[ly, lx, 0, lx], gap=round(nx - (lx + lw), 1))
        b.cmd('node.set', ids=[M[nav]], sizingH='fill')
        links = b.kids(nav)
        g = b.box(links[1])[0] - (b.box(links[0])[0] + b.box(links[0])[2])
        b.cmd('node.set', ids=[M[nav]], layout='horizontal', gap=round(g, 1), padding=0, crossAlign='min', strokesIncluded=False)
    else:
        logo, label, nav = b.kids(src)
        lx, ly, _, _ = b.box(logo)
        b.cmd('node.set', ids=[M[nav]], absolute=True)
        b.layout(c, layout='horizontal', mainAlign='spaceBetween', crossAlign='min', padding=[ly, lx, 0, lx])
        x, y, w, h = b.box(nav)
        b.cmd('node.set', ids=[M[nav]], x=x, y=y, width=w, height=h, constraints={'horizontal': 'leftRight', 'vertical': 'top'})
        links = b.kids(nav)
        g = b.box(links[1])[0] - (b.box(links[0])[0] + b.box(links[0])[2])
        b.cmd('node.set', ids=[M[nav]], layout='horizontal', gap=round(g, 1), padding=[0, 0, 0, b.box(links[0])[0]],
              crossAlign='min', clip=True, strokesIncluded=False)
    if b.ltype(M[label]) == 'INSTANCE': return
    lk = b.kids(label)
    p = dict(layout='horizontal', crossAlign='center', padding=0, sizingH='hug', strokesIncluded=False)
    if len(lk) == 2:
        tx, _, tw, _ = b.box(lk[0]); sx, _, _, _ = b.box(lk[1])
        p['gap'] = round(sx - (tx + tw), 1)
    b.cmd('node.set', ids=[M[label]], **p)


def conf_game_card(b, c, M, src, v):
    """Vertical card: header, _body (_teams of two rows; live adds situation and people), then the
    play-by-play box or the footer. All gaps come from the source card."""
    kind = v.split(',')[0].split('=')[1]
    k = b.kids(src)
    B = {i: b.box(i) for i in k}
    header, rest = k[2], k[3:]
    hx, hy, hw, hh = B[header]
    vs = b.vectors_absolute(M, src)
    b.layout(c, layout='vertical', padding=[hy, hx, hy, hx], gap=0, crossAlign='min')
    b.vectors_restore(M, vs)
    # header: tag, [inning], venue at the right
    hk = b.kids(header); HB = {i: b.box(i) for i in hk}
    tx, ty, tw, th = HB[hk[0]]; vx, vy, vw, vh = HB[hk[-1]]
    gap = round(HB[hk[1]][0] - (tx + tw), 1) if len(hk) == 3 else 12
    b.cmd('node.set', ids=[M[header]], layout='horizontal', crossAlign='center', mainAlign='min', gap=gap,
          padding=[0, round(hw - (vx + vw), 1), 0, tx], strokesIncluded=False, sizingH='fill', sizingV='fixed')
    b.cmd('node.set', ids=[M[hk[-1]]], sizingH='fill', textAlign='right', textAutoResize='height')  # venue, right
    if len(hk) == 3 and kind == 'Live final':
        b.cmd('node.set', ids=[M[hk[1]]], name='?Inning', visible=False)  # extra innings only
    # team rows: badge, name (fills), score
    per = 2 if kind == 'Schedule upcoming' else 3
    rows, after = [rest[:per], rest[per:2 * per]], rest[2 * per:]
    top = lambda ids: min(B[i][1] for i in ids)
    bot = lambda ids: max(B[i][1] + B[i][3] for i in ids)
    pad = B[rows[0][0]][0] - hx
    last = after[-1]
    body = b.wrapper(c, 3, name='_body', layout='vertical', crossAlign='min', sizingH='fill', sizingV='hug')
    teams = b.wrapper(body, 0, name='_teams', layout='vertical', crossAlign='min', gap=round(top(rows[1]) - bot(rows[0]), 1),
                      sizingH='fill', sizingV='hug')
    for j, r in enumerate(rows):
        row = b.wrapper(teams, j, [M[i] for i in r], layout='horizontal', crossAlign='center',
                        gap=round(B[r[1]][0] - (B[r[0]][0] + B[r[0]][2]), 1))
        b.cmd('node.set', ids=[row], sizingH='fill', sizingV='hug')
        b.cmd('node.set', ids=[M[r[1]]], sizingH='fill', textAutoResize='height')
        if per == 3: b.cmd('node.set', ids=[M[r[2]]], textAlign='right', minWidth=30)
    end = bot(rows[1])
    if kind == 'Live':
        sit, atbat, aname, pitch, pname, n94, pitches = after[:7]
        g_ts = B[sit][1] - end
        g_sp = B[atbat][1] - (B[sit][1] + B[sit][3])
        b.cmd('node.set', ids=[teams], paddingBottom=round(g_ts - g_sp, 1))
        b.cmd('node.set', ids=[body], gap=round(g_sp, 1))
        b.cmd('node.reparent', ids=[M[sit]], parent=body, index=1)
        colgap = 16
        colw = round((B[sit][2] - colgap) / 2, 1)
        g = round(B[aname][1] - (B[atbat][1] + B[atbat][3]), 1)
        people = b.wrapper(body, 2, name='_people', layout='horizontal', crossAlign='min', gap=round(B[pitch][0] - B[atbat][0] - colw, 1))
        b.cmd('node.set', ids=[people], sizingH='fill', sizingV='hug')
        c1 = b.wrapper(people, 0, [M[atbat], M[aname]], name='_col', layout='vertical', gap=g, crossAlign='min')
        b.cmd('node.set', ids=[c1], width=colw, sizingH='fixed', sizingV='hug')
        c2 = b.wrapper(people, 1, [M[pitch], M[pname]], name='_col', layout='vertical', gap=g, crossAlign='min')
        b.cmd('node.set', ids=[c2], sizingH='fill', sizingV='hug')
        r94 = b.wrapper(c2, 2, [M[n94], M[pitches]], layout='horizontal', crossAlign='min',
                        gap=round(B[pitches][0] - (B[n94][0] + B[n94][2]), 1),
                        paddingTop=round(B[n94][1] - (B[pname][1] + B[pname][3]) - g, 1), sizingH='hug', sizingV='hug')
        b.cmd('node.set', ids=[M[aname], M[pname]], sizingH='fill', textAutoResize='height')
        end = max(bot([aname]), bot([pitches]))
    b.cmd('node.set', ids=[body], padding=[round(top(rows[0]) - (hy + hh), 1), pad, round(B[last][1] - end, 1), pad], sizingV='fill')
    b.cmd('node.reparent', ids=[M[last]], parent=c, index=4)
    b.cmd('node.set', ids=[M[last]], sizingH='fill')
    if kind.startswith('Live'):
        # Play-by-play, as implemented (GameTile.vue): the latest play only, in a box always three lines
        # tall with an ellipsis after the third. The designs' earlier play line is dropped.
        pk = b.kids(last); P = {i: b.box(i) for i in pk}
        label, prev, latest = pk[:3]
        lx = P[label][0]
        b.cmd('edit.delete', ids=[M[prev]])
        b.cmd('node.set', ids=[M[last]], name='!Play-by-play', layout='vertical', crossAlign='min', gap=8,
              strokesIncluded=False, padding=[18, lx, 22, lx], sizingV='hug')
        t = b.kids(latest)[0]
        lh = b.D.N[t]['style']['line_height']['value'] if t in b.D.N else 24
        b.cmd('node.set', ids=[M[latest]], name='Latest play', layout='vertical', sizingH='fill', sizingV='fixed',
              height=3 * lh, padding=0, strokesIncluded=False)
        b.cmd('node.set', ids=[M[t]], sizingH='fill', textAutoResize='height', maxLines=3)
        if len(pk) == 4:
            b.wrapper(M[last], 2, [M[pk[3]]], layout='horizontal', sizingH='hug', sizingV='hug', paddingTop=10)



def stack(*groups, cross='min', right_pad=None):
    """Conf for a frame laid out as a vertical stack of rows, measured from the source. Each group is a dict:
    ids (child indices), right (last item pushed right), fill (indices that fill the row), wrap (row wraps),
    optional (indices that become optional '?' layers), indent (row keeps its own left offset)."""
    def conf(b, c, M, src, v):
        k = b.kids(src); B = {i: b.box(i) for i in k}
        G = [dict(g, ids=[k[j] for j in g['ids'] if j < len(k)]) for g in groups]
        G = [g for g in G if g['ids']]
        allm = [i for g in G for i in g['ids']]
        left = min(B[i][0] for i in allm)
        W = b.box(src)[2]
        rp = right_pad if right_pad is not None else max(0, round(W - max(B[i][0] + B[i][2] for i in allm), 1))
        top = lambda ids: min(B[i][1] for i in ids)
        bot = lambda ids: max(B[i][1] + B[i][3] for i in ids)
        vs = b.vectors_absolute(M, src)
        b.layout(c, layout='vertical', padding=[round(top(G[0]['ids']), 1), rp, 0, round(left, 1)], gap=0, crossAlign=cross)
        b.vectors_restore(M, vs)
        prev = None
        for gi, g in enumerate(G):
            ids = g['ids']
            # within a row, members sharing a top edge are one line; wrapped members sit below
            gap = round(B[ids[1]][0] - (B[ids[0]][0] + B[ids[0]][2]), 1) if len(ids) > 1 else 0
            p = dict(layout='horizontal', crossAlign=g.get('align', 'center'), gap=max(gap, 0))
            if g.get('wrap'):
                low = [i for i in ids if B[i][1] > B[ids[0]][1] + B[ids[0]][3] / 2]
                p.update(wrap=True, crossGap=round(B[low[0]][1] - (B[ids[0]][1] + B[ids[0]][3]), 1) if low else 4)
            if gi: p['paddingTop'] = round(top(ids) - bot(prev), 1)
            if g.get('indent'):
                p['paddingLeft'] = round(min(B[i][0] for i in ids) - left, 1)
                p['paddingRight'] = round(max(0, (W - rp) - max(B[i][0] + B[i][2] for i in ids)), 1)
            row = b.wrapper(c, len(vs) + gi, [M[i] for i in ids], **p)
            full = g.get('right') or g.get('wrap') or g.get('fill') or cross != 'center'
            b.cmd('node.set', ids=[row], sizingH='fill' if full else 'hug', sizingV='hug')
            if g.get('right') and len(ids) > 1:
                last = ids[-1]
                if b.ltype(M[last]) == 'TEXT':
                    b.cmd('node.set', ids=[M[last]], sizingH='fill', textAlign='right', textAutoResize='height')
                else:
                    b.cmd('node.set', ids=[row], mainAlign='spaceBetween')
            for j in g.get('fill', []):
                t = M[k[j]]
                b.cmd('node.set', ids=[t], sizingH='fill', **({'textAutoResize': 'height'} if b.ltype(t) == 'TEXT' else {}))
            for j in g.get('optional', []):
                b.cmd('node.set', ids=[M[k[j]]], name='?' + b.lname(M[k[j]]))
            prev = ids
    return conf


def conf_bar(b, c, M, src, v):
    """Bars: the fill's width is an override. Diverging bars grow from the centre marker."""
    k = b.kids(src); B = {i: b.box(i) for i in k}
    W = b.box(src)[2]
    if len(k) == 1:
        b.cmd('node.set', ids=[M[k[0]]], constraints={'horizontal': 'left', 'vertical': 'scale'})
        return
    marker = min(k, key=lambda i: B[i][2]); fill = next(i for i in k if i != marker)
    mx = B[marker][0] + B[marker][2] / 2
    if 'Diverging' in v:
        b.cmd('node.set', ids=[M[marker]], absolute=True)
        up = 'up' in v
        b.layout(c, layout='horizontal', crossAlign='min', mainAlign='min' if up else 'max', gap=0,
                 padding=[0, 0 if up else round(W - mx, 1), 0, round(mx, 1) if up else 0], clip=False)
        b.cmd('node.set', ids=[M[marker]], x=B[marker][0], y=B[marker][1], constraints={'horizontal': 'scale', 'vertical': 'top'})
    else:
        b.cmd('node.set', ids=[M[fill]], constraints={'horizontal': 'left', 'vertical': 'top'})
        # the tick marks 50 on a 1-100 scale: the middle, whatever the bar's width
        b.cmd('node.set', ids=[M[marker]], constraints={'horizontal': 'center', 'vertical': 'top'})


def conf_select_field(b, c, M, src, v):
    k = b.kids(src)
    tx, _, tw, _ = b.box(k[0]); sx = b.box(k[1])[0]
    b.layout(c, layout='horizontal', crossAlign='center', gap=round(sx - (tx + tw), 1), padding=0, sizingH='hug')


def conf_ability(b, c, M, src, v):
    """Ability item: diamond, then name + kind tag over the description, then the story button on the right."""
    k = b.kids(src); B = {i: b.box(i) for i in k}
    dia, name, tag, desc, btn = k
    b.layout(c, layout='horizontal', crossAlign='min', padding=[0, round(b.box(src)[2] - (B[btn][0] + B[btn][2]), 1), 0, 0], gap=0)
    lead = b.wrapper(c, 0, [M[dia]], name='_lead', layout='horizontal', paddingTop=round(B[dia][1], 1), paddingLeft=round(B[dia][0], 1))
    b.cmd('node.set', ids=[lead], width=round(B[name][0], 1), sizingH='fixed', sizingV='hug')
    col = b.wrapper(c, 1, [M[name], M[tag], M[desc]], name='_col', layout='vertical', crossAlign='min',
                    paddingTop=round(B[name][1], 1), gap=round(B[desc][1] - (B[name][1] + B[name][3]), 1))
    b.cmd('node.set', ids=[col], sizingH='fill', sizingV='hug', paddingRight=round(B[btn][0] - (B[desc][0] + B[desc][2]), 1))
    row = b.wrapper(col, 0, [M[name], M[tag]], layout='horizontal', crossAlign='center', wrap=True, crossGap=6.3,
                    gap=round(B[tag][0] - (B[name][0] + B[name][2]), 1))
    b.cmd('node.set', ids=[row], sizingH='fill')
    b.cmd('node.set', ids=[M[desc]], sizingH='fill', layout='vertical', padding=0, sizingV='hug', strokesIncluded=False)
    b.cmd('node.set', ids=[M[b.kids(desc)[0]]], sizingH='fill', textAutoResize='height')
    end = b.wrapper(c, 2, [M[btn]], name='_end', layout='horizontal', paddingTop=round(B[btn][1], 1))
    b.cmd('node.set', ids=[end], sizingH='hug', sizingV='hug')


def conf_rating_row(b, c, M, src, v):
    """Rating row: name and blurb, the bar over its verdict, the number on the right.
    Mobile stacks it: name and blurb with the number on the right, then the bar, then the verdict."""
    k = b.kids(src); B = {i: b.box(i) for i in k}
    name, blurb, bar, verdict, num = k
    W = b.box(src)[2]
    if 'Mobile' in v:
        rp = round(W - (B[num][0] + B[num][2]), 1)
        b.cmd('node.set', ids=[M[num]], absolute=True)
        b.layout(c, layout='vertical', crossAlign='min', gap=0, padding=[round(B[name][1], 1), rp, 0, round(B[name][0], 1)])
        b.cmd('node.set', ids=[M[num]], textAlign='right', textAutoResize='height', width=60, x=round(W - rp - 60, 1),
              y=round(B[num][1], 1), constraints={'horizontal': 'right', 'vertical': 'top'})
        col = b.wrapper(c, 0, [M[name], M[blurb]], name='_col', layout='vertical', crossAlign='min',
                        gap=round(B[blurb][1] - (B[name][1] + B[name][3]), 1), paddingRight=round(B[num][2] + 8, 1))
        b.cmd('node.set', ids=[col], sizingH='fill')
        b.cmd('node.set', ids=[M[blurb]], sizingH='fill', textAutoResize='height')
        tb = B[blurb][1] + B[blurb][3]
        r2 = b.wrapper(c, 1, [M[bar]], layout='vertical', paddingTop=round(B[bar][1] - tb, 1))
        b.cmd('node.set', ids=[r2], sizingH='fill'); b.cmd('node.set', ids=[M[bar]], sizingH='fill')
        b.wrapper(c, 2, [M[verdict]], layout='horizontal', paddingTop=round(B[verdict][1] - (B[bar][1] + B[bar][3]), 1))
        return
    b.layout(c, layout='horizontal', crossAlign='center', gap=0, padding=[0, round(W - (B[num][0] + B[num][2]), 1), 0, round(B[name][0], 1)])
    c1 = b.wrapper(c, 0, [M[name], M[blurb]], name='_col', layout='vertical', crossAlign='min',
                   gap=round(B[blurb][1] - (B[name][1] + B[name][3]), 1))
    b.cmd('node.set', ids=[c1], width=round(B[bar][0] - B[name][0], 1), sizingH='fixed', sizingV='hug', paddingRight=20)
    b.cmd('node.set', ids=[M[blurb]], sizingH='fill', textAutoResize='height')
    c2 = b.wrapper(c, 1, [M[bar], M[verdict]], name='_col', layout='vertical', crossAlign='min',
                   gap=round(B[verdict][1] - (B[bar][1] + B[bar][3]), 1))
    b.cmd('node.set', ids=[c2], width=round(B[bar][2], 1), sizingH='fixed', sizingV='hug')
    c3 = b.wrapper(c, 2, [M[num]], name='_end', layout='horizontal', mainAlign='max')
    b.cmd('node.set', ids=[c3], sizingH='fill', sizingV='hug')


def conf_season_stat(b, c, M, src, v):
    k = b.kids(src); B = {i: b.box(i) for i in k}
    label, abbr, val = k
    H, W = b.box(src)[3], b.box(src)[2]
    b.layout(c, layout='horizontal', crossAlign='max', mainAlign='spaceBetween', gap=8,
             padding=[0, round(W - (B[val][0] + B[val][2]), 1), round(H - (B[val][1] + B[val][3]), 1), round(B[label][0], 1)])
    col = b.wrapper(c, 0, [M[label], M[abbr]], name='_col', layout='vertical', crossAlign='min',
                    gap=round(B[abbr][1] - (B[label][1] + B[label][3]), 1))
    b.cmd('node.set', ids=[col], sizingH='fill', sizingV='hug')
    b.cmd('node.set', ids=[M[label]], sizingH='fill', textAutoResize='height')


def conf_stat_any(b, c, M, src, v):
    (conf_season_stat if v == 'Style=Season' else conf_stat)(b, c, M, src, v)


def rank_fix(b, c, M, src, idx=0):
    """Centre the rank in a fixed column (ranks like T3 are wider than 2), keeping its centre where it was."""
    k = b.kids(src); x, _, w, _ = b.box(k[idx]); cx = x + w / 2
    R = min(14, cx); nl = cx - R; delta = x - nl
    b.cmd('node.set', ids=[c], paddingLeft=round(nl, 1))
    b.cmd('node.set', ids=[M[k[idx]]], width=round(2 * R, 1), textAlign='center', textAutoResize='height')
    rows = [r for r in b.fc.tool('get_node', {'id': c, 'depth': 1, 'fields': ['name', 'layout']})['children'] if r['name'] == '_row']
    B1, B2 = b.box(k[idx + 1]), b.box(k[idx + 2])
    g2 = round(B2[0] - (B1[0] + B1[2]), 1)
    lead = b.wrapper(rows[0]['id'], 0, [M[k[idx]]], name='_lead', layout='horizontal', crossAlign='center')
    b.cmd('node.set', ids=[lead], width=round(B1[0] - nl - g2, 1), sizingH='fixed', sizingV='hug')
    b.cmd('node.set', ids=[rows[0]['id']], gap=g2)
    for r in rows[1:]:
        b.cmd('node.set', ids=[r['id']], paddingLeft=round(r['layout']['padding'][3] + delta, 1))


def conf_leader_row(b, c, M, src, v):
    stack(dict(ids=[0, 1, 2, 3], right=True), dict(ids=[4], indent=True, fill=[4]))(b, c, M, src, v)
    rank_fix(b, c, M, src)


def conf_leader_mini(b, c, M, src, v):
    stack(dict(ids=[0, 1, 2, 3], right=True, align='baseline'))(b, c, M, src, v)
    rank_fix(b, c, M, src)


def conf_leader_card(b, c, M, src, v):
    CONF['_leader_card_stack'](b, c, M, src, v)
    hdr = b.kids(src)[2]  # category header: name left, code right
    t, code = b.kids(hdr); T, C, H = b.box(t), b.box(code), b.box(hdr)
    b.cmd('node.set', ids=[M[hdr]], layout='horizontal', mainAlign='spaceBetween', crossAlign='center', strokesIncluded=False,
          padding=[0, round(H[2] - (C[0] + C[2]), 1), 0, round(T[0], 1)])
    btn = b.kids(src)[8]  # Top 10 / Showing above: centred label
    b.cmd('node.set', ids=[M[btn]], layout='horizontal', mainAlign='center', crossAlign='center', padding=0, strokesIncluded=False)


def drop_previous_play(o):
    """Occurrence filter for game cards: the play-by-play box keeps only the latest play."""
    for c in o.get('children') or []:
        k = c.get('children') or []
        if k and k[0]['type'] == 'TEXT' and k[0].get('characters') == 'PLAY-BY-PLAY' and len(k) >= 3:
            del k[1]


def relayout_game_cards(b, ids):
    """Live cards change height with the three-line play-by-play box. Give each grid row the natural height
    of its tallest card and push whatever is below down, up through the board frame."""
    info = []
    for i in ids:
        n = b.fc.tool('get_node', {'id': i, 'depth': 2, 'fields': ['name', 'type', 'x', 'y', 'height', 'absoluteBounds', 'layout']})
        kids = {c['name']: c for c in n['children']}
        pbp = kids.get('!Play-by-play') if '!Play-by-play' in kids else next((c for c in n['children'] if c['name'] == '!Play-by-play'), None)
        if not pbp: continue
        body = kids['_body']
        top = n['absoluteBounds']['y']
        content = max(c['absoluteBounds']['y'] + c['absoluteBounds']['height'] for c in body['children'])
        natural = (content - top) + body['layout']['padding'][2] + pbp['height'] + 3
        info.append((b.D_parent(i), round(n['y'], 1), i, n['height'], natural))
    rows = collections.defaultdict(list)
    for par, y, i, h, nat in info: rows[(par, y)].append((i, h, nat))
    for (par, y) in sorted(rows, key=lambda k: (k[0], k[1]), reverse=True):  # bottom rows first: shifts don't move pending rows
        cards = rows[(par, y)]
        old = max(h for _, h, _ in cards); new = math.ceil(max(nat for _, _, nat in cards))
        d = new - old
        if abs(d) < .5: continue
        b.cmd('node.set', ids=[i for i, _, _ in cards], height=new)
        b.grow(par, y + old, d, skip={i for i, _, _ in cards})


OCC_FILTER = {'Game card': drop_previous_play}
POST = {'Game card': relayout_game_cards}

CONF = {
    'Logo': conf_none, 'Hazard stripes': conf_none, 'Page title': conf_none, 'Section title': conf_none,
    'Nav link': conf_nav, 'Select': conf_select, 'Team badge': conf_chip, 'Number chip': conf_chip,
    'Status tag': conf_status, 'Highlight tag': conf_chip, 'Pill': conf_chip, 'Toggle button': conf_chip, 'Primary button': conf_chip,
    'Mono tag': conf_text, 'Ability tag': conf_text, 'Ghost button': conf_text, 'Text link': conf_text,
    'Stat tile': conf_stat_any, 'Footer': conf_footer, 'Glossary card': conf_glossary, 'Header': conf_header,
    'Game card': conf_game_card,
    'Rating bar': conf_bar, 'Game-day button': stack(dict(ids=[2]), dict(ids=[3]), cross='center'),
    'Team button': conf_chip, 'Category tab': stack(dict(ids=[2, 3]), cross='center'),
    'Leader mini row': conf_leader_mini, 'Select field': conf_select_field,
    'Game-log card': lambda b, c, M, src, v: (stack(dict(ids=[2, 3, 4], right=True), dict(ids=[5, 6]), dict(ids=[7]),
                                                     dict(ids=[8, 9, 10], wrap=True, optional=[9, 10]))
                                               if v.startswith('Kind=Player') else
                                               stack(dict(ids=[2, 3, 4], right=True, optional=[4]), dict(ids=[5, 6]), dict(ids=[7]))
                                               if len(b.kids(src)) == 8 else  # the up-next tile carries a NEXT label
                                               stack(dict(ids=[2, 3]), dict(ids=[4, 5]), dict(ids=[6])))(b, c, M, src, v),
    'Highlight card': stack(dict(ids=[2]), dict(ids=[3], fill=[3]), right_pad=18),
    'Matchup chip': stack(dict(ids=[0, 1, 2]), dict(ids=[3])),
    'Ability item': conf_ability, 'Rating row': conf_rating_row, 'Leader row': conf_leader_row,
    'Leader card': lambda b, c, M, src, v: (conf_leader_card(b, c, M, src, v)),
    '_leader_card_stack': stack(dict(ids=[2], fill=[2]), dict(ids=[3, 4, 5], right=True, indent=True), dict(ids=[6], indent=True, fill=[6]),
                         dict(ids=[7], indent=True, fill=[7]), dict(ids=[8], indent=True, fill=[8])),
}
# Preferred source occurrences by (family, variant); otherwise the first one found.
SOURCE = {}
# Game cards stretch to the tallest card in their grid row, so build from a naturally sized one;
# a final card with the extra-innings label carries it as an optional layer.
PICK = {'Game-log card': lambda D, v, occ: max(occ, key=lambda i: len(D.kids(i))),
        'Game card': lambda D, v, occ: next((i for i in occ if 'final' in v and len(D.kids(D.kids(i)[2])) == 3),
                                           min(occ, key=lambda i: D.N[i]['height']))}
PASS1 = ['Logo', 'Nav link', 'Select', 'Hazard stripes', 'Team badge', 'Number chip', 'Status tag', 'Highlight tag', 'Pill',
         'Mono tag', 'Ability tag', 'Toggle button', 'Ghost button', 'Primary button', 'Text link', 'Section title', 'Page title',
         'Stat tile', 'Footer', 'Rating bar', 'Game-day button', 'Team button', 'Category tab', 'Leader mini row']
PASS2 = ['Select field', 'Glossary card', 'Header', 'Game card', 'Game-log card', 'Highlight card', 'Matchup chip',
         'Ability item', 'Rating row', 'Leader row', 'Leader card']


def main():
    src, out, fonts = sys.argv[1:4]
    logpath = sys.argv[4] if len(sys.argv) > 4 else None
    only = os.environ.get('ONLY', '').split(',') if os.environ.get('ONLY') else None
    D = Doc(src)
    if any(D.N[p]['name'] == 'Components' for p in D.d['pages']):
        sys.exit(f"{src} already has a Components page; run this on a file built without one (see build_all.sh)")
    F = families(D)
    fc = FC()
    for f in sorted(os.listdir(fonts)):
        if f.endswith('.ttf'): fc.cmd('text.loadFont', path=os.path.join(fonts, f))
    fc.tool('open_file', {'path': os.path.abspath(src)})
    log = {'skipped': [], 'dev': [], 'families': {}}
    b = Builder(fc, D, log)
    b.scaffold(F)
    t0 = time.time()
    for fam in PASS1 + PASS2:
        if (only and fam not in only) or not F[fam]: continue
        mains = b.build_family(fam, F[fam])
        n = ok = 0
        for v, occ in F[fam].items():
            for o in occ:
                n += 1
                ok += b.replace(fam, o, mains[v])
        if fam in POST: POST[fam](b, list(b.created))
        b.created.clear()
        log['families'][fam] = {'variants': {v: mains[v] for v in mains}, 'occurrences': n, 'linked': ok}
        print(f"{fam:16} {ok}/{n} linked  ({time.time() - t0:.0f}s)", flush=True)
    fc.tool('save_file', {'path': os.path.abspath(out)})
    dev = sorted(log['dev'])
    print(f"skipped {len(log['skipped'])}; linked text deviation max {dev[-1] if dev else 0:.2f}px, "
          f"p95 {dev[int(len(dev) * .95)] if dev else 0:.2f}px")
    for sk in log['skipped'][:40]: print('  skip', sk)
    if logpath: json.dump(log, open(logpath, 'w'), indent=1)


if __name__ == '__main__':
    main()
