from ks import node, path, label, legend, page, MUTED, MONO

TCK, CP, DP = 200, 640, 1000      # lifeline x
lifeline = lambda x: f'<line x1="{x}" y1="96" x2="{x}" y2="532" stroke="rgba(0,0,0,0.20)" stroke-width="1" stroke-dasharray="3,3"/>'


def msg(x1, x2, y, text, color="muted", dashed=False, cx=None):
    cx = cx if cx is not None else (x1 + x2) / 2
    end = x2 - 2 if x2 > x1 else x2 + 2
    return path(f"M {x1},{y} H {end}", color=color, dashed=dashed) + label(cx, y - 22, text, color)


def phase(y, a, b):
    return (f'<text x="40" y="{y}" fill="{MUTED}" font-size="8" font-family="{MONO}" letter-spacing="0.14em">{a}</text>'
            f'<text x="40" y="{y + 12}" fill="{MUTED}" font-size="8" font-family="{MONO}" letter-spacing="0.14em">{b}</text>')


def divider(y):
    return f'<line x1="40" y1="{y}" x2="1160" y2="{y}" stroke="rgba(0,0,0,0.10)" stroke-width="0.8" stroke-dasharray="4,3"/>'


R = 820   # label centre for TCK <-> data plane, clear of the control-plane lifeline
body = "\n".join([
    lifeline(TCK), lifeline(CP), lifeline(DP),
    phase(124, "NEGOTIATE", "CON:02-01"),
    msg(TCK, CP, 132, "CONTRACT REQ", "contract"),
    msg(CP, TCK, 168, "AGREEMENT", "contract", dashed=True),
    msg(TCK, CP, 204, "VERIFY", "contract"),
    msg(CP, TCK, 240, "FINALIZED", "contract", dashed=True),
    divider(256),
    phase(272, "TRANSFER", "CON:03-01"),
    msg(TCK, CP, 284, "TRANSFER REQ", "link"),
    msg(CP, TCK, 320, "START · EDR", "link", dashed=True),
    divider(336),
    phase(352, "DATA", "CON:03-02"),
    msg(TCK, DP, 364, "WITH TOKEN", "link", cx=R),
    msg(DP, TCK, 400, "DATA · SHA-256", "accent", dashed=True, cx=R),
    divider(416),
    phase(432, "TERMINATE", "CON:03-03"),
    msg(TCK, CP, 444, "TERMINATE", "contract"),
    msg(TCK, DP, 480, "SAME TOKEN", "link", cx=R),
    msg(DP, TCK, 516, "REFUSED", "muted", dashed=True, cx=R),
    # actors
    node(100, 40, 200, 56, "dataspace-tck", style="focal"),
    node(520, 40, 240, 56, "Provider control plane"),
    node(880, 40, 240, 56, "Provider data plane", style="data"),
    legend([("line", "contract", "Contract (DSP)"), ("line", "link", "Transfer and data"), ("dash", "muted", "Reply or callback"), ("dash", "accent", "Data verified")]),
])

page(__file__, "consumer", "dataspace-tck · the TCK as consumer",
     "Playing the other side: the TCK negotiates, pulls the data and checks that access ends",
     "The TCK as consumer",
     "The TCK negotiates a contract with the provider's control plane up to FINALIZED, requests a transfer and receives an EDR, downloads the data from the provider's data plane with the token and verifies its size and SHA-256, then terminates the transfer and checks that the same token no longer opens the data.",
     body)
