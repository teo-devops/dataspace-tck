from ks import node, path, label, legend, page, MUTED, MONO, PAPER

ISS, TCK, PRV = 200, 600, 1000      # lifeline x
L = lambda y: f'<line x1="{y[0]}" y1="96" x2="{y[0]}" y2="544" stroke="rgba(0,0,0,0.20)" stroke-width="1" stroke-dasharray="3,3"/>'


def msg(x1, x2, y, text, color="muted", dashed=False):
    cx = (x1 + x2) / 2
    end = x2 - 2 if x2 > x1 else x2 + 2
    return path(f"M {x1},{y} H {end}", color=color, dashed=dashed) + label(cx, y - 22, text, color)


def phase(y, text):
    return f'<text x="40" y="{y}" fill="{MUTED}" font-size="8" font-family="{MONO}" letter-spacing="0.14em">{text}</text>'


body = "\n".join([
    L((ISS,)), L((TCK,)), L((PRV,)),
    phase(132, "1 · IDENTITY"), phase(144, "IDN:01–03"),
    # self message: publish did:web
    path(f"M {TCK},128 H 632 Q 640,128 640,136 V 140 Q 640,148 632,148 H {TCK + 2}", color="contract"),
    f'<rect x="652" y="130" width="92" height="16" rx="2" fill="{PAPER}"/>'
    f'<text x="656" y="142" fill="#6a4fc9" font-size="12" font-family="{MONO}" letter-spacing="0.06em">PUBLISH DID</text>',
    msg(TCK, ISS, 196, "REGISTER", "muted"),
    msg(TCK, ISS, 240, "REQUEST CREDS", "contract"),
    msg(ISS, TCK, 284, "CREDENTIALS", "contract", dashed=True),
    f'<line x1="40" y1="316" x2="1160" y2="316" stroke="rgba(0,0,0,0.12)" stroke-width="0.8" stroke-dasharray="4,3"/>',
    phase(348, "2 · PRESENT"), phase(360, "CON:01-01"),
    msg(TCK, PRV, 352, "CATALOG REQ", "contract"),
    msg(PRV, TCK, 396, "RESOLVE DID", "muted"),
    msg(PRV, TCK, 440, "QUERY VP", "contract"),
    msg(TCK, PRV, 484, "PRESENTATION", "contract", dashed=True),
    msg(PRV, TCK, 528, "CATALOG", "accent", dashed=True),
    # actors on top
    node(100, 40, 200, 56, "Data space issuer", style="contract"),
    node(500, 40, 200, 56, "dataspace-tck", style="focal"),
    node(900, 40, 200, 56, "Your provider"),
    legend([("line", "contract", "DCP / DSP message"), ("dash", "contract", "Reply"), ("line", "muted", "Admin call"), ("dash", "accent", "Dataset visible")]),
])

page(__file__, "identity", "dataspace-tck · identity",
     "Joining the data space as a participant, then proving it",
     "Identity with DCP",
     "The TCK publishes an ephemeral did:web, registers with the data space issuer and receives its credentials; then it asks the provider for its catalog with a self-issued token, the provider resolves its DID and queries its presentation, and only then shows the dataset.",
     body)
