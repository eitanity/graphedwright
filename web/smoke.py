#!/usr/bin/env python3
"""The browser smoke test: serve the demo, open smoke.html in headless
Firefox through geckodriver for the toolchain named, and compare what
the browser build did with the native command, then open gohost.html,
whose editor a host written in Go mounts and drives, and require every
check it reports.

    python3 -I web/smoke.py go|tinygo native.svg

native.svg is the graphedwright command's render of
web/examples/diamond.json. The page's export must read back as the
example, its drawing must equal the native one, the annotated drawing
must carry the annotation, the DOM must hold every element, and the
refusals must come back as {error}.
"""
import json
import os
import signal
import subprocess
import sys
import time
import urllib.request

PORT = 8019
DRIVER_PORT = 4446


def call(base, method, path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(base + path, data=data, method=method, headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=120) as r:
        return json.load(r)["value"]


def main():
    toolchain, native_path = sys.argv[1], sys.argv[2]
    native = open(native_path, encoding="utf-8").read()
    example = json.load(open("web/examples/diamond.json", encoding="utf-8"))
    # The server is a process group of its own, so that the binary go run
    # starts goes with it; its output is not ours.
    server = subprocess.Popen(["go", "run", "./cmd/graphedwright-demo", "-addr", f"127.0.0.1:{PORT}"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
    driver = subprocess.Popen(["geckodriver", "--port", str(DRIVER_PORT)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
    base = f"http://127.0.0.1:{DRIVER_PORT}"
    time.sleep(2)
    sess = None
    try:
        sess = call(base, "POST", "/session", {"capabilities": {"alwaysMatch": {"browserName": "firefox", "moz:firefoxOptions": {"args": ["-headless"]}}}})["sessionId"]
        s = f"/session/{sess}"
        for _ in range(30):
            try:
                urllib.request.urlopen(f"http://127.0.0.1:{PORT}/smoke.html", timeout=5)
                break
            except Exception:
                time.sleep(1)
        call(base, "POST", s + "/url", {"url": f"http://127.0.0.1:{PORT}/smoke.html?toolchain={toolchain}"})
        out = None
        for _ in range(60):
            text = call(base, "POST", s + "/execute/sync", {"script": "return document.getElementById('out').textContent", "args": []})
            if text:
                out = json.loads(text)
                break
            time.sleep(0.5)
        if out is None:
            raise SystemExit("the page produced nothing")
        if "fatal" in out:
            raise SystemExit("page: " + out["fatal"])
        check(out, native, example)
        keys_and_names(base, s)
        double_clicks(base, s)
        print(f"smoke {toolchain}: ok")
        # The Go host: a page whose only script is the loader, and an
        # editor mounted and driven from Go, which writes its checks.
        call(base, "POST", s + "/url", {"url": f"http://127.0.0.1:{PORT}/gohost.html?toolchain={toolchain}"})
        checks = None
        for _ in range(60):
            text = call(base, "POST", s + "/execute/sync", {"script": "return document.getElementById('out').textContent", "args": []})
            if text:
                checks = json.loads(text)
                break
            time.sleep(0.5)
        if not checks:
            raise SystemExit("the Go host produced nothing")
        failed = [c for c in checks if not c["ok"]]
        if failed:
            raise SystemExit("go host:\n" + "\n".join(f"{c['name']}: {c['detail']}" for c in failed))
        print(f"smoke {toolchain} go host: ok, {len(checks)} checks")
        # The example application, an event-tree editor written in Go,
        # worked by a script that uses only what a person could.
        call(base, "POST", s + "/url", {"url": f"http://127.0.0.1:{PORT}/eventtree.html?toolchain={toolchain}"})
        script = open("web/smoke_eventtree.js", encoding="utf-8").read()
        seen = call(base, "POST", s + "/execute/async", {"script": script, "args": []})
        if "fatal" in seen:
            raise SystemExit("event tree: " + seen["fatal"])
        check_eventtree(seen)
        print(f"smoke {toolchain} event tree: ok")
    finally:
        if sess:
            call(base, "DELETE", f"/session/{sess}")
        for p in (driver, server):
            try:
                os.killpg(p.pid, signal.SIGTERM)
            except ProcessLookupError:
                pass


# The keys a WebDriver action presses, by name.
TAB, ENTER, CTRL = "\ue004", "\ue007", "\ue009"


def press(base, s, *strokes):
    """Presses keys as the user does, through WebDriver's actions: each
    stroke is a key, or a tuple of keys held down together."""
    acts = []
    for k in strokes:
        held = k if isinstance(k, tuple) else (k,)
        acts += [{"type": "keyDown", "value": c} for c in held]
        acts += [{"type": "keyUp", "value": c} for c in reversed(held)]
    call(base, "POST", s + "/actions", {"actions": [{"type": "key", "id": "keyboard", "actions": acts}]})
    call(base, "DELETE", s + "/actions")


def run(base, s, script):
    return call(base, "POST", s + "/execute/sync", {"script": script, "args": []})


def found(base, s, css):
    """The elements a selector finds, as WebDriver references."""
    return [list(e.values())[0] for e in call(base, "POST", s + "/elements", {"using": "css selector", "value": css})]


def named(base, s, css):
    """The role and the name a screen reader is given for each element
    a selector finds: the browser's accessibility tree."""
    return [(call(base, "GET", f"{s}/element/{e}/computedrole"), call(base, "GET", f"{s}/element/{e}/computedlabel")) for e in found(base, s, css)]


def keys_and_names(base, s):
    """Two steps joined by real keys, Tab to select the first, Ctrl+Enter
    to connect it, Enter to join the end chosen, the status line saying
    each; then the drawing read as a screen reader reads it, each step
    and the edge named, and the control, a drawing with none, named by
    its title alone."""
    run(base, s, """
      graphedwright.registerSchema("keys", { vertexKinds: [{ name: "step", title: "Step", shape: "rect", w: 100, h: 40 }],
        edgeKinds: [{ name: "next", title: "Next", from: ["step"], to: ["step"], arrow: true }] });
      for (const id of ["keys", "none"]) { const el = document.createElement("div"); el.id = id; el.style.height = "200px"; document.body.appendChild(el); }
      const g = graphedwright.create(document.getElementById("keys"), { schema: "keys", title: "Plan", desc: "two steps" }).ok;
      graphedwright.load(g, { schema: "keys", vertices: [{ id: "a", kind: "step", label: "Mix", x: 0, y: 0, placed: true }, { id: "b", kind: "step", label: "Bake", x: 200, y: 0, placed: true }] });
      window.keysG = g;
      graphedwright.create(document.getElementById("none"), { schema: "keys", title: "Empty plan" });
      document.getElementById("keys").focus();
    """)
    status = "return document.querySelector('#keys .graphedwright-status').textContent"
    press(base, s, TAB)
    selected = run(base, s, status)
    press(base, s, (CTRL, ENTER))
    linking = run(base, s, status)
    press(base, s, ENTER)
    edges = run(base, s, "return graphedwright.export(window.keysG).ok.edges.map(e => e.from + '>' + e.to)")
    if (selected, linking, edges) != ("Step: Mix", "connect Step: Mix to Step: Bake", ["a>b"]):
        raise SystemExit(f"joined by keys: status {selected!r} then {linking!r}, edges {edges}")
    # Firefox gives graphics-document as a document and graphics-symbol
    # as an image, as the Graphics Accessibility API Mappings map them.
    want = {
        "#keys svg.graphedwright": [("document", "Plan")],
        "#keys g.vertex": [("image", "Step: Mix"), ("image", "Step: Bake")],
        "#keys g.edge": [("image", "Next, from Mix to Bake")],
        "#none svg.graphedwright": [("document", "Empty plan")],
        "#none g.vertex, #none g.edge": [],
    }
    got = {css: named(base, s, css) for css in want}
    if got != want:
        raise SystemExit(f"the drawing as a screen reader reads it: {got}")


def double_clicks(base, s):
    """A real mouse's double-click on a vertex's name reaches the drawing
    whole, each press followed by its click, whatever the host calls
    meanwhile: Annotate, on that vertex or on others, or SetMode, to the
    same mode or another, at a press, its release or its click; and in
    edit mode it opens the name in the label input. The palette is not
    shown, since the bar moves the drawing as it comes and goes, from
    under the pointer."""
    run(base, s, """
      document.body.replaceChildren();
      const el = document.createElement("div"); el.id = "dbl"; el.style.cssText = "width:600px;height:240px"; document.body.appendChild(el);
      window.dblG = graphedwright.create(el, { schema: "basic" }).ok;
      el.querySelector(".graphedwright-palette").style.display = "none";
      window.dblText = { schema: "basic", vertices: [{ id: "a", kind: "box", label: "Mix", x: 0, y: 0, placed: true }, { id: "b", kind: "box", label: "Bake", x: 200, y: 0, placed: true }], edges: [{ id: "e", kind: "arrow", from: "a", to: "b" }] };
      for (const t of ["pointerdown", "pointerup", "click", "dblclick"]) window.addEventListener(t, () => {
        window.dblSeen.push(t);
        if (t === window.dblAt && window.dblSeen.filter(x => x === t).length === window.dblNth) window.dblDo();
      }, true);
    """)
    annotate = "graphedwright.annotate(window.dblG, %s)"
    mode = "graphedwright.setMode(window.dblG, '%s')"
    # The mode the double-click begins in, the annotations then, and the call.
    calls = [(m, "{}", annotate % n) for m in ("view", "edit") for n in ("{ a: { text: '12%', class: 'hot' } }", "{ b: { text: '12%' }, e: { text: '3', weight: 2 } }")]
    calls += [("view", "{ a: { text: '9%', class: 'cold' } }", annotate % "{}")]
    calls += [(m, "{}", mode % n) for m in ("view", "edit") for n in ("view", "edit")]
    failed = []
    for start, notes, js in calls:
        for at, nth in (("pointerdown", 1), ("pointerup", 1), ("click", 1), ("pointerdown", 2), ("pointerup", 2)):
            run(base, s, f"""
              document.activeElement.blur(); // ends the editing of the last
              graphedwright.load(window.dblG, window.dblText);
              graphedwright.setMode(window.dblG, "{start}");
              graphedwright.annotate(window.dblG, {notes});
              window.dblSeen = []; window.dblAt = "{at}"; window.dblNth = {nth}; window.dblDo = () => {{ {js} }};
            """)
            name = {"element-6066-11e4-a52e-4f735466cecf": found(base, s, "#dbl #a text.label")[0]}
            click = [{"type": "pointerDown", "button": 0}, {"type": "pointerUp", "button": 0}]
            call(base, "POST", s + "/actions", {"actions": [{"type": "pointer", "id": "mouse", "parameters": {"pointerType": "mouse"},
                 "actions": [{"type": "pointerMove", "duration": 0, "origin": name, "x": 0, "y": 0}] + click + click}]})
            call(base, "DELETE", s + "/actions")
            shown, value, seen = run(base, s, """const i = document.querySelector("#dbl .graphedwright-label"); return [i.style.display, i.value, window.dblSeen.join(" ")]""")
            opens = js == mode % "edit" or start == "edit" and js != mode % "view"
            if seen != "pointerdown pointerup click pointerdown pointerup click dblclick" or (shown == "block") != opens or opens and value != "Mix":
                failed.append(f"in {start} mode, {js} at {at} {nth}: input {shown!r} holding {value!r}, events {seen}")
    if failed:
        raise SystemExit(f"a double-click on a name, {len(failed)} of {5 * len(calls)}:\n" + "\n".join(failed))


def check(out, native, example):
    for key in ("load", "loadObject", "setMode", "annotate", "registered", "tinyLoad", "destroyed"):
        if out[key].get("ok") is not True:
            raise SystemExit(f"{key}: {out[key]}")
    exported = out["export"]["ok"]
    if exported != example:
        raise SystemExit("export differs from the example:\n" + json.dumps(exported, indent=1))
    if out["svg"]["ok"] != native:
        raise SystemExit("the browser's drawing differs from the native one:\n" + out["svg"]["ok"][:400])
    if "2.1/period" not in out["svgAnnotated"]["ok"] or 'class="edge kind-curve" id="e2"' not in out["svgAnnotated"]["ok"]:
        raise SystemExit("annotation missing")
    if out["domVertices"] != 5 or out["domEdges"] != 5:
        raise SystemExit(f"DOM holds {out['domVertices']} vertices and {out['domEdges']} edges")
    if "not known" not in out["badSchema"].get("error", "") or "unknown vertex kind" not in out["badLoad"].get("error", ""):
        raise SystemExit(f"refusals: {out['badSchema']} {out['badLoad']}")
    if "capacity vertices 2147483647 is not between" not in out["hugeCaps"].get("error", ""):
        raise SystemExit(f"huge capacity: {out['hugeCaps']}")
    if "layout needs 2162683904 dummy vertices" not in out["wideLoad"].get("error", ""):
        raise SystemExit(f"wide document: {out['wideLoad']}")
    if "layout needs 1048577 layers" not in out["farLoad"].get("error", ""):
        raise SystemExit(f"far document: {out['farLoad']}")
    tiny = out["tinyExport"]["ok"]
    if len(tiny["vertices"]) != 2 or len(tiny["edges"]) != 1 or tiny["vertices"][1]["x"] <= tiny["vertices"][0]["x"]:
        raise SystemExit("the registered schema's document: " + json.dumps(tiny))
    if "no such handle" not in out["afterDestroy"].get("error", ""):
        raise SystemExit(f"after destroy: {out['afterDestroy']}")
    if out["clashLoad"].get("ok") is not True or out["clashAnnotate"].get("ok") is not True:
        raise SystemExit(f"clash load and annotate: {out['clashLoad']} {out['clashAnnotate']}")
    if not out["panSlip"] < 0.01:
        raise SystemExit(f"a middle-button drag let the drawing slip {out['panSlip']} units from under the pointer")
    for mode in ("view", "edit"):
        if out["hover"][mode] != {"long": ["a label far too long to fit"], "short": [], "background": []}:
            raise SystemExit(f"hover in {mode} mode drew {out['hover'][mode]}")
    if out["fullText"] is not True or out["hoverOff"] != [] or out["fullTextOff"] is not False:
        raise SystemExit(f"switches: full text {out['fullText']}, hover off {out['hoverOff']}, full text off {out['fullTextOff']}")
    if out["clashSelected"] != {"a": True, "selection": True} or not out["clashDeleted"] or not out["clashRestored"]:
        raise SystemExit(f"kinds and classes named as the binding's groups: selected {out['clashSelected']}, deleted {out['clashDeleted']}, restored {out['clashRestored']}")

    b = out["bounded"]
    if b["registered"].get("ok") is not True:
        raise SystemExit(f"bounded schema: {b['registered']}")
    if "edits attribute \"nope\", which is not an attribute of the kind" not in b["badEdit"].get("error", "") or "attribute \"note\" is bounded and not a number" not in b["badBound"].get("error", ""):
        raise SystemExit(f"bounded schema refusals: {b['badEdit']} {b['badBound']}")
    if "not known" not in b["badUnknown"].get("error", ""):
        raise SystemExit(f"a refused schema was registered: {b['badUnknown']}")
    if b["bounds"] != {"shareMin": 0, "shareMax": 1, "rateMin": 0, "rateMaxInfinite": True}:
        raise SystemExit(f"bounds in properties: {b['bounds']}")
    if "must be a number from 0 to 1" not in b["outside"].get("error", "") or "must be a number at least 0" not in b["below"].get("error", ""):
        raise SystemExit(f"values out of bounds: {b['outside']} {b['below']}")
    if b["editing"] != "0.5" or b["done"] != {"share": "0.25", "label": ""}:
        raise SystemExit(f"the label input edits the attribute: started {b['editing']!r}, then {b['done']}")

    p = out["provided"]
    if p["registered"].get("ok") is not True or p["load"].get("ok") is not True or not p["bullseye"] or not p["flag"] or p["dom"] != 4:
        raise SystemExit(f"provided shapes: {p}")
    if "at byte 0" not in p["badPath"].get("error", "") or "is not rect" not in p["badName"].get("error", ""):
        raise SystemExit(f"provided shape refusals: {p['badPath']} {p['badName']}")

    c = out["icons"]
    if c["registered"].get("ok") is not True or c["load"].get("ok") is not True or not c["symbol"] or not c["use"] or c["dom"] != 1 or c["annotate"].get("ok") is not True or not c["flag"]:
        raise SystemExit(f"icons: {c}")
    if 'icon "evil": path 0: at byte 0' not in c["bad"].get("error", ""):
        raise SystemExit(f"icon refusal: {c['bad']}")

    ho = out["hostOnly"]
    if ho["registered"].get("ok") is not True or ho["load"].get("ok") is not True or ho["items"] != ["Step", "next"] or ho["titled"] != ["Step", "one step of the work", True] or ho["itemsOff"] != ["step", "copy", "joins", "next"] or ho["chosen"] != "true" or ho["drawn"] != 2 or ho["written"] != ["step", "copy", "joins"]:
        raise SystemExit(f"kinds only the host makes: {ho}")

    a = out["actual"]
    one = lambda x: abs(x - 1) < 1e-6
    if a["load"].get("ok") is not True or not one(a["loaded"]) or not abs(a["zoomedIn"] - 2) < 1e-6 or not one(a["fitted"]):
        raise SystemExit(f"a small drawing is not shown at its size: {a}")
    if not (a["wideLoaded"] < 0.5 and abs(a["wideFitted"] - a["wideLoaded"]) < 1e-6):
        raise SystemExit(f"a wide drawing is not fitted to its element: {a}")

    f = out["fns"]
    for key in ("on", "zoom", "fit", "setLabel", "setAttr", "addPort", "deletePort", "redo"):
        if f[key].get("ok") is not True:
            raise SystemExit(f"{key}: {f[key]}")
    laid = f["layout"].get("ok")
    if not isinstance(laid, dict) or not isinstance(laid.get("layers"), int) or not f["zoomed"] or not f["fitted"]:
        raise SystemExit(f"layout, zoom and fit: {f['layout']} zoomed {f['zoomed']} fitted {f['fitted']}")
    if (f["properties"].get("ok") or {}).get("id") != "p":
        raise SystemExit(f"properties of the vertex clicked: {f['properties']}")
    if f["effects"] != {"ported": True, "unported": True, "undone": True, "redone": True, "label": "renamed", "note": True} or f["heard"] < 5:
        raise SystemExit(f"the functions' effects: {f['effects']}, changes heard {f['heard']}")


    nt = out["notext"]
    if nt["on"].get("ok") is not True or nt["opened"] != {"target": "edge", "id": "mn"} or nt["inputShown"] or nt["edgeLabel"] != "" or not nt["vertexInput"] or nt["more"] != 1:
        raise SystemExit(f"a kind not edited in place: {nt}")
    c = out["ctx"]
    if c["load"].get("ok") is not True or c["on"].get("ok") is not True or c["setLabel"].get("ok") is not True:
        raise SystemExit(f"context: load {c['load']}, on {c['on']}, setLabel {c['setLabel']}")
    p = c["portRequest"] or {}
    if not c["port"] or {k: p.get(k) for k in ("target", "id", "port", "keyboard", "vertices")} != {"target": "port", "id": "m", "port": "out", "keyboard": False, "vertices": ["m"]}:
        raise SystemExit(f"a right-click on m's port: prevented {c['port']}, request {p}")
    e = c["edgeRequest"] or {}
    if {k: e.get(k) for k in ("target", "id", "port", "vertices", "edges")} != {"target": "edge", "id": "mn", "port": "", "vertices": [], "edges": ["mn"]}:
        raise SystemExit(f"a right-click on the edge: {e}")
    r = c["request"] or {}
    if not c["prevented"] or {k: r.get(k) for k in ("target", "id", "port", "keyboard", "vertices", "edges")} != {"target": "vertex", "id": "n", "port": "", "keyboard": False, "vertices": ["n"], "edges": []} or not (abs(r.get("x", 0) - 400) < 1 and abs(r.get("y", 0) - 80) < 1):
        raise SystemExit(f"a right-click on n: prevented {c['prevented']}, request {r}")
    k = c["keyboard"] or {}
    if {key: k.get(key) for key in ("target", "id", "keyboard", "x", "y", "vertices")} != {"target": "vertex", "id": "n", "keyboard": True, "x": 400, "y": 80, "vertices": ["n"]} or not c["keyboardOnN"]:
        raise SystemExit(f"a request from the keyboard: {k}, client point on n {c['keyboardOnN']}")
    kt = c["keyboardTyped"] or {}
    if (kt.get("keyboard"), kt.get("id"), kt.get("x")) != (True, "n", 400):
        raise SystemExit(f"a request from the keyboard as a pointer event of no type, over m: {kt}")
    if (c["typed"], c["relabelled"], c["deleted"], c["undeleted"], c["unlabelled"]) != ("typed", "from the menu", 1, 2, "n"):
        raise SystemExit(f"the label typed, the menu's actions and Ctrl+Z: {c}")
    if c["unlistened"] is not False:
        raise SystemExit("without a context listener the browser's menu was prevented")

    h = out["hold"]
    if h != {"hold": {"ok": True}, "inputHidden": True, "labelKept": "k", "marked": True, "heldMoved": False, "setLabel": {"ok": True}, "label": "by the host", "loadedMoved": False, "loadedMarked": True, "release": {"ok": True}, "unmarked": True, "releasedMoved": True}:
        raise SystemExit(f"the hold: {h}")

    lg = out["large"]
    want = {"load": {"ok": True}, "find": ["a", "b", None], "fold": {"ok": True}, "folded": True, "merged": "2",
            "outline": [{"id": "x", "label": "outside", "depth": 0, "folded": False, "holds": 0},
                        {"id": "grp", "label": "pumps", "depth": 0, "folded": True, "holds": 2},
                        {"id": "a", "label": "Pump one", "depth": 1, "folded": False, "holds": 0},
                        {"id": "b", "label": "pump two", "depth": 1, "folded": False, "holds": 0}],
            "saved": True, "reveal": {"ok": True}, "revealed": True, "focus": {"ok": True}, "dimmed": True,
            "unfocus": {"ok": True}, "undimmed": True, "refolded": True, "unfold": {"ok": True}}
    got = {k: lg.get(k) for k in want}
    if got != want or "is not a container" not in lg["badFold"].get("error", "") or "way is" not in lg["badWay"].get("error", ""):
        raise SystemExit(f"a large drawing's functions: {lg}")

    ln = out["lines"]
    if ln != {"editing": "one\ntwo", "unchanged": "one\ntwo", "shiftKept": True, "shiftOpen": True, "shiftLabel": "one\ntwo", "grew": True, "typed": "one\ntwo\nthree", "drawn": 3}:
        raise SystemExit(f"a label of lines: {ln}")

def check_eventtree(seen):
    """What a person using the event-tree example would see: the figures
    the app computed, the split its rule made, one undo for an edit and
    its split, the panel, a refusal, Save and Open, a p typed on the
    drawing and one out of bounds, and a split longer than the default
    follow-up bound."""
    def fail(step):
        raise SystemExit(f"event tree, {step}: " + json.dumps(seen[step]))

    def drawn(figs, want):
        # A vertex's text is its label then its figure, the figure in full
        # last when it is cut; an edge's is its figure alone.
        return all(figs.get(k) is not None and (figs[k] == v if v.startswith("p = ") else figs[k].endswith(v)) for k, v in want.items())

    opened = {"fire": "P = 1", "detected": "P = 0.8", "contained": "P = 0.4, branches sum to 0.9", "minor": "P = 0.24", "major": "P = 0.52", "loss": "P = 0.2", "b1": "p = 0.8", "b6": "p = 0.3"}
    o = seen["opened"]
    if not drawn(o["figures"], opened) or o["unbalanced"] != ["contained"] or o["status"] != "" or not o["panel"].startswith("Select"):
        fail("opened")
    if len(seen["dropped"]["added"]) != 1 or seen["dropped"]["status"] != "":
        fail("dropped")
    c = seen["connected"]
    # The split is in steps of 0.0001: the branches already there take
    # the share rounded down, the new one what is left, so they sum to 1.
    third = "p = 0.3333"
    if len(c["branch"]) != 1 or not drawn(c["figures"], {"b3": third, "b4": third, c["branch"][0]: "p = 0.3334", "contained": "P = 0.2666, branches sum to 0.9", "major": "P = 0.3466"}) or c["status"] != "" or c["unbalanced"] != ["contained"]:
        fail("connected")
    u = seen["undone"]
    if u["edges"] != 6 or not drawn(u["figures"], {"b3": "p = 0.5", "b4": "p = 0.5", "contained": "P = 0.4, branches sum to 0.9", "major": "P = 0.52"}):
        fail("undone")
    if seen["undoneTwice"]["vertices"] != 6:
        fail("undoneTwice")
    lines = seen["selected"].split("\n")
    if lines[0] != "detected: P = 0.8" or sorted(lines[1:]) != ["  → contained, p = 0.5", "  → major damage, p = 0.5"]:
        fail("selected")
    f = seen["forbidden"]
    if f["edges"] != f["edgesBefore"] or f["status"] != "no edge kind joins these vertices":
        fail("forbidden")
    if dict(seen["saved"]) != {"b1": "0.8", "b2": "0.2", "b3": "0.5", "b4": "0.5", "b5": "0.6", "b6": "0.3"}:
        fail("saved")
    if not drawn(seen["reopened"], {k: v for k, v in opened.items() if not k.startswith("b")}):
        fail("reopened")
    r = seen["retyped"]
    if r["started"] != "0.6" or not drawn(r["figures"], {"b5": "p = 0.7", "b6": "p = 0.3", "minor": "P = 0.28", "contained": "P = 0.4"}) or r["unbalanced"] != [] or r["status"] != "":
        fail("retyped")
    ob = seen["outOfBounds"]
    if not drawn(ob["figures"], {"b5": "p = 0.7", "minor": "P = 0.28"}) or 'must be a number from 0 to 1: "1.5"' not in ob["status"]:
        fail("outOfBounds")
    ru = seen["retypeUndone"]
    if not drawn(ru["figures"], {"b5": "p = 0.6", "minor": "P = 0.24"}) or ru["unbalanced"] != ["contained"]:
        fail("retypeUndone")
    if "unknown vertex kind" not in seen["badOpen"]:
        fail("badOpen")
    w = seen["wide"]
    want = {k: "p = 0.1111" for k in w["figures"]}
    if len(w["ninth"]) == 1:
        want[w["ninth"][0]] = "p = 0.1112"
    if len(w["ninth"]) != 1 or len(w["figures"]) != 9 or w["figures"] != want or w["status"] != "" or w["unbalanced"] != []:
        fail("wide")
    wu = seen["wideUndone"]
    if wu["edges"] != 8 or any(v != "p = 0.125" for v in wu["figures"].values()):
        fail("wideUndone")


if __name__ == "__main__":
    main()
