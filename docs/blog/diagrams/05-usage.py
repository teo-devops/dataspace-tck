from ks import node, path, label, zone, legend, page

xs = [64, 344, 624, 904]          # column x, width 232, gap 48
W = 232


def row_arrows(y):
    return [path(f"M {x + W},{y} H {x + W + 48 - 2}") for x in xs[:-1]]


body = "\n".join([
    zone(40, 96, 1120, 172, "IN THE BROWSER · dstck serve"),
    zone(40, 316, 1120, 172, "IN YOUR PIPELINE · dstck run"),
    *row_arrows(184),
    *row_arrows(404),
    # the web plan can be exported and committed
    path("M 740,232 V 276 Q 740,284 732,284 H 280 Q 272,284 272,292 V 356", dashed=True),
    label(506, 290, "EXPORT PLAN"),
    # browser
    node(xs[0], 136, W, 96, "What to test", ["probe · sandbox", "provider · consumer"], tag="1"),
    node(xs[1], 136, W, 96, "Your identity", ["did:web", "proof of control"], tag="2"),
    node(xs[2], 136, W, 96, "Configuration", ["form → plan", "edit as JSON"], tag="3"),
    node(xs[3], 136, W, 96, "Run", ["live, case by case", "md · json · junit"], tag="4", style="focal"),
    # pipeline
    node(xs[0], 356, W, 96, "plan.json", ["${TCK_*} from env"], tag="IN GIT"),
    node(xs[1], 356, W, 96, "dstck run", ["-format junit"], tag="STEP"),
    node(xs[2], 356, W, 96, "JUnit report", ["one suite per level"], tag="ARTIFACT"),
    node(xs[3], 356, W, 96, "Pipeline gate", ["exit 0 · 1 · 2"], tag="RESULT", style="focal"),
    legend([("box", "accent", "Where you read the verdict"), ("dash", "muted", "Optional")]),
])

page(__file__, "usage", "dataspace-tck · usage",
     "From a guided web to a CI gate: the same plan, the same cases",
     "From the web to CI",
     "In the browser a four-step wizard (what to test, identity, configuration, run) builds a plan and shows results live; the same plan, exported as JSON and kept in git, runs in a pipeline with dstck run, produces a JUnit report and fails the pipeline through its exit code.",
     body)
