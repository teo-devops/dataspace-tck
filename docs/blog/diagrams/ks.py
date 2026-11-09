"""Shared building blocks for the dataspace-tck blog diagrams (kubespace.es brand skin).

Each diagram script imports this module, describes its nodes, connectors and labels,
and calls page() to write a self-contained HTML file next to it. Geometry stays on
the 4px grid; colours and fonts come only from the tokens below.
"""
from html import escape
from pathlib import Path

PAPER, INK, MUTED = "#f7f7f1", "#000000", "#5f5f5a"
ACCENT, LINK, CONTRACT = "#244cff", "#1f63c4", "#6a4fc9"
DATA_TINT, CONTRACT_TINT = "rgba(106,168,255,0.16)", "rgba(195,174,255,0.22)"
SANS = "'Geist', system-ui, sans-serif"
MONO = "'Geist Mono', ui-monospace, monospace"
FONTS = ("https://fonts.googleapis.com/css2?family=Inter:ital,wght@0,400;0,500;0,600;1,400"
         "&family=Geist:wght@400;500;600&family=Geist+Mono:wght@400;500;600&display=swap")

STYLES = {
    #        fill            stroke     name   sub    dash
    "plain":    ("#ffffff", INK, INK, MUTED, None),
    "soft":     ("#ffffff", MUTED, INK, MUTED, "5,4"),
    "focal":    (ACCENT, ACCENT, "#ffffff", "#ffffff", None),
    "contract": (CONTRACT_TINT, CONTRACT, INK, MUTED, None),
    "data":     (DATA_TINT, LINK, INK, MUTED, None),
    "dark":     ("#1d1f21", "#1d1f21", "#ffffff", "#c9c9c9", None),
}
COLORS = {"muted": MUTED, "accent": ACCENT, "link": LINK, "contract": CONTRACT, "ink": INK}
MARKER = {"muted": "arrow", "accent": "arrow-accent", "link": "arrow-link", "contract": "arrow-contract", "ink": "arrow-ink"}


def node(x, y, w, h, name, subs=(), tag=None, style="plain", name_size=16):
    fill, stroke, name_c, sub_c, dash = STYLES[style]
    out = [f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="6" fill="{PAPER}"/>',
           f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="6" fill="{fill}" stroke="{stroke}" stroke-width="1.2"'
           + (f' stroke-dasharray="{dash}"' if dash else "") + "/>"]
    if tag:
        tw = round((len(tag) * 8 * 0.62 + len(tag) * 0.96 + 12) / 4) * 4
        tag_stroke = "rgba(255,255,255,0.55)" if style in ("focal", "dark") else (
            "rgba(106,79,201,0.55)" if style == "contract" else "rgba(0,0,0,0.40)")
        tag_text = "#ffffff" if style in ("focal", "dark") else (CONTRACT if style == "contract" else MUTED)
        out += [f'<rect x="{x + 12}" y="{y + 12}" width="{tw}" height="14" rx="2" fill="none" stroke="{tag_stroke}" stroke-width="0.8"/>',
                f'<text x="{x + 12 + tw / 2}" y="{y + 22}" fill="{tag_text}" font-size="8" font-family="{MONO}" text-anchor="middle" letter-spacing="0.12em">{escape(tag)}</text>']
    cx = x + w / 2
    lines = 1 + len(subs)
    top = y + h / 2 - (lines - 1) * 10 + (8 if tag else 4)
    if tag:
        top = max(top, y + 46)   # the name always starts below the tag
    out.append(f'<text x="{cx}" y="{top}" fill="{name_c}" font-size="{name_size}" font-weight="600" font-family="{SANS}" text-anchor="middle">{escape(name)}</text>')
    for i, s in enumerate(subs):
        out.append(f'<text x="{cx}" y="{top + 22 + i * 18}" fill="{sub_c}" font-size="12" font-family="{MONO}" text-anchor="middle">{escape(s)}</text>')
    return "\n".join(out)


def path(d, color="muted", dashed=False, both=False, width=1.4):
    c = COLORS[color]
    extra = ' stroke-dasharray="5,4"' if dashed else ""
    start = f' marker-start="url(#{MARKER[color]}-start)"' if both else ""
    return f'<path d="{d}" fill="none" stroke="{c}" stroke-width="{width}"{extra}{start} marker-end="url(#{MARKER[color]})"/>'


def label(cx, y, text, color="muted"):
    """Arrow label: mask from y to y+16, text baseline at y+12. Keep 6-10px from the stroke."""
    w = round((len(text) * 12 * 0.62 + len(text) * 0.72 + 8) / 4) * 4
    return (f'<rect x="{cx - w / 2}" y="{y}" width="{w}" height="16" rx="2" fill="{PAPER}"/>'
            f'<text x="{cx}" y="{y + 12}" fill="{COLORS[color]}" font-size="12" font-family="{MONO}" text-anchor="middle" letter-spacing="0.06em">{escape(text)}</text>')


