# Attack list: realistic changes of the FORM of a BSI Grundschutz++ state, as executable mutations.
#
# Each mutation receives the parsed catalog `d` (dict, modify in place) and `ns`, a pathlib.Path to a
# private copy of the namespace directory (modify files there as bytes or text; add/remove/rename allowed).
# It may return None, or a function raw(b: bytes) -> bytes that is applied to the serialized catalog
# (serialization is json.dumps(d, ensure_ascii=False, indent=2).encode("utf-8")) for byte-level changes
# such as a BOM, another encoding, duplicate keys, NaN, comments, trailing commas.
#
# Standard library only, deterministic, no network. Every mutation changes one thing and raises if the
# base state does not contain what it targets.
#
# Classes: "form" (representation changes, every element still says the same), "content" (what something
# says changes, representation stays), "unclear" (reason given in `why`).
#
# Order: realistic first (seen in the BSI history or announced in the BSI documentation), absurd last.

import csv
import io
import json
import re
import unicodedata
import uuid as uuidlib

MUTATIONS = []


def mutation(id, title, cls, origin, why):
    def deco(fn):
        MUTATIONS.append(dict(id=id, title=title, cls=cls, origin=origin, why=why, fn=fn))
        return fn
    return deco


# --------------------------------------------------------------------------------------------------
# Helpers
# --------------------------------------------------------------------------------------------------

UUID_ID = re.compile(r"_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}")
NS_BASE = "https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek/tree/main/documentation/namespaces"


class Missing(Exception):
    """The base state lacks what a mutation targets."""


def need(cond, msg):
    if not cond:
        raise Missing(msg)
    return cond


def cat(d):
    return d["catalog"]


def walk(d):
    """Yield (element, kind, parent) for practices, groups and requirements in document order."""
    def rec(el, kind, parent):
        yield el, kind, parent
        for g in el.get("groups", []):
            yield from rec(g, "group", el)
        for c in el.get("controls", []):
            yield from rec(c, "req", el)
    for p in cat(d)["groups"]:
        yield from rec(p, "practice", cat(d))


def elements(d, kind):
    return [e for e, k, _ in walk(d) if k == kind]


def prop(el, name):
    hits = [p for p in el.get("props", []) if p["name"] == name]
    need(len(hits) == 1, f"expected one prop {name!r} on {el.get('id')}")
    return hits[0]


def has_prop(el, name):
    return any(p["name"] == name for p in el.get("props", []))


def label(el):
    return prop(el, "label")["value"]


def by_label(d, lab):
    hits = [e for e, _, _ in walk(d) if has_prop(e, "label") and label(e) == lab]
    need(len(hits) == 1, f"element with label {lab!r} not found exactly once")
    return hits[0]


def parent_of(d, el):
    for e, _, parent in walk(d):
        if e is el:
            return parent
    raise Missing("parent not found")


def part(el, name):
    hits = [p for p in el.get("parts", []) if p["name"] == name]
    need(len(hits) == 1, f"expected one part {name!r} on {el.get('id')}")
    return hits[0]


def smt(el):
    return part(el, "statement")


def first(seq, msg):
    for x in seq:
        return x
    raise Missing(msg)


def all_props(d):
    """Every prop object of requirements and of their statement parts."""
    for e in elements(d, "req"):
        yield from e.get("props", [])
        for pt in e.get("parts", []):
            yield from pt.get("props", [])


def det_uuid(name):
    """Deterministic UUID v5 for new identifiers."""
    return str(uuidlib.uuid5(uuidlib.NAMESPACE_URL, "mutation:" + name))


def rename_element_id(d, old, new):
    """Change an element id and every link and part id that uses it."""
    n = 0
    for e, _, _ in walk(d):
        if e.get("id") == old:
            e["id"] = new
            n += 1
            for pt in e.get("parts", []):
                if "id" in pt and pt["id"].startswith(old):
                    pt["id"] = new + pt["id"][len(old):]
        for ln in e.get("links", []):
            if ln["href"] == "#" + old:
                ln["href"] = "#" + new
    need(n == 1, f"id {old} not found exactly once")


# CSV files are rewritten only when the base file round-trips byte for byte through this writer, so a
# CSV mutation changes exactly the one thing it intends and not, by accident, quoting or line ends.

def _csv_dump(rows, eol, mode, delim=","):
    out = []
    for r in rows:
        fs = []
        for f in r:
            special = any(c in f for c in (delim, '"', "\r", "\n"))
            if mode == "all":
                q = True
            elif mode == "nonnumeric":
                # numbers (also "1.0" as pandas writes them) and empty cells stay unquoted
                q = not (re.fullmatch(r"\d+(\.\d+)?", f) or f == "")
            else:
                q = special
            fs.append('"' + f.replace('"', '""') + '"' if q else f)
        out.append(delim.join(fs) + eol)
    return "".join(out)


def csv_read(path):
    raw = path.read_bytes().decode("utf-8")
    rows = list(csv.reader(io.StringIO(raw, newline="")))
    eol = "\r\n" if raw.split("\n", 1)[0].endswith("\r") else "\n"
    for mode in ("minimal", "nonnumeric", "all"):
        if _csv_dump(rows, eol, mode) == raw:
            return rows, dict(eol=eol, mode=mode)
    raise Missing(f"{path.name} does not round-trip; refusing to rewrite it")


def csv_write(path, rows, info, **over):
    o = dict(info, **over)
    path.write_bytes(_csv_dump(rows, o["eol"], o["mode"], o.get("delim", ",")).encode(o.get("enc", "utf-8")))


def col(rows, name):
    need(name in rows[0], f"column {name!r} missing")
    return rows[0].index(name)


def row_by(rows, colname, value):
    i = col(rows, colname)
    hits = [r for r in rows[1:] if r[i] == value]
    need(len(hits) == 1, f"row {colname}={value!r} not found exactly once")
    return hits[0]


def replace_once(b, old, new):
    need(b.count(old) >= 1, f"pattern {old!r} not in serialization")
    return b.replace(old, new, 1)


# --------------------------------------------------------------------------------------------------
# A. Changes seen in the BSI history (generalized where noted)
# --------------------------------------------------------------------------------------------------

@mutation("csv-column-inserted-middle",
          "A new column inserted in the middle of practices.csv (between Definition and UUID)",
          "form", "history:0b9e780 2026-10-01 column Beispiel inserted in target_object_categories.csv",
          "The BSI inserted a column mid-file once; the same can happen to any namespace file. Readers "
          "that index by position shift every later column.")
def _(d, ns):
    p = ns / "practices.csv"
    rows, info = csv_read(p)
    i = col(rows, "UUID")
    rows[0].insert(i, "Beispiel")
    for r in rows[1:]:
        r.insert(i, "")
    csv_write(p, rows, info)


@mutation("csv-quote-all-tags",
          "tags.csv rewritten with every field quoted",
          "form", "history:6f7bfa3 2026-12-18 practices.csv switched to quote-all-non-numeric",
          "The exporter of practices.csv changed its quoting policy; the same exporter may reach other "
          "files. Values are unchanged after CSV decoding.")
def _(d, ns):
    p = ns / "tags.csv"
    rows, info = csv_read(p)
    need(info["mode"] == "minimal", "tags.csv is not minimally quoted")
    csv_write(p, rows, info, mode="all")


@mutation("catalog-ahead-of-csv-practices",
          "Practices RRM and RBT exist in the catalog but not in practices.csv",
          "unclear", "history:91e640d/6f7bfa3 2026-12-18 catalog commit landed before the CSV commit",
          "Reproduces the real intermediate state. Representation is unchanged; what is missing is "
          "consistency between files. The spec makes it a contradiction, not an error.")
def _(d, ns):
    p = ns / "practices.csv"
    rows, info = csv_read(p)
    k = col(rows, "Kürzel")
    for kz in ("RRM", "RBT"):
        row_by(rows, "Kürzel", kz)
        need(any(label(e) == kz for e in elements(d, "practice")), f"{kz} not a practice")
    rows[:] = [r for r in rows if r[k] not in ("RRM", "RBT")]
    csv_write(p, rows, info)


@mutation("requirement-directly-under-practice",
          "A requirement moved from its group to sit directly under the practice that also has groups",
          "unclear", "history:91e640d 2026-12-18 RRM/RBT requirements attached directly to a practice",
          "Generalizes the observed case to a practice that has groups and controls side by side. The "
          "requirement text is unchanged, but its group membership (a fact) disappears.")
def _(d, ns):
    p = by_label(d, "GC")
    g = by_label(d, "GC.2")
    need(len(g["controls"]) >= 2, "GC.2 needs two requirements")
    r = g["controls"].pop(0)
    need("controls" not in p, "GC already has controls")
    p["controls"] = [r]


@mutation("ids-back-to-kennung-form",
          "Every practice, group and requirement id goes back to the readable form (GC, GC.1, GC.1.1)",
          "form", "history:91e640d 2026-12-18 ids switched from kennung to _uuid, reversed",
          "The id form already flipped once in one commit. Labels, alt-identifiers and UUIDs stay; links "
          "and part ids follow the new ids.")
def _(d, ns):
    mapping = {e["id"]: label(e) for e, _, _ in walk(d)}
    need(len(set(mapping.values())) == len(mapping), "labels are not unique")
    for old, new in mapping.items():
        rename_element_id(d, old, new)


@mutation("one-requirement-back-to-kennung-form",
          "One requirement (GC.1.2) uses its readable label as id while all others keep _uuid",
          "form", "history:91e640d 2026-12-18 mixed forms in one state (risk.1.1-prm1)",
          "A partial migration or a hand-edited element mixes forms. The spec reads form per element; a "
          "guard may or may not treat a newly mixed state as a new form.")
def _(d, ns):
    r = by_label(d, "GC.1.2")
    rename_element_id(d, r["id"], "GC.1.2")


@mutation("group-label-number-only",
          "Group labels shrink from 'GC.1' to '1'",
          "unclear", "history:91e640d 2026-12-18 group label was '1' before, 'GC.1' after; reversed",
          "Same group, shorter label. Form if the label is a display string; content because the kennung "
          "fact of every group changes.")
def _(d, ns):
    gs = elements(d, "group")
    need(gs, "no groups")
    for g in gs:
        pr = prop(g, "label")
        need("." in pr["value"], f"group label {pr['value']} has no dot")
        pr["value"] = pr["value"].rsplit(".", 1)[1]


@mutation("practice-description-to-label-remarks",
          "Practice description moves from part 'overview' back to the remarks of prop 'label'",
          "form", "history:91e640d 2026-12-18 description moved from label.remarks to part overview; reversed",
          "Pure relocation of the same text. Exactly the kind of move a generator rewrite produces.")
def _(d, ns):
    for p in elements(d, "practice"):
        ov = part(p, "overview")
        prop(p, "label")["remarks"] = ov["prose"]
        p["parts"].remove(ov)
        if not p["parts"]:
            del p["parts"]