def zone(x, y, w, h, text):
    lw = round((len(text) * 8 * 0.62 + len(text) * 1.12 + 16) / 4) * 4
    return (f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="8" fill="rgba(0,0,0,0.02)" stroke="rgba(0,0,0,0.25)" stroke-width="0.8" stroke-dasharray="4,3"/>'
            f'<rect x="{x + 16}" y="{y + 4}" width="{lw}" height="12" rx="2" fill="{PAPER}"/>'
            f'<text x="{x + 16 + lw / 2}" y="{y + 13}" fill="{MUTED}" font-size="8" font-family="{MONO}" text-anchor="middle" letter-spacing="0.14em">{escape(text)}</text>')


def legend(items, y=564, w=1200, note="Not affiliated with Eclipse, IDSA, DSSC or Gaia-X"):
    """items: list of (kind, colour, text); kind = line | dash | box."""
    out = [f'<line x1="40" y1="{y}" x2="{w - 40}" y2="{y}" stroke="rgba(0,0,0,0.12)" stroke-width="0.8"/>',
           f'<text x="40" y="{y + 32}" fill="{MUTED}" font-size="8" font-family="{MONO}" letter-spacing="0.14em">LEGEND</text>']
    x = 128
    for kind, colour, text in items:
        c = COLORS.get(colour, colour)
        if kind == "box":
            out.append(f'<rect x="{x}" y="{y + 22}" width="20" height="14" rx="3" fill="{c}"/>')
        else:
            dash = ' stroke-dasharray="5,4"' if kind == "dash" else ""
            out.append(f'<line x1="{x}" y1="{y + 29}" x2="{x + 32}" y2="{y + 29}" stroke="{c}" stroke-width="1.6"{dash}/>')
        out.append(f'<text x="{x + 40}" y="{y + 33}" fill="{INK}" font-size="11" font-family="{SANS}">{escape(text)}</text>')
        x += 40 + round(len(text) * 11 * 0.58) + 40
    if note:
        out.append(f'<text x="{w - 40}" y="{y + 33}" fill="{MUTED}" font-size="11" font-family="{SANS}" text-anchor="end">{escape(note)}</text>')
    return "\n".join(out)


def markers():
    out = []
    for name, c in (("arrow", MUTED), ("arrow-accent", ACCENT), ("arrow-link", LINK), ("arrow-contract", CONTRACT), ("arrow-ink", INK)):
        out.append(f'<marker id="{name}" markerWidth="8" markerHeight="6" refX="7" refY="3" orient="auto"><polygon points="0 0, 8 3, 0 6" fill="{c}"/></marker>')
        out.append(f'<marker id="{name}-start" markerWidth="8" markerHeight="6" refX="1" refY="3" orient="auto"><polygon points="8 0, 0 3, 8 6" fill="{c}"/></marker>')
    out.append('<pattern id="dots" width="14" height="14" patternUnits="userSpaceOnUse"><circle cx="1" cy="1" r="0.9" fill="rgba(0,0,0,0.075)"/></pattern>')
    return "\n".join(out)


def page(file, slug, eyebrow, h1, title, desc, body, w=1200, h=632):
    html = f"""<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>{escape(title)}</title>
  <link href="{FONTS}" rel="stylesheet">
  <style>
    *, *::before, *::after {{ box-sizing: border-box; margin: 0; padding: 0; }}
    body {{ font-family: {SANS}; background: {PAPER}; color: {INK}; min-height: 100vh; display: flex;
      align-items: center; justify-content: center; padding: 3rem 2rem; }}
    .frame {{ max-width: {w}px; width: 100%; }}
    .diagram-container {{ width: 100%; overflow-x: auto; }}
    .eyebrow {{ font-family: {SANS}; font-size: 0.875rem; font-weight: 600; color: {ACCENT}; margin-bottom: 0.5rem; }}
    h1 {{ font-family: 'Inter', system-ui, sans-serif; font-size: clamp(1.5rem, 2.4vw + 0.75rem, 2.4rem); font-weight: 400;
      letter-spacing: -0.02em; line-height: 1.15; margin-bottom: 1.5rem; }}
    svg {{ width: 100%; min-width: {w}px; display: block; }}
    @media print {{ .diagram-container {{ overflow-x: visible; }} svg {{ min-width: 0; }} }}
  </style>
</head>
<body>
  <div class="frame">
    <p class="eyebrow">{escape(eyebrow)}</p>
    <h1>{escape(h1)}</h1>
    <div class="diagram-container">
      <svg viewBox="0 0 {w} {h}" xmlns="http://www.w3.org/2000/svg" role="img" aria-labelledby="{slug}-title {slug}-desc">
        <title id="{slug}-title">{escape(title)}</title>
        <desc id="{slug}-desc">{escape(desc)}</desc>
        <defs>
{markers()}
        </defs>
        <rect width="100%" height="100%" fill="{PAPER}"/>
        <rect width="100%" height="100%" fill="url(#dots)"/>
{body}
      </svg>
    </div>
  </div>
</body>
</html>
"""
    Path(file).with_suffix(".html").write_text(html, encoding="utf-8")