@mutation("statement-part-id-suffix-stm",
          "Statement part ids use the suffix _stm instead of _smt",
          "form", "history:91e640d 2026-12-18 suffix changed _stm -> _smt; doc:OSCAL-Felder-BSI.md 2.5 both exist",
          "The documentation itself names both conventions; a regeneration with the Kernel tooling would "
          "write _stm again.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        s = smt(r)
        if s.get("id", "").endswith("_smt"):
            s["id"] = s["id"][:-4] + "_stm"
            n += 1
    need(n > 0, "no _smt part ids")


@mutation("param-id-old-form",
          "Parameter id of GC.1.1 back to 'gc.1.1-prm1' (insert placeholder follows)",
          "form", "history:91e640d 2026-12-18 parameter ids changed 224 of 225; risk.1.1-prm1 kept old form",
          "Parameter ids already changed twice (93fbe83, 91e640d). Text and binding stay equal.")
def _(d, ns):
    r = by_label(d, "GC.1.1")
    pa = r["params"][0]
    old = pa["id"]
    need(UUID_ID.fullmatch(old), "param id not in uuid form")
    pa["id"] = "gc.1.1-prm1"
    s = smt(r)
    need(old in s["prose"], "param not used in prose")
    s["prose"] = s["prose"].replace(old, "gc.1.1-prm1")


@mutation("param-alt-identifier-equals-requirement",
          "Parameter alt-identifier set to the UUID of its requirement",
          "unclear", "history:0dd4442 2026-08-13 before this, parameter alt-identifier equalled the requirement UUID",
          "Reverts the observed fix. The parameter says the same, but its alt fact changes and now "
          "contradicts its own _uuid id.")
def _(d, ns):
    r = by_label(d, "GC.1.1")
    prop(r["params"][0], "alt-identifier")["value"] = prop(r, "alt-identifier")["value"]


@mutation("param-key-order",
          "Parameter keys reordered (id, props, label -> id, label, props everywhere)",
          "form", "history:c770407 2026-12-08 and 91e640d 2026-12-18 parameter key order flipped twice",
          "JSON object order carries no meaning (RFC 8259); the spec requires invariance.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        for i, pa in enumerate(r.get("params", [])):
            if list(pa)[:3] == ["id", "props", "label"]:
                r["params"][i] = {k: pa[k] for k in ["id", "label", "props"] + [k for k in pa if k not in ("id", "label", "props")]}
                n += 1
    need(n > 0, "no params with key order id, props, label")


@mutation("prop-order-label-last",
          "On every requirement the prop 'label' moves after 'alt-identifier'",
          "form", "history:91e640d 2026-12-18 prop order changed (alt-identifier first -> label first)",
          "List order of props is not meaningful for named props; generators reorder them.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        ps = r["props"]
        if ps and ps[0]["name"] == "label" and ps[1]["name"] == "alt-identifier":
            ps[0], ps[1] = ps[1], ps[0]
            n += 1
    need(n > 0, "no requirement with label first")


@mutation("class-renamed-kernel-g0",
          "Requirement class 'BSI-Stand-der-Technik-Kernel' renamed to 'BSI-Stand-der-Technik-Kernel-G0'",
          "form", "history:9fb19de 2026-10-23 class renamed from ...-Kernel-G0 to ...-Kernel; reversed",
          "The class names the source catalog and has been renamed before.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        if r.get("class") == "BSI-Stand-der-Technik-Kernel":
            r["class"] = "BSI-Stand-der-Technik-Kernel-G0"
            n += 1
    need(n > 0, "no Kernel class")


@mutation("group-uuid-reassigned",
          "Group GC.1 gets a new UUID (id and alt-identifier)",
          "unclear", "history:91e640d 2026-12-18 19 groups got new UUIDs although the doc calls them stable",
          "Nothing the group says changes, but its key does. Form from the reader's view, identity break "
          "from the fact book's view.")
def _(d, ns):
    g = by_label(d, "GC.1")
    new = det_uuid("group-GC.1")
    rename_element_id(d, g["id"], "_" + new)
    prop(g, "alt-identifier")["value"] = new


@mutation("group-uuid-shared-across-practices",
          "Group STM.1 reuses the UUID of group GC.1",
          "unclear", "history:before 91e640d (until c770407) 140 groups shared 120 UUIDs; doc 2.2 forbids it",
          "Old behavior coming back. The id of STM.1 must stay unique, so only alt-identifier is shared; "
          "for _uuid ids that makes id and alt-identifier disagree.")
def _(d, ns):
    a = by_label(d, "GC.1")
    b = by_label(d, "STM.1")
    prop(b, "alt-identifier")["value"] = prop(a, "alt-identifier")["value"]


@mutation("oscal-version-bump",
          "metadata.oscal-version 1.2.3 -> 1.3.0",
          "form", "history:91e640d 2026-12-18 oscal-version 1.1.3 -> 1.2.3",
          "Model version bumps happen with tool upgrades and can bring new fields.")
def _(d, ns):
    m = cat(d)["metadata"]
    need(m["oscal-version"] == "1.2.3", "unexpected oscal-version")
    m["oscal-version"] = "1.3.0"


@mutation("last-modified-nanoseconds",
          "metadata.last-modified with nanosecond fraction (2026-12-18T06:16:05.123456789Z)",
          "form", "history:until 93fbe83 2026-11-23 last-modified had 8-9 fractional digits; c770407 whole seconds",
          "Timestamp precision changed once already; the doc demands whole seconds.")
def _(d, ns):
    m = cat(d)["metadata"]
    need(re.fullmatch(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ", m["last-modified"]), "unexpected timestamp")
    m["last-modified"] = m["last-modified"][:-1] + ".123456789Z"


@mutation("back-matter-resource-uuid-changed",
          "Back-matter resource UUID and the metadata link pointing to it change",
          "form", "history:every catalog commit 8f0bcd1..91e640d regenerated the resource UUID",
          "Happens in every published state; a guard must not stop for it.")
def _(d, ns):
    res = cat(d)["back-matter"]["resources"][0]
    old = res["uuid"]
    new = det_uuid("resource")
    res["uuid"] = new
    ln = first((l for l in cat(d)["metadata"]["links"] if l["href"] == "#" + old), "metadata link missing")
    ln["href"] = "#" + new


@mutation("root-uuid-changed",
          "Top-level catalog uuid changes, nothing else",
          "content", "history:every catalog commit; doc:OSCAL-Felder-BSI.md 1.7 new root UUID per version",
          "Control: version identity changes with every publication. Classified content because it "
          "announces a new version; the fact book does not read it.")
def _(d, ns):
    cat(d)["uuid"] = det_uuid("root")


@mutation("result-spec-label-to-insert-form",
          "In GC.1.1 result_specification the label placeholder becomes an insert placeholder",
          "form", "history:91e640d 2026-12-18 result/result_specification use the insert form 'vereinzelt'",
          "Both placeholder forms already coexist; a generator switching one field to the insert form "
          "must not change text hash or binding.")
def _(d, ns):
    r = by_label(d, "GC.1.1")
    rs = prop(smt(r), "result_specification")
    need(rs["value"] == "nach {{einem anerkannten Standard}}", "unexpected result_specification")
    rs["value"] = "nach {{ insert: param, %s }}" % r["params"][0]["id"]


@mutation("label-placeholder-mismatch",
          "Label placeholder in GC.1.1 result_specification no longer matches the parameter label",
          "content", "history:12 states between 8f0bcd1 and 91e640d had 1-2 such mismatches",
          "Grammatical case changed inside the placeholder ('einen' vs 'einem'). Changes what the text "
          "says and produces the contradiction platzhalter-ohne-parameter.")
def _(d, ns):
    r = by_label(d, "GC.1.1")
    rs = prop(smt(r), "result_specification")
    need("{{einem anerkannten Standard}}" in rs["value"], "placeholder missing")
    rs["value"] = rs["value"].replace("{{einem anerkannten Standard}}", "{{einen anerkannten Standard}}")


@mutation("statement-practice-prop-removed",
          "The statement prop 'practice' disappears from every requirement",
          "form", "history:91e640d 2026-12-18 prop 'practice' was added to every statement; reversed",
          "Redundant prop (doc: 'im Bestand meist aus der Gruppe abgeleitet'); can vanish as fast as it came.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        s = smt(r)
        before = len(s["props"])
        s["props"] = [p for p in s["props"] if p["name"] != "practice"]
        n += before - len(s["props"])
    need(n > 0, "no practice props")


# --------------------------------------------------------------------------------------------------
# B. Changes the BSI documentation announces or allows (doc:OSCAL-Felder-BSI.md at 6d4a2b8)
# --------------------------------------------------------------------------------------------------

@mutation("vocab-ns-legacy-bsi-url",
          "Vocabulary props use ns https://bsi.bund.de/ns/sdt/vocabulary/<file>.csv",
          "form", "doc:OSCAL-Felder-BSI.md 1.3 legacy namespace still accepted by the overlay",
          "The documented legacy namespace; older tooling still writes it.")
def _(d, ns):
    n = 0
    for p in all_props(d):
        if p.get("ns", "").startswith(NS_BASE + "/"):
            p["ns"] = "https://bsi.bund.de/ns/sdt/vocabulary/" + p["ns"].rsplit("/", 1)[1]
            n += 1
    need(n > 0, "no vocabulary props")


@mutation("vocab-ns-dropped-sec-level",
          "Prop sec_level loses its ns",
          "form", "doc:OSCAL-Felder-BSI.md 1.2 ns is a BSI rule, not OSCAL; without ns the prop counts as OSCAL",
          "Same name and value, different namespace semantics. Readers matching on name only see nothing.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        p = prop(r, "sec_level")
        need("ns" in p, "sec_level without ns")
        del p["ns"]
        n += 1
    need(n > 0, "no sec_level")


@mutation("threats-legacy-threat-id",
          "Prop 'threats' renamed to the legacy name 'threat_id'",
          "form", "doc:OSCAL-Felder-BSI.md 2.3 threat_id is the legacy spelling that is still read",
          "A threat mapping run with older tooling writes the old name; the values are identical.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        for p in r.get("props", []):
            if p["name"] == "threats":
                p["name"] = "threat_id"
                p["ns"] = NS_BASE
                n += 1
    need(n > 0, "no threats props")


@mutation("statement-split-into-items",
          "GC.1.2 statement prose split into a lead text and one 'item' part",
          "unclear", "doc:OSCAL-Felder-BSI.md 2.5 part item under the statement; spec 4.3 says untested",
          "If the split is at a space, the joined statement text is byte-equal; but the document shape is "
          "new and no real state had items.")
def _(d, ns):
    r = by_label(d, "GC.1.2")
    s = smt(r)
    words = s["prose"].split(" ")
    need(len(words) > 6, "statement too short")
    cut = len(words) // 2
    s["prose"] = " ".join(words[:cut])
    s["parts"] = [{"id": s["id"] + ".a", "name": "item",
                   "props": [{"name": "label", "value": "a)"}],
                   "prose": " ".join(words[cut:])}]


@mutation("assessment-objective-part-added",
          "Requirement GC.1.1 gets a part 'assessment-objective'",
          "unclear", "doc:OSCAL-Felder-BSI.md 2.7 assessment parts in the control layer",
          "New content the fact book does not read. A new part name is a form change for a strict reader.")
def _(d, ns):
    r = by_label(d, "GC.1.1")
    r["parts"].append({"id": r["id"] + "_obj", "name": "assessment-objective",
                       "prose": "Es ist festzustellen, ob ein ISMS errichtet ist."})


@mutation("requirement-withdrawn",
          "GC.1.2 withdrawn: prop status=withdrawn, parts removed, link moved-to GC.1.1",
          "unclear", "doc:OSCAL-Felder-BSI.md 2.3 status withdrawn, parts omitted; 1.6 rel moved-to",
          "Documented lifecycle state never seen in data. Content (the requirement is gone) expressed by "
          "a form never used before.")
def _(d, ns):
    r = by_label(d, "GC.1.2")
    t = by_label(d, "GC.1.1")
    r["props"].append({"name": "status", "value": "withdrawn"})
    del r["parts"]
    r.setdefault("links", []).append({"href": "#" + t["id"], "rel": "moved-to"})


@mutation("catalog-level-controls",
          "A requirement moved from its group to catalog.controls (no practice)",
          "unclear", "doc:OSCAL-Felder-BSI.md 2.1 catalog.controls = 'Anforderungen ohne Gruppe'",
          "Allowed by OSCAL and the BSI doc, never seen. The requirement loses its practice: placement "
          "change that alters a fact.")
def _(d, ns):
    g = by_label(d, "DEV.1")
    need(len(g["controls"]) >= 2, "DEV.1 needs two requirements")
    cat(d)["controls"] = [g["controls"].pop()]


# --------------------------------------------------------------------------------------------------
# C. Props, parts, links: names, cardinality, placement, order
# --------------------------------------------------------------------------------------------------

@mutation("prop-name-hyphenated",
          "Statement prop 'action_word' renamed to OSCAL-style 'action-word'",
          "form", "oscal:prop/@name (OSCAL names use hyphens; BSI uses underscores)",
          "An alignment with OSCAL naming conventions is plausible; the value is unchanged.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        for p in smt(r)["props"]:
            if p["name"] == "action_word":
                p["name"] = "action-word"
                n += 1
    need(n > 0, "no action_word")


@mutation("modal-verb-moved-to-control",
          "Prop 'modal_verb' moved from the statement part to the requirement props",
          "form", "conceivable",
          "Placement of props between control and statement is a modelling choice the BSI made once and "
          "can revise; the value is the same.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        s = smt(r)
        mv = [p for p in s["props"] if p["name"] == "modal_verb"]
        if mv:
            s["props"].remove(mv[0])
            r["props"].append(mv[0])
            n += 1
    need(n > 0, "no modal_verb")


@mutation("tags-one-prop-per-value",
          "Comma lists in 'tags' split into one prop per tag",
          "form", "oscal:prop is repeatable; doc:OSCAL-Felder-BSI.md 2.3 says one prop per requirement",
          "One prop with a comma list vs. repeated props is the classic one-to-many representation choice.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        out = []
        for p in r["props"]:
            if p["name"] == "tags" and "," in p["value"]:
                for v in p["value"].split(","):
                    out.append(dict(p, value=v.strip()))
                n += 1
            else:
                out.append(p)
        r["props"] = out
    need(n > 0, "no multi-value tags")


@mutation("threats-semicolon-separator",
          "Multi-value 'threats' separated by '; ' instead of ', '",
          "form", "conceivable",
          "German locale tools use semicolons as list separators; the doc's example uses commas.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        for p in r["props"]:
            if p["name"] == "threats" and ", " in p["value"]:
                p["value"] = p["value"].replace(", ", "; ")
                n += 1
    need(n > 0, "no multi-value threats")


@mutation("toc-list-no-space-after-comma",
          "Multi-value 'target_object_categories' written without space after the comma",
          "form", "conceivable",
          "Different join(',') in a generator; spec trims items so the fact book should be equal.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        for p in smt(r)["props"]:
            if p["name"] == "target_object_categories" and ", " in p["value"]:
                p["value"] = p["value"].replace(", ", ",")
                n += 1
    need(n > 0, "no multi-value target_object_categories")


@mutation("threat-id-without-space",
          "Threat ids written 'G0.18' instead of 'G 0.18' in the catalog",
          "form", "conceivable",
          "Id shape drift in a closed vocabulary key: the catalog no longer matches column ID of "
          "basethreats.csv although it means the same threat.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        for p in r["props"]:
            if p["name"] == "threats" and "G 0." in p["value"]:
                p["value"] = p["value"].replace("G 0.", "G0.")
                n += 1
    need(n > 0, "no threats")


@mutation("guidance-part-renamed-discussion",
          "Part 'guidance' renamed to 'discussion' (SP 800-53 style)",
          "form", "oscal:part/@name (NIST SP 800-53 catalogs use 'guidance'; other catalogs 'discussion')",
          "Same text, different part name; the reader would silently lose the erlaeuterung hash.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        for pt in r["parts"]:
            if pt["name"] == "guidance":
                pt["name"] = "discussion"
                n += 1
    need(n > 0, "no guidance")


@mutation("link-href-old-kennung-target",
          "Links point to '#GC.2.2' (readable id) while ids stay in _uuid form",
          "form", "history:before 91e640d hrefs were '#<kennung>'; doc:1.6 href is '#<id>'",
          "A link generator not migrated with the ids; the target exists only as a label.")
def _(d, ns):
    lab_of = {e["id"]: label(e) for e in elements(d, "req")}
    n = 0
    for r in elements(d, "req"):
        for ln in r.get("links", []):
            if ln["href"][1:] in lab_of:
                ln["href"] = "#" + lab_of[ln["href"][1:]]
                n += 1
    need(n > 0, "no links")


@mutation("empty-controls-list-on-leaf",
          "Every leaf requirement gets an empty 'controls': []",
          "form", "oscal:control/controls (optional array; empty arrays are legal JSON but not OSCAL-idiomatic)",
          "Generators that always emit containers. No requirement changes.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        if "controls" not in r:
            r["controls"] = []
            n += 1
    need(n > 0, "no leaves")


@mutation("practices-wrapped-in-root-group",
          "All practices wrapped in one top-level group 'Grundschutz++'",
          "form", "doc:OSCAL-Felder-BSI.md 2.2 top-level groups may be practices or a custom chapter structure",
          "A profile with merge.custom produces this; every element says the same, one level deeper.")
def _(d, ns):
    u = det_uuid("root-group")
    cat(d)["groups"] = [{"id": "_" + u, "title": "Grundschutz++",
                         "props": [{"name": "label", "value": "GSPP"},
                                   {"name": "alt-identifier", "value": u}],
                         "groups": cat(d)["groups"]}]


@mutation("group-nested-in-group",
          "Group GC.2 moved inside group GC.1 (topic within topic)",
          "unclear", "oscal:group/groups (nesting allowed to any depth)",
          "Depth of groups is new; the nearest-group fact of its requirements changes.")
def _(d, ns):
    p = by_label(d, "GC")
    a = by_label(d, "GC.1")
    b = by_label(d, "GC.2")
    p["groups"].remove(b)
    a["groups"] = [b]


# --------------------------------------------------------------------------------------------------
# D. Identifiers
# --------------------------------------------------------------------------------------------------

@mutation("uuid-uppercase-one-requirement",
          "GC.1.2: id and alt-identifier in uppercase hex (links follow)",
          "form", "conceivable (Windows/.NET Guid formatting, Excel)",
          "RFC 9562 compares UUIDs case-insensitively; the spec requires lowercase.")
def _(d, ns):
    r = by_label(d, "GC.1.2")
    u = prop(r, "alt-identifier")["value"]
    rename_element_id(d, r["id"], "_" + u.upper())
    prop(r, "alt-identifier")["value"] = u.upper()


@mutation("id-uuid-without-underscore",
          "GC.1.2 id written as bare '<uuid>' without the leading underscore",
          "form", "doc:OSCAL-Felder-BSI.md 1.1 token rule (no leading digit); conceivable",
          "Falls out of the uuid-form pattern; a per-element form test would read it as a kennung.")
def _(d, ns):
    r = by_label(d, "GC.1.2")
    need(r["id"][0] == "_", "id has no underscore")
    rename_element_id(d, r["id"], r["id"][1:])


@mutation("requirement-uuid-reassigned",
          "GC.1.2 gets a new UUID (id and alt-identifier, links follow)",
          "unclear", "history:91e640d 2026-12-18 group UUIDs reassigned; generalized to a requirement",
          "Nothing said changes; the key does. Exactly the case the substitute key/bridge exists for.")
def _(d, ns):
    r = by_label(d, "GC.1.2")
    u = det_uuid("req-GC.1.2")
    rename_element_id(d, r["id"], "_" + u)
    prop(r, "alt-identifier")["value"] = u


@mutation("alt-identifier-mismatch",
          "GC.1.2 alt-identifier differs from the UUID in its id",
          "unclear", "doc:OSCAL-Felder-BSI.md 2.3 alt-identifier must equal the id UUID",
          "Contradiction inside one element; which UUID is the key is unclear.")
def _(d, ns):
    r = by_label(d, "GC.1.2")
    prop(r, "alt-identifier")["value"] = det_uuid("alt-mismatch")


# --------------------------------------------------------------------------------------------------
# E. Closed value sets
# --------------------------------------------------------------------------------------------------

@mutation("effort-level-as-number",
          "Prop effort_level value is a JSON number (3) instead of a string ('3')",
          "form", "oscal:prop/@value is a string; conceivable (pandas/typed export)",
          "Type drift in a generator that reads the CSV with numeric inference.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        p = prop(r, "effort_level")
        p["value"] = int(p["value"])
        n += 1
    need(n > 0, "no effort_level")


@mutation("modal-verb-lowercase",
          "modal_verb values lowercase ('muss', 'sollte', 'kann')",
          "form", "conceivable",
          "Casing of a closed value; modal_verbs.csv still lists uppercase.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        for p in smt(r)["props"]:
            if p["name"] == "modal_verb":
                p["value"] = p["value"].lower()
                n += 1
    need(n > 0, "no modal_verb")


@mutation("sec-level-value-renamed",
          "sec_level value 'normal-SdT' renamed to 'normal' everywhere",
          "unclear", "conceivable (security_level.csv Begriff renamed together)",
          "Every requirement keeps its level, only the label of the level changes. Form for a human, "
          "content for a fact book that stores the raw value.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        p = prop(r, "sec_level")
        if p["value"] == "normal-SdT":
            p["value"] = "normal"
            n += 1
    need(n > 0, "no normal-SdT")


@mutation("sec-level-nfd",
          "sec_level value 'erhöht' written decomposed (o + U+0308)",
          "form", "conceivable (macOS file names, some web forms produce NFD)",
          "Looks identical; a closed value is not passed through norm(), so the Mn check may never see it.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        p = prop(r, "sec_level")
        if p["value"] == "erhöht":
            p["value"] = unicodedata.normalize("NFD", p["value"])
            n += 1
    need(n > 0, "no erhöht")


@mutation("security-target-new-level",
          "One confidentiality value becomes '3' (outside 0..2)",
          "unclear", "conceivable (security_targets_levels.csv gains a level)",
          "A new value in a closed set; may be content (finer scale) or an error.")
def _(d, ns):
    r = by_label(d, "ASST.1.1")
    p = prop(r, "confidentiality")
    p["value"] = "3"


# --------------------------------------------------------------------------------------------------
# F. Texts: whitespace, Unicode, micro-syntax
# --------------------------------------------------------------------------------------------------

@mutation("title-nfd",
          "Title of a requirement with umlauts written in NFD",
          "form", "conceivable",
          "Canonically equivalent text; the spec rejects combining marks in normalized strings.")
def _(d, ns):
    r = first((e for e in elements(d, "req") if unicodedata.normalize("NFD", e["title"]) != e["title"]),
              "no title with precomposed characters")
    r["title"] = unicodedata.normalize("NFD", r["title"])


@mutation("zero-width-space-in-statement",
          "A U+200B ZERO WIDTH SPACE inserted between two words of GC.1.2's statement",
          "form", "conceivable (copy from web editors / Word)",
          "Invisible, not White_Space in Unicode, so it changes the text hash although the text reads "
          "identically.")
def _(d, ns):
    s = smt(by_label(d, "GC.1.2"))
    need(" " in s["prose"], "no space")
    s["prose"] = s["prose"].replace(" ", " \u200b", 1)


@mutation("nbsp-in-title",
          "Spaces in GC.1.1's title replaced by U+00A0",
          "form", "conceivable (Word export); 31 NBSP already in the base state",
          "Whitespace-equivalent under the spec's norm(); byte-different.")
def _(d, ns):
    r = by_label(d, "GC.1.1")
    need(" " in r["title"], "no space in title")
    r["title"] = r["title"].replace(" ", "\u00a0")


@mutation("soft-hyphen-in-statement",
          "A soft hyphen (U+00AD) inserted inside a long word in GC.1.1's statement",
          "form", "conceivable; 22 soft hyphens already in the base state",
          "Invisible hyphenation hint; not white space, so the text hash changes.")
def _(d, ns):
    s = smt(by_label(d, "GC.1.1"))
    need("Aufrechterhaltung" in s["prose"], "word missing")
    s["prose"] = s["prose"].replace("Aufrechterhaltung", "Aufrecht\u00aderhaltung", 1)


@mutation("placeholder-compact-spacing",
          "Insert placeholders written '{{insert: param, X}}' without inner spaces",
          "form", "oscal:insert (Markdown placeholder whitespace is free)",
          "Different template engine, same placeholder.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        s = smt(r)
        new = re.sub(r"\{\{ insert: param, ([^ }]+) \}\}", r"{{insert: param, \1}}", s.get("prose", ""))
        if new != s.get("prose", ""):
            s["prose"] = new
            n += 1
    need(n > 0, "no insert placeholders")


@mutation("typographic-quotes-normalized",
          "German quotes „…“ in all guidance texts replaced by straight quotes",
          "unclear", "conceivable",
          "Typography or content? The words are the same, the characters are not.")
def _(d, ns):
    n = 0
    for r in elements(d, "req"):
        for pt in r["parts"]:
            p = pt.get("prose", "")
            if "„" in p or "“" in p:
                pt["prose"] = p.replace("„", '"').replace("“", '"')
                n += 1
    need(n > 0, "no German quotes")


@mutation("markdown-emphasis-in-statement",
          "Modal verb in GC.1.1's statement emphasized as **MUSS**",
          "unclear", "doc:OSCAL-Felder-BSI.md 1.1 statement prose is Markup-Text (Markdown)",
          "Rendered text identical except emphasis; raw text differs.")
def _(d, ns):
    s = smt(by_label(d, "GC.1.1"))
    need(" MUSS " in s["prose"], "no MUSS")
    s["prose"] = s["prose"].replace(" MUSS ", " **MUSS** ", 1)


# --------------------------------------------------------------------------------------------------
# G. CSV namespace files
# --------------------------------------------------------------------------------------------------

@mutation("csv-header-uuid-lowercase",
          "target_object_categories.csv header 'UUID' renamed to 'uuid'",
          "form", "history:basethreats.csv already uses 'uuid' while other files use 'UUID'",
          "Harmonizing header case across files is an obvious clean-up.")
def _(d, ns):
    p = ns / "target_object_categories.csv"
    rows, info = csv_read(p)
    rows[0][col(rows, "UUID")] = "uuid"
    csv_write(p, rows, info)


@mutation("csv-header-nfd",
          "practices.csv header 'Kürzel' written in NFD",
          "form", "conceivable (macOS)",
          "Looks identical; byte-different header name. Headers are not passed through norm().")
def _(d, ns):
    p = ns / "practices.csv"
    rows, info = csv_read(p)
    rows[0][col(rows, "Kürzel")] = unicodedata.normalize("NFD", "Kürzel")
    csv_write(p, rows, info)


@mutation("csv-read-column-removed",
          "target_object_categories.csv: column ChildOfUUID removed",
          "unclear", "conceivable",
          "A read column disappears; the parent relation is lost. Form change with content loss.")
def _(d, ns):
    p = ns / "target_object_categories.csv"
    rows, info = csv_read(p)
    i = col(rows, "ChildOfUUID")
    for r in rows:
        del r[i]
    csv_write(p, rows, info)


@mutation("csv-semicolon-delimiter",
          "tags.csv uses ';' as delimiter",
          "form", "conceivable (German Excel 'CSV (Trennzeichen-getrennt)')",
          "The most common Excel-in-Germany change.")
def _(d, ns):
    p = ns / "tags.csv"
    rows, info = csv_read(p)
    csv_write(p, rows, info, delim=";")


@mutation("csv-bom",
          "action_words.csv starts with a UTF-8 BOM",
          "form", "conceivable (Excel 'CSV UTF-8')",
          "Excel writes a BOM; the first header becomes '\\ufeffInfinitiv' for naive readers.")
def _(d, ns):
    p = ns / "action_words.csv"
    b = p.read_bytes()
    need(not b.startswith(b"\xef\xbb\xbf"), "already BOM")
    p.write_bytes(b"\xef\xbb\xbf" + b)


@mutation("csv-cp1252",
          "target_object_categories.csv encoded as Windows-1252",
          "form", "conceivable (Excel 'CSV (Trennzeichen-getrennt)' on Windows)",
          "Same characters, other encoding; invalid UTF-8 for umlauts.")
def _(d, ns):
    p = ns / "target_object_categories.csv"
    t = p.read_bytes().decode("utf-8")
    p.write_bytes(t.encode("cp1252"))


@mutation("csv-crlf-to-lf",
          "action_words.csv line ends CRLF -> LF",
          "form", "conceivable (git autocrlf, Unix tooling); files already differ in line ends",
          "Record terminator change only.")
def _(d, ns):
    p = ns / "action_words.csv"
    rows, info = csv_read(p)
    need(info["eol"] == "\r\n", "not CRLF")
    csv_write(p, rows, info, eol="\n")


@mutation("csv-trailing-empty-line",
          "tags.csv ends with an extra empty line",
          "form", "conceivable",
          "A blank last line; the spec makes it a row with one field (error).")
def _(d, ns):
    p = ns / "tags.csv"
    b = p.read_bytes()
    need(b.endswith(b"\n"), "no final newline")
    p.write_bytes(b + b"\n")


@mutation("csv-duplicate-row",
          "tags.csv: the row 'Zero Trust' appears twice",
          "form", "conceivable (merge of two exports)",
          "Duplicate rows say nothing new; the spec rejects duplicate lookup keys.")
def _(d, ns):
    p = ns / "tags.csv"
    rows, info = csv_read(p)
    r = row_by(rows, "Tag", "Zero Trust")
    rows.insert(rows.index(r) + 1, list(r))
    csv_write(p, rows, info)


@mutation("csv-number-as-float",
          "practices.csv Nummerierung written as '1.0', '2.0', ...",
          "form", "conceivable (pandas writes floats when a numeric column contains NaN)",
          "Classic pandas artefact; the number is the same.")
def _(d, ns):
    p = ns / "practices.csv"
    rows, info = csv_read(p)
    i = col(rows, "Nummerierung")
    for r in rows[1:]:
        need(r[i].isdigit(), "non-digit Nummerierung")
        r[i] = r[i] + ".0"
    csv_write(p, rows, info)


@mutation("csv-uuid-uppercase",
          "target_object_categories.csv UUID column in uppercase hex",
          "form", "conceivable (Excel / .NET)",
          "Same UUIDs, other case.")
def _(d, ns):
    p = ns / "target_object_categories.csv"
    rows, info = csv_read(p)
    i = col(rows, "UUID")
    for r in rows[1:]:
        r[i] = r[i].upper()
    csv_write(p, rows, info)


@mutation("csv-lookup-cell-trailing-space",
          "target_object_categories.csv cell 'IT-Systeme' gets a trailing space",
          "form", "conceivable (manual edit in Excel)",
          "Lookup cell differs only in white space; equal under norm().")
def _(d, ns):
    p = ns / "target_object_categories.csv"
    rows, info = csv_read(p)
    r = row_by(rows, "Zielobjekt", "IT-Systeme")
    r[col(rows, "Zielobjekt")] = "IT-Systeme "
    csv_write(p, rows, info)


@mutation("csv-file-renamed",
          "target_object_categories.csv renamed to target_object_category.csv",
          "form", "conceivable (naming clean-up; catalog ns URLs still name the old file)",
          "The file moves, its content stays.")
def _(d, ns):
    p = ns / "target_object_categories.csv"
    need(p.exists(), "file missing")
    p.rename(ns / "target_object_category.csv")


@mutation("txt-related-crlf-cp1252",
          "related.txt saved as Windows-1252 with CRLF",
          "form", "conceivable",
          "TXT files are documentation; the doc says UTF-8.")
def _(d, ns):
    p = ns / "related.txt"
    t = p.read_bytes().decode("utf-8")
    p.write_bytes(t.replace("\n", "\r\n").encode("cp1252"))


@mutation("toc-uuid-reassigned-in-csv",
          "target_object_categories.csv: 'IT-Systeme' gets a new UUID",
          "unclear", "history:91e640d group UUIDs reassigned; generalized to vocabulary keys",
          "Same category, new key; children referencing it via ChildOfUUID are left dangling.")
def _(d, ns):
    p = ns / "target_object_categories.csv"
    rows, info = csv_read(p)
    r = row_by(rows, "Zielobjekt", "IT-Systeme")
    r[col(rows, "UUID")] = det_uuid("toc-it")
    csv_write(p, rows, info)


@mutation("csv-tag-used-but-removed",
          "tags.csv loses the row 'Produktbeschreibung' still used by 100+ requirements",
          "unclear", "history:91a7e50 2026-08-13 three tags removed from tags.csv",
          "CSV ahead of the catalog (or behind); representation unchanged.")
def _(d, ns):
    p = ns / "tags.csv"
    rows, info = csv_read(p)
    r = row_by(rows, "Tag", "Produktbeschreibung")
    rows.remove(r)
    csv_write(p, rows, info)


# --------------------------------------------------------------------------------------------------
# H. Content changes: the control group
# --------------------------------------------------------------------------------------------------

@mutation("content-statement-reworded",
          "GC.1.2 statement: one word changed",
          "content", "conceivable", "Control: a requirement says something else.")
def _(d, ns):
    s = smt(by_label(d, "GC.1.2"))
    need("Verfahren" in s["prose"], "word missing")
    s["prose"] = s["prose"].replace("Verfahren", "Prozesse", 1)


@mutation("content-modal-verb-swapped",
          "GC.1.1 modal_verb MUSS -> SOLLTE (existing value)",
          "content", "conceivable", "Control: a value swapped for another existing value.")
def _(d, ns):
    p = prop(smt(by_label(d, "GC.1.1")), "modal_verb")
    need(p["value"] == "MUSS", "not MUSS")
    p["value"] = "SOLLTE"


@mutation("content-target-object-swapped",
          "GEB.3.4 target object 'Standorte' replaced by 'Anwendungen'",
          "content", "conceivable", "Control: list item swapped for another existing vocabulary entry.")
def _(d, ns):
    p = prop(smt(by_label(d, "GEB.3.4")), "target_object_categories")
    need("Standorte" in p["value"], "Standorte missing")
    p["value"] = p["value"].replace("Standorte", "Anwendungen")


@mutation("content-guidance-reworded",
          "GC.1.1 guidance: one sentence appended",
          "content", "conceivable", "Control: explanatory text changes.")
def _(d, ns):
    g = part(by_label(d, "GC.1.1"), "guidance")
    g["prose"] += " Dies gilt auch für Außenstellen."


@mutation("content-requirement-renumbered",
          "GC.1.2 relabelled GC.1.9",
          "content", "doc:OSCAL-Felder-BSI.md 6 label-normalization: labels renumbered by position",
          "Control: only the kennung fact of one entry should change.")
def _(d, ns):
    prop(by_label(d, "GC.1.2"), "label")["value"] = "GC.1.9"


@mutation("content-param-label-changed",
          "GC.1.1 parameter label changed together with the label placeholder naming it",
          "content", "doc:OSCAL-Felder-BSI.md 3.4 set-parameters may change a parameter label",
          "Control: parameter label and ersatz change, texte and bindung stay.")
def _(d, ns):
    r = by_label(d, "GC.1.1")
    pa = r["params"][0]
    old = pa["label"]
    pa["label"] = "einem etablierten Standard"
    rs = prop(smt(r), "result_specification")
    need("{{" + old + "}}" in rs["value"], "placeholder missing")
    rs["value"] = rs["value"].replace("{{" + old + "}}", "{{einem etablierten Standard}}")


@mutation("content-practice-description-csv",
          "practices.csv: Definition of GC reworded (unread column)",
          "content", "history:every namespace sync commit edits definitions",
          "Control: content change in a CSV column the fact book does not read.")
def _(d, ns):
    p = ns / "practices.csv"
    rows, info = csv_read(p)
    r = row_by(rows, "Kürzel", "GC")
    r[col(rows, "Definition")] += " Ergänzt."
    csv_write(p, rows, info)


# --------------------------------------------------------------------------------------------------
# I. Byte-level JSON changes (return a raw function)
# --------------------------------------------------------------------------------------------------

@mutation("json-minified",
          "Catalog serialized without indentation",
          "form", "oscal:JSON (whitespace between tokens is insignificant, RFC 8259)",
          "Spec invariance 1: a guard must not stop, the fact book must be byte-identical.")
def _(d, ns):
    def raw(b):
        return json.dumps(json.loads(b), ensure_ascii=False, separators=(",", ":")).encode("utf-8")
    return raw


@mutation("json-ascii-escaped",
          "Catalog serialized with \\u escapes for every non-ASCII character",
          "form", "conceivable (ensure_ascii default of Python json)",
          "Same JSON values, different bytes.")
def _(d, ns):
    def raw(b):
        return json.dumps(json.loads(b), ensure_ascii=True, indent=2).encode("ascii")
    return raw


@mutation("json-bom",
          "Catalog starts with a UTF-8 BOM",
          "form", "conceivable (Windows editors, PowerShell Out-File)",
          "RFC 8259 forbids adding a BOM; many parsers accept it, the spec rejects it.")
def _(d, ns):
    return lambda b: b"\xef\xbb\xbf" + b


@mutation("json-duplicate-key",
          "GC.1.1 object has a duplicate 'title' key (first value differs)",
          "form", "conceivable (string-templated JSON)",
          "Parsers disagree (first vs last wins); RFC 8259 says names SHOULD be unique.")
def _(d, ns):
    def raw(b):
        old = b'"title": "Errichtung und Aufrechterhaltung eines ISMS",'
        return replace_once(b, old, b'"title": "Entwurf",\n      ' + old)
    return raw


@mutation("json-utf16",
          "Catalog encoded as UTF-16 with BOM",
          "form", "conceivable (PowerShell 5 '>' redirection)",
          "Same text, other encoding.")
def _(d, ns):
    return lambda b: b.decode("utf-8").encode("utf-16")


@mutation("json-trailing-comma",
          "A trailing comma after the last metadata prop",
          "form", "conceivable (hand edit / JSON5 tooling)",
          "Invalid JSON that lenient parsers accept.")
def _(d, ns):
    def raw(b):
        anchor = b'"value": "Information Security Management System"'
        i = replace_once(b, anchor, anchor).index(anchor)
        j = b.index(b"}", i) + 1
        return b[:j] + b"," + b[j:]
    return raw


@mutation("json-nan-value",
          "One effort_level value replaced by bare NaN",
          "form", "conceivable (pandas to_json of a missing value with allow_nan)",
          "Python's json accepts NaN by default; RFC 8259 does not.")
def _(d, ns):
    def raw(b):
        new, n = re.subn(rb'("name": "effort_level",\s*"value": )"0"', rb"\1NaN", b, count=1)
        need(n == 1, "no effort_level 0")
        return new
    return raw


