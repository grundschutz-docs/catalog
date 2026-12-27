"""Attack list for a gate that watches the form of the BSI mapping file (OSCAL mapping-collection).

Each function changes one thing in a real state. Derived only from the public history and documentation of the
publisher and from the OSCAL model, never from the checker under test.

Every real publication so far carried a new root uuid and a new last-modified, and the publisher's guide demands it.
So each mutation that stands for a new edition calls release() first. Otherwise a gate could catch it only because
the uuid was not renewed, and hide a blind spot. "new-edition-same-content" tests that step alone. Mutations about
layout and bytes, or about uuid and date themselves, do not call it.
"""
import json
import re

MUTATIONS = []

GSMAP_NS = "https://github.com/gsmap/pre-mapping-tool-baustein-to-oscal/ns/oscal-export"
BSI_NS = "https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek/tree/main/documentation/namespaces"
GUIDE = "doc:Anleitung-OSCAL-Mapping-Collections.md "
FIELDS = "doc:OSCAL-Felder-BSI.md "
INVERSE = {"subset-of": "superset-of", "superset-of": "subset-of"}

# The target gap list of the Kernel mapping has readable ids only, from the catalog before 2026-12-18. For these 26 the
# label in the catalog of 91e640d is gone or names another control. Values: alt-identifier in c770407.
OLD_GAP_IDS = {
    "BER.3.16": "78e70d76-b423-4707-a3c4-27f416fa7d14", "BER.3.17": "d59c4b33-c1d6-446a-bb0f-047fe832974d",
    "BER.3.18": "8a3e8298-6e99-4fe7-9924-72a910207f4f", "BER.3.19": "08b7177e-98ce-435f-b9bb-44eade12366b",
    "BER.3.20": "13d83a70-bce9-4027-8d4b-d16ee051cfd5", "BER.3.21": "403fac1f-a78a-4548-858e-a06168253dea",
    "BER.3.22": "abdd8f32-ec02-491a-a39b-7b0b25a597ca", "BER.3.23": "7cd7ca02-458d-4348-ae2f-0b096d4078e3",
    "BER.3.24": "060c8ecc-d3c5-4777-954f-c4fa28708c66", "BER.3.25": "7d8e0d79-751c-4afe-bbe5-124004f01577",
    "BER.5.12": "cc01c015-42f4-4e42-a986-ad7c954733db", "BER.5.13": "fb946aab-b392-49b1-bb88-44902c331955",
    "BER.5.14": "7dbede94-beea-430f-b058-3ff2f9f6b90c", "DET.4.8": "25f3ecb6-15f9-483f-a195-a976e36e89b8",
    "NOT.3.1": "cf62902b-ea95-4721-a4be-e58a8a98d0bc", "NOT.3.2": "8bc54377-0002-4533-bbdd-44777e4f5d2f",
    "NOT.3.3": "eaee617b-d2db-48b3-8042-67098ad56bc5", "NOT.4.10": "c272387e-88de-4794-a223-c502c136a501",
    "NOT.4.11": "a7779b58-de2c-4f8c-aedd-008bdffcc823", "NOT.4.12": "d0538604-ab92-44f7-a018-a1b32195bc22",
    "NOT.4.13": "13789041-edcf-4270-a8d1-49bdd0d54ab4", "NOT.4.14": "3772a701-e5d0-4aee-a393-ad539482eb72",
    "NOT.4.15": "895e5e39-01ca-4da0-86aa-d7c2594f7270", "NOT.4.16": "09fe99af-64b5-478f-80c0-c4ea6f6d4561",
    "NOT.4.16.1": "77286239-41b4-49e0-86f7-1b64364d9759", "NOT.4.17": "97025637-17d4-48fc-ace6-67f20e7ccee6",
}


def mutation(id, title, cls, origin, why):
    def deco(fn):
        MUTATIONS.append(dict(id=id, title=title, cls=cls, origin=origin, why=why, fn=fn))
        return fn
    return deco


# ---------------------------------------------------------------- helpers

def need(ok, what):
    if not ok:
        raise LookupError("base state lacks: " + what)


def first(items, what):
    for item in items:
        return item
    raise LookupError("base state lacks: " + what)


def new_uuid(n):
    return "%08x-5a1e-4c0d-9b7f-3e2d1c0b9a88" % (0x7c3f0000 + n)


def root(m):
    return m["mapping-collection"]


def next_year(meta, time):
    """A time in January of the year after last-modified: later than the base state, whatever its date."""
    return "%d-01-15T%s" % (int(meta["last-modified"][:4]) + 1, time)


def release(m):
    root(m)["uuid"] = new_uuid(0)
    root(m)["metadata"]["last-modified"] = next_year(root(m)["metadata"], "08:00:00Z")


def release_catalog(d):
    d["catalog"]["uuid"] = new_uuid(1)
    meta = d["catalog"]["metadata"]
    meta["last-modified"], meta["version"] = next_year(meta, "08:00:00Z"), next_year(meta, "07:59:58.120000+00:00")


def prop(o, name):
    return next((p["value"] for p in o.get("props", []) if p["name"] == name), None)


def alt(o):
    return prop(o, "alt-identifier")


def controls(d):
    found = {}

    def walk(node):
        for group in node.get("groups", []):
            walk(group)
        for control in node.get("controls", []):
            found[control["id"]] = control
            walk(control)
    walk(d["catalog"])
    return found


def resource(m, title_part):
    return first((r for r in root(m)["back-matter"]["resources"] if title_part in r["title"]), "resource " + title_part)


def mapping_to(m, title_part):
    href = "#" + resource(m, title_part)["uuid"]
    return first((x for x in root(m)["mappings"] if x["target-resource"]["href"] == href), "mapping to " + title_part)


def kernel(m):
    """The mapping to the Kernel: targets with readable ids and alt-identifier."""
    return mapping_to(m, "Kernel")


def method(m):
    """The mapping to the Methodik: targets with ids of the form _<uuid>."""
    return mapping_to(m, "Methodik")


def all_maps(m):
    return [x for mp in root(m)["mappings"] for x in mp["maps"]]


def entries(mp, side):
    return [e for x in mp["maps"] for e in x[side]]


def gap(mp, side):
    groups = mp[side + "-gap-summary"]["unmapped-controls"]
    need(len(groups) == 1, "a gap summary with one group")
    return groups[0]["with-ids"]


def uuid_target(d, mp):
    """First target whose id is _<uuid> of a control in the catalog."""
    known = controls(d)
    return first((t for t in entries(mp, "targets") if t["id-ref"].startswith("_") and t["id-ref"] in known),
                 "a target with an id of the form _<uuid>")


def to_uuid_ids(targets):
    n = 0
    for t in targets:
        if not t["id-ref"].startswith("_") and alt(t):
            t["id-ref"] = "_" + alt(t)
            n += 1
    need(n, "readable target ids with alt-identifier")


def by_label(d):
    return {prop(c, "label"): c for c in controls(d).values()}


def replace_in_catalog(d, change):
    """Rewrite the catalog as text, so that every copy of an identifier changes together."""
    before = json.dumps(d, ensure_ascii=False)
    after = change(before)
    need(before != after, "text to replace in the catalog")
    d["catalog"] = json.loads(after)["catalog"]


def replace_once(old, new):
    def raw(b):
        need(old in b, repr(old))
        return b.replace(old, new, 1)
    return raw


# ---------------------------------------------------------------- 1. what really happened, or is announced

@mutation("new-edition-same-content", "New root uuid and new last-modified, nothing else", "content",
          "history:91e640d 2026-12-18 every publication so far had a new uuid and date",
          "Must not matter: this is what every regular publication looks like.")
def _(m, d):
    release(m)


@mutation("final-newline", "The file ends with a newline", "content",
          "history:91e640d 2026-12-18 newline at the end is back, c770407 had none",
          "Must not matter: white space outside the JSON value.")
def _(m, d):
    return lambda b: b + b"\n"


@mutation("kernel-ids-to-uuid-form", "All target ids of the Kernel mapping become _<uuid>, in entries and gap list",
          "content", "history:91e640d 2026-12-18 same step for the Methodik mapping",
          "The file has both id forms already, and the guide says never to rely on the form. The same controls are "
          "named, and unlike before the ids exist in the catalog.")
def _(m, d):
    release(m)
    mp, known, labels = kernel(m), controls(d), by_label(d)
    to_uuid_ids(entries(mp, "targets"))
    ids = gap(mp, "target")
    ids[:] = ["_" + (OLD_GAP_IDS.get(i) or alt(labels[i])) for i in ids]
    need(len(set(ids)) == len(ids) and all(i in known for i in ids), "a gap list that can be converted")
    need(not set(ids) & {t["id-ref"] for t in entries(mp, "targets")}, "a gap list without mapped controls")


@mutation("kernel-ids-to-uuid-form-gap-not", "Kernel entries get _<uuid> ids, the gap list keeps readable ids", "form",
          "history:91e640d 2026-12-18 conversion of the Methodik mapping, here stopped half way",
          "Entries and gap list of one mapping no longer use the same names, so they cannot be compared by id.")
def _(m, d):
    release(m)
    to_uuid_ids(entries(kernel(m), "targets"))


@mutation("kernel-ids-half-converted", "About the first half of the Kernel entries gets _<uuid> ids", "form",
          "history:91e640d 2026-12-18 a partial conversion really happened, there per mapping",
          "The same control now has two names in one mapping. Grouping by id-ref splits it.")
def _(m, d):
    release(m)
    targets = entries(kernel(m), "targets")
    # Entries are sorted by target, so the cut moves on until it falls between two entries of one control.
    half = first((n for n in range(len(targets) // 2, len(targets)) if alt(targets[n - 1]) == alt(targets[n])),
                 "neighbouring entries with one target")
    to_uuid_ids(targets[:half])


@mutation("one-target-id-converted", "One entry names its target _<uuid>, other entries keep the readable id", "form",
          "history:91e640d 2026-12-18 one readable id was left over among _<uuid> ids",
          "One control under two names in one mapping, too rare to be seen in any count.")
def _(m, d):
    release(m)
    targets = entries(kernel(m), "targets")
    ids = [t["id-ref"] for t in targets]
    to_uuid_ids([first((t for t in targets if ids.count(t["id-ref"]) > 1), "a target used twice")])


@mutation("method-ids-back-to-labels", "Targets and gap list of the Methodik mapping go back to readable ids", "form",
          "history:c770407 2026-12-08 the state before 91e640d",
          "The ids point to nothing: the catalog has _<uuid> ids only. The gap list has no second identifier to help.")
def _(m, d):
    release(m)
    mp, known = method(m), controls(d)
    uuid_target(d, mp)
    for t in entries(mp, "targets"):
        if t["id-ref"] in known:
            t["id-ref"] = prop(known[t["id-ref"]], "label")
    ids = gap(mp, "target")
    ids[:] = [prop(known[i], "label") for i in ids]


@mutation("stale-kernel-ids-to-current-labels", "Outdated readable ids are replaced by today's labels", "unclear",
          "history:93fbe83 2026-11-23 controls were renumbered, the mapping file kept the old numbers",
          "The names become right again, but they are labels and not ids, and a number like DET.4.11 now means another "
          "control than in the last edition. alt-identifier stays.")
def _(m, d):
    release(m)
    mp, known, labels = kernel(m), controls(d), by_label(d)
    n = 0
    for t in entries(mp, "targets"):
        label = prop(known["_" + alt(t)], "label")
        n += label != t["id-ref"]
        t["id-ref"] = label
    need(n, "readable ids that differ from the label")
    ids = gap(mp, "target")
    ids[:] = [prop(known["_" + (OLD_GAP_IDS.get(i) or alt(labels[i]))], "label") for i in ids]


@mutation("target-uuid-prop-old-name", "The uuid of all targets is in oscal_uuid again, not in alt-identifier", "form",
          "history:39a1193 2026-07-17 first edition, name and ns of the export tool",
          "Same value under another name and namespace. A reader of alt-identifier finds no uuid.")
def _(m, d):
    release(m)
    n = 0
    for x in all_maps(m):
        for t in x["targets"]:
            for p in t.get("props", []):
                if p["name"] == "alt-identifier":
                    p.update(name="oscal_uuid", ns=GSMAP_NS)
                    n += 1
    need(n, "alt-identifier at targets")


@mutation("source-alt-is-readable-id", "alt-identifier of all sources holds the readable id, not a uuid", "form",
          "history:39a1193 2026-07-17 the prop at sources had this value, under the name itgs_id",
          "The name stays, the kind of value changes. A join over the uuid of the source fails.")
def _(m, d):
    release(m)
    for x in all_maps(m):
        for s in x["sources"]:
            p = first((p for p in s["props"] if p["name"] == "alt-identifier"), "alt-identifier at every source")
            p["value"] = s["id-ref"]


@mutation("resource-href-is-file-name", "The Kernel is named by a file path, not by #<uuid> in back-matter", "form",
          "history:39a1193 2026-07-17 target-catalogs/...-BSI-Stand-der-Technik-Kernel-catalog.json",
          "A reader that resolves #<uuid> does not know which catalog the targets belong to.")
def _(m, d):
    mp = kernel(m)
    release(m)
    mp["target-resource"]["href"] = "BSI-Stand-der-Technik-Kernel-catalog.json"


@mutation("threat-props-at-one-entry", "An entry has a prop elementare_gefaehrdung again", "unclear",
          "history:39a1193 2026-07-17 most entries had such props, gone since c770407",
          "The old statements stay right, but the file makes a new kind of statement. A person should see it.")
def _(m, d):
    release(m)
    x = first((x for x in kernel(m)["maps"] if "props" not in x), "an entry without props")
    x["props"] = [{"name": "elementare_gefaehrdung", "ns": GSMAP_NS,
                   "value": "G 0.18: Fehlplanung oder fehlende Anpassung"}]


@mutation("relationship-defaulted-marks", "Entries with intersects-with are marked as filled in by the tool", "form",
          "history:39a1193 2026-07-17 156 entries had the prop relationship_defaulted",
          "The relationship looks as before, but a prop says that nobody decided it.")
def _(m, d):
    release(m)
    hits = [x for x in kernel(m)["maps"] if x["relationship"] == "intersects-with" and "props" not in x][:156]
    need(hits, "entries with intersects-with")
    for x in hits:
        x["props"] = [{"name": "relationship_defaulted", "ns": GSMAP_NS, "value": "true"}]


@mutation("stale-target-loses-alt", "Entries of a renumbered target lose alt-identifier", "form",
          "history:c770407 2026-12-08 16 entries came without it; 93fbe83 2026-11-23 controls were renumbered",
          "Only the readable id is left, and in today's catalog that label names another control.")
def _(m, d):
    release(m)
    labels = by_label(d)
    targets = entries(kernel(m), "targets")
    stale = first((t["id-ref"] for t in targets if t["id-ref"] in labels and alt(labels[t["id-ref"]]) != alt(t)),
                  "a readable id that is the label of another control today")
    for t in targets:
        if t["id-ref"] == stale:
            t["props"] = [p for p in t["props"] if p["name"] != "alt-identifier"]
            if not t["props"]:
                del t["props"]


@mutation("dangling-entries-removed", "Entries whose target left the catalog are gone, the source gap list is updated",
          "content", "history:91e640d 2026-12-18 VRB.1.2 is still mapped but in no catalog",
          "A proper clean-up. The representation stays, and the file contradicts itself less than before.")
def _(m, d):
    release(m)
    mp, known, labels = method(m), controls(d), by_label(d)

    def dangling(x):
        return all(t["id-ref"] not in known and t["id-ref"] not in labels and not alt(t) for t in x["targets"])
    gone = [x for x in mp["maps"] if dangling(x)]
    need(gone, "entries with a dangling target")
    mp["maps"] = [x for x in mp["maps"] if not dangling(x)]
    left = {s["id-ref"] for s in entries(mp, "sources")}
    lost = dict.fromkeys(s["id-ref"] for x in gone for s in x["sources"])
    gap(mp, "source").extend(i for i in lost if i not in left)


@mutation("kernel-document-id-other", "The Kernel resource carries the document-id of another Kernel file", "form",
          "history:8f0bcd1 2026-07-27 two Kernel files with ids 870cdae4 and 58d876a3 side by side",
          "document-ids is the lasting identity of the target. Now it names another document.")
def _(m, d):
    release(m)
    doc_id = resource(m, "Kernel")["document-ids"][0]
    need(doc_id["identifier"].startswith("870cdae4"), "the known document-id of the Kernel")
    doc_id["identifier"] = "58d876a3-04d3-474e-a02f-be949c2a0a61"


@mutation("last-modified-microseconds", "last-modified has microseconds and an offset", "form",
          "history:39a1193 2026-07-17 2026-06-09T14:17:14.307172+00:00",
          "Another time format. Comparing it as text with older editions gives wrong results.")
def _(m, d):
    release(m)
    root(m)["metadata"]["last-modified"] = root(m)["metadata"]["last-modified"].replace("Z", ".307172+00:00")


@mutation("props-ns-documented", "Props of the metadata use the documented namespace", "unclear",
          GUIDE + "step 3 names a GitHub address, the file has https://bsi.bund.de/ns/sdt",
          "The change the guide announces, but whoever looks up review-status with the old ns misses the draft mark.")
def _(m, d):
    release(m)
    for p in root(m)["metadata"]["props"]:
        need(p["ns"] != BSI_NS, "props with the old namespace")
        p["ns"] = BSI_NS


@mutation("keys-in-other-order", "The keys of all objects are in alphabetical order", "content",
          "history:39a1193 2026-07-17 the first two editions were sorted this way",
          "Must not matter: the order of keys has no meaning in JSON.")
def _(m, d):
    value = json.loads(json.dumps(m, sort_keys=True))
    need(json.dumps(value) != json.dumps(m), "keys that are not sorted")
    m.clear()
    m.update(value)


@mutation("two-targets-in-one-entry", "Two entries with one source and one relationship become one with two targets",
          "form", "history:39a1193 2026-07-17 usual in the ISO 27001 mapping, never seen in this file",
          "The guide says the relationship then holds for both targets together. A reader of one target per entry "
          "loses the second, a reader of pairs reads too much.")
def _(m, d):
    release(m)
    merge(kernel(m), "sources", "targets")


def merge(mp, same, joined):
    seen = {}
    for x in mp["maps"]:
        key = (x[same][0]["id-ref"], x["relationship"])
        if key in seen:
            seen[key][joined].extend(x[joined])
            mp["maps"].remove(x)
            return
        seen[key] = x
    raise LookupError("base state lacks: two entries to merge")


# ---------------------------------------------------------------- 2. the catalog moves on, the mapping file does not

@mutation("catalog-drops-mapped-control", "A control that is a target is gone from the catalog", "form",
          "history:e5fa2fa 2026-06-30 controls were removed; VRB.1.2 is still mapped today",
          "The entry points to something that is not there.")
def _(m, d):
    release_catalog(d)
    known, text = controls(d), json.dumps(d)

    def lonely(i):
        c = known.get(i)
        return c and not c.get("controls") and text.count(i) == json.dumps(c).count(i)
    victim = first((t["id-ref"] for t in entries(method(m), "targets") if lonely(t["id-ref"])),
                   "a target without children that nothing else in the catalog refers to")

    def drop(node):
        for child in node.get("groups", []) + node.get("controls", []):
            drop(child)
        if any(c["id"] == victim for c in node.get("controls", [])):
            node["controls"] = [c for c in node["controls"] if c["id"] != victim]
            if not node["controls"]:
                del node["controls"]
    drop(d["catalog"])
    need(victim not in controls(d), "a control that can be removed")


@mutation("catalog-control-gets-new-uuid", "A mapped control has a new uuid, its label stays", "form",
          "history:e02d52d 2026-05-29 BES.2.1.4.1 and KONF.14.1.2 got new uuids",
          "id-ref and alt-identifier of the entries lead nowhere, though the control looks unchanged to a person.")
def _(m, d):
    release_catalog(d)
    old = alt(uuid_target(d, method(m)))
    replace_in_catalog(d, lambda s: s.replace(old, new_uuid(3)))


@mutation("catalog-swaps-two-labels", "Two mapped Kernel controls swap their labels", "form",
          "history:93fbe83 2026-11-23 labels moved by one, e.g. DET.4.10 became DET.4.11",
          "The readable ids of the mapping file now name the other control, against alt-identifier.")
def _(m, d):
    release_catalog(d)
    known, pair = controls(d), {}
    for t in entries(kernel(m), "targets"):
        c = known.get("_" + (alt(t) or ""))
        if c and prop(c, "label") == t["id-ref"] and not c.get("controls"):
            pair.setdefault(t["id-ref"], c)
        if len(pair) == 2:
            break
    need(len(pair) == 2, "two mapped controls whose label is the readable id")
    (la, a), (lb, b) = pair.items()
    for control, label in ((a, lb), (b, la)):
        first((p for p in control["props"] if p["name"] == "label"), "label")["value"] = label


@mutation("catalog-ids-back-to-readable", "The catalog names its controls by label again", "form",
          "history:c770407 2026-12-08 the state before 91e640d",
          "The _<uuid> ids of the Methodik mapping point to nothing. Only alt-identifier still works.")
def _(m, d):
    release_catalog(d)
    names = {i[1:]: prop(c, "label") for i, c in controls(d).items() if i.startswith("_")}
    need(names, "controls with ids of the form _<uuid>")
    replace_in_catalog(d, lambda s: re.sub(r"_([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})",
                                           lambda hit: names.get(hit.group(1), hit.group(0)), s))


@mutation("catalog-gains-a-control", "The catalog has a new control that the mapping file does not know", "unclear",
          "history:91e640d 2026-12-18 13 new controls, the gap lists stayed as they were",
          "Everything in the file still holds, but the gap list is no longer complete. How old may it be?")
def _(m, d):
    release_catalog(d)
    template = controls(d)[uuid_target(d, method(m))["id-ref"]]
    new = json.loads(json.dumps(template).replace(alt(template), new_uuid(4)))
    new.pop("controls", None)
    new.pop("params", None)
    new["title"] = "Neue Anforderung"
    new["parts"] = [{"id": "_" + new_uuid(4) + "_smt", "name": "statement", "prose": "Neue Anforderung."}]
    label = first((p for p in new["props"] if p["name"] == "label"), "label")
    label["value"] = label["value"].split(".")[0] + ".99.1"
    need(label["value"] not in by_label(d), "a free label")
    group = first((g for g in d["catalog"]["groups"] if prop(g, "label") == label["value"].split(".")[0]), "practice")
    group["groups"][-1].setdefault("controls", []).append(new)


@mutation("catalog-reworded-control", "The title of a mapped control is reworded in the catalog", "content",
          "conceivable",
          "Must not matter for the form: every reference still leads to the same control.")
def _(m, d):
    release_catalog(d)
    controls(d)[uuid_target(d, method(m))["id-ref"]]["title"] += " (überarbeitet)"


# ---------------------------------------------------------------- 3. proper changes of content

@mutation("relationship-corrected", "One entry changes from intersects-with to subset-of", "content", "conceivable",
          "A normal correction with a known value.")
def _(m, d):
    release(m)
    first((x for x in kernel(m)["maps"] if x["relationship"] == "intersects-with"),
          "intersects-with")["relationship"] = "subset-of"


def add_entry(m, d):
    mp = method(m)
    ids = gap(mp, "target")
    new = first((i for i in ids if i in controls(d)), "an unmapped control with a known id")
    mp["maps"].append({
        "uuid": new_uuid(5), "relationship": "intersects-with",
        "sources": [json.loads(json.dumps(mp["maps"][0]["sources"][0]))],
        "targets": [{"type": "control", "id-ref": new, "props": [{"name": "alt-identifier", "value": new[1:]}]}]})
    return ids, new


@mutation("entry-added-gap-updated", "A new entry maps an unmapped control, which leaves the gap list", "content",
          FIELDS + "5.3 gap lists follow from maps", "The mapping grows as announced, and all parts agree.")
def _(m, d):
    release(m)
    ids, new = add_entry(m, d)
    ids.remove(new)


@mutation("entry-added-gap-stale", "A new entry maps an unmapped control, which stays in the gap list", "form",
          FIELDS + "5.3 gap lists follow from maps", "The file says of one control that it is mapped and unmapped.")
def _(m, d):
    release(m)
    add_entry(m, d)


@mutation("description-filled-in", "The empty mapping-description gets a text", "content",
          GUIDE + "step 4 purpose, method and reading direction",
          "Must not matter for the form: text for people in a field that was there and empty.")
def _(m, d):
    release(m)
    need(root(m)["provenance"]["mapping-description"] == "", "an empty mapping-description")
    root(m)["provenance"]["mapping-description"] = "Lesart: Die Quelle ist [Beziehung] dem Ziel."


@mutation("review-status-approved", "review-status changes from draft to approved", "content",
          FIELDS + "6 draft, in_review or approved",
          "The step everyone waits for: a documented value in a known place.")
def _(m, d):
    release(m)
    p = first((p for p in root(m)["metadata"]["props"] if p["name"] == "review-status"), "review-status")
    need(p["value"] == "draft", "review-status draft")
    p["value"] = "approved"


@mutation("remarks-at-entry", "An entry has remarks with the reason", "content",
          GUIDE + "step 6 recommended for subset-of, superset-of and intersects-with",
          "A recommended text beside the statement. The statement stays the same.")
def _(m, d):
    release(m)
    x = first((x for x in kernel(m)["maps"] if x["relationship"] == "subset-of"), "subset-of")
    x["remarks"] = "Das Ziel fordert zusätzlich eine regelmäßige Überprüfung."


@mutation("resource-uuid-renewed", "A resource has a new uuid, all references follow", "content",
          FIELDS + "1.5 allowed if all references in the document point to it",
          "Must not matter: the uuid is an anchor inside the file, document-ids stays.")
def _(m, d):
    release(m)
    r = resource(m, "Edition 2023")
    old, r["uuid"], n = "#" + r["uuid"], new_uuid(6), 0
    for mp in root(m)["mappings"]:
        if mp["source-resource"]["href"] == old:
            mp["source-resource"]["href"] = "#" + r["uuid"]
            n += 1
    need(n, "references to the resource")


@mutation("entries-reordered", "The entries of a mapping are in reverse order", "content", "conceivable",
          "Must not matter: each entry has its own uuid, and OSCAL gives the order no meaning.")
def _(m, d):
    release(m)
    kernel(m)["maps"].reverse()


# ---------------------------------------------------------------- 4. documented but unused features

@mutation("confidence-score-at-entry", "An entry has a confidence-score of 0.7", "unclear",
          GUIDE + "step 6 optional field confidence-score",
          "The relationship reads as before but is now a guess to 70 percent. Can that be ignored?")
def _(m, d):
    release(m)
    kernel(m)["maps"][0]["confidence-score"] = {"percentage": 0.7}


@mutation("no-relationship-used", "An entry says no-relationship", "unclear",
          GUIDE + "step 6 value no-relationship, never used so far",
          "A documented value, but until now each entry was a link. Now an entry can say that there is none, and it "
          "is open whether its controls count as mapped.")
def _(m, d):
    release(m)
    first((x for x in kernel(m)["maps"] if x["relationship"] == "intersects-with"),
          "intersects-with")["relationship"] = "no-relationship"


@mutation("target-is-statement", "A target is a statement part, not a control", "form",
          GUIDE + "step 6 type statement, never used so far",
          "id-ref no longer names a control. A lookup among controls finds nothing, and the entry covers a part only.")
def _(m, d):
    release(m)
    t = uuid_target(d, method(m))
    parts = controls(d)[t["id-ref"]]["parts"]
    t["type"] = "statement"
    t["id-ref"] = first((p["id"] for p in parts if p["name"] == "statement"), "a statement part")


@mutation("mapping-is-only-a-suggestion", "A whole mapping is marked as a machine-made suggestion", "form",
          FIELDS + "6 suggestion-mapping, for technical use only",
          "Entries that look like decisions are unchecked proposals. Without knowing the prop one takes them as facts.")
def _(m, d):
    release(m)
    need("props" not in method(m), "a mapping without props")
    method(m)["props"] = [{"name": "suggestion-mapping", "ns": BSI_NS, "value": "true"}]


@mutation("collection-superseded", "The status of collection and mappings is superseded", "unclear",
          GUIDE + "step 4 status values", "All entries still read the same, but the publisher says not to use them.")
def _(m, d):
    release(m)
    for o in [root(m)["provenance"]] + root(m)["mappings"]:
        o["status"] = "superseded"


@mutation("third-mapping-to-user-catalog", "A third mapping points to the resolved user catalog", "unclear",
          GUIDE + "step 5 one mapping for each target",
          "Properly built, but a control can now be a target in two mappings: as Kernel control and as part of the "
          "resolved catalog. Counting over all mappings counts it twice.")
def _(m, d):
    release(m)
    doc_id = d["catalog"]["metadata"]["document-ids"][0]
    mp, target = method(m), uuid_target(d, method(m))
    source = mp["maps"][0]["sources"][0]
    universe = list(dict.fromkeys([s["id-ref"] for s in entries(mp, "sources")] + gap(mp, "source")))
    root(m)["back-matter"]["resources"].append({
        "uuid": doc_id["identifier"], "title": d["catalog"]["metadata"]["title"], "document-ids": [dict(doc_id)],
        "rlinks": [{"href": "../../Grundschutz%2B%2B/Grundschutz%2B%2B-resolved_catalog.json",
                    "media-type": "application/oscal+json"}]})
    root(m)["mappings"].append({
        "uuid": new_uuid(7), "source-resource": dict(mp["source-resource"]),
        "target-resource": {"type": "catalog", "href": "#" + doc_id["identifier"]},
        "maps": [{"uuid": new_uuid(8), "relationship": "intersects-with",
                  "sources": json.loads(json.dumps([source])), "targets": json.loads(json.dumps([target]))}],
        "method": mp["method"], "matching-rationale": mp["matching-rationale"], "status": mp["status"],
        "source-gap-summary": {"uuid": new_uuid(9), "unmapped-controls": [
            {"with-ids": [i for i in universe if i != source["id-ref"]]}]},
        "target-gap-summary": {"uuid": new_uuid(10), "unmapped-controls": [
            {"with-ids": [i for i in controls(d) if i != target["id-ref"]]}]}})


@mutation("gap-list-as-pattern", "Unmapped controls are given as patterns, not as a list of ids", "form",
          "oscal:unmapped-controls/matching",
          "Valid OSCAL, but a reader of with-ids finds no unmapped controls at all.")
def _(m, d):
    release(m)
    mp = kernel(m)
    prefixes = dict.fromkeys(i.split(".")[0] for i in gap(mp, "source"))
    mp["source-gap-summary"]["unmapped-controls"] = [{"matching": [{"pattern": p + ".*"} for p in prefixes]}]


@mutation("gap-includes-children", "The target gap list says that child controls are included", "form",
          "oscal:unmapped-controls/with-child-controls",
          "One word widens the list: children of unmapped controls count as unmapped, some of them are mapped.")
def _(m, d):
    release(m)
    mp = method(m)
    known, mapped = controls(d), {t["id-ref"] for t in entries(mp, "targets")}
    need(any(c["id"] in mapped for i in gap(mp, "target") for c in known[i].get("controls", [])),
         "an unmapped control with a mapped child")
    mp["target-gap-summary"]["unmapped-controls"][0]["with-child-controls"] = "yes"


@mutation("gap-list-in-two-groups", "The source gap list is split into two groups", "form",
          "oscal:unmapped-controls is a list, so far with one group",
          "The same ids, but a reader of the first group misses the rest.")
def _(m, d):
    release(m)
    mp = kernel(m)
    ids = gap(mp, "source")
    need(len(ids) > 1, "a gap list to split")
    half = len(ids) // 2
    mp["source-gap-summary"]["unmapped-controls"] = [{"with-ids": ids[:half]}, {"with-ids": ids[half:]}]


@mutation("gap-summaries-gone", "Both mappings come without gap summaries", "unclear",
          "history:8f0bcd1 2026-07-27 the first two editions had none; optional by the guide",
          "Nothing wrong is said, but what was stated before is now silent. No gap list does not mean no gaps.")
def _(m, d):
    release(m)
    for mp in root(m)["mappings"]:
        del mp["source-gap-summary"], mp["target-gap-summary"]


@mutation("qualifier-at-entry", "An entry has a qualifier that limits it", "form",
          FIELDS + "5.4 qualifiers are allowed but not evaluated by the BSI",
          "The relationship holds only under a condition. A reader that does not know the field takes it as general.")
def _(m, d):
    release(m)
    x = first((x for x in kernel(m)["maps"] if x["relationship"] == "equivalent-to"), "equivalent-to")
    x["qualifiers"] = [{"subject": "target", "predicate": "has-requirement",
                        "description": "Gilt nur für Systeme mit erhöhtem Schutzbedarf."}]


# ---------------------------------------------------------------- 5. references and contradictions inside the file

@mutation("alt-of-another-control", "The alt-identifier of one target belongs to another real control", "form",
          GUIDE + "section 6 each alt-identifier belongs to the control of its id-ref",
          "id-ref and alt-identifier of one entry name two different controls. Both exist.")
def _(m, d):
    release(m)
    t = uuid_target(d, method(m))
    other = first((o for o in entries(method(m), "targets") if alt(o) and alt(o) != alt(t)), "another target")
    t["props"] = [dict(p, value=alt(other)) if p["name"] == "alt-identifier" else p for p in t["props"]]


@mutation("kernel-alt-of-another-control", "A readable target id gets the alt-identifier of another control", "form",
          GUIDE + "section 6 each alt-identifier belongs to the control of its id-ref",
          "With a readable id the catalog cannot settle it: stale numbers are normal there. Only the other entries of "
          "the same id show the contradiction.")
def _(m, d):
    release(m)
    targets = entries(kernel(m), "targets")
    ids = [t["id-ref"] for t in targets]
    t = first((t for t in targets if ids.count(t["id-ref"]) > 1), "a target used twice")
    other = first((o for o in targets if alt(o) != alt(t)), "another target")
    t["props"] = [dict(p, value=alt(other)) if p["name"] == "alt-identifier" else p for p in t["props"]]


@mutation("source-lost-from-both-lists", "An unmapped source disappears from the gap list of one mapping", "form",
          FIELDS + "5.3 gap lists follow from maps",
          "The control is neither mapped nor unmapped. The other mapping with the same source still knows it.")
def _(m, d):
    release(m)
    other = {s["id-ref"] for s in entries(method(m), "sources")} | set(gap(method(m), "source"))
    ids = gap(kernel(m), "source")
    ids.remove(first((i for i in ids if i in other), "a source known to both mappings"))


@mutation("target-lost-from-both-lists", "An unmapped control disappears from the target gap list", "form",
          FIELDS + "5.3 gap lists follow from maps",
          "The control exists in the Methodik catalog, but the file is silent about it. Here the list was complete.")
def _(m, d):
    release(m)
    ids = gap(method(m), "target")
    ids.remove(first((i for i in ids if i in controls(d)), "an unmapped control in the catalog"))


@mutation("two-relationships-for-one-pair", "One pair is there twice, as subset-of and as superset-of", "form",
          "conceivable", "Two entries about the same two controls that exclude each other.")
def _(m, d):
    release(m)
    maps = kernel(m)["maps"]
    x = first((x for x in maps if x["relationship"] == "subset-of"), "subset-of")
    maps.append(dict(json.loads(json.dumps(x)), uuid=new_uuid(12), relationship="superset-of"))


@mutation("entry-doubled", "One entry is there twice, with different uuids", "unclear", "conceivable",
          "No statement is wrong, but counts are. A person should say whether another target was meant.")
def _(m, d):
    release(m)
    maps = kernel(m)["maps"]
    maps.append(dict(json.loads(json.dumps(maps[0])), uuid=new_uuid(13)))


@mutation("entry-uuid-twice", "Two entries share one uuid", "form",
          GUIDE + "section 6 uuids occur only once", "A reader that stores entries by uuid loses one of them.")
def _(m, d):
    release(m)
    maps = kernel(m)["maps"]
    maps[1]["uuid"] = maps[0]["uuid"]


@mutation("entry-uuids-all-new", "All entries have new uuids", "unclear",
          GUIDE + "step 2 uuids of maps stay stable, and they did in all four editions",
          "Each statement is the same, but whoever follows entries by uuid sees everything deleted and added.")
def _(m, d):
    release(m)
    for n, x in enumerate(all_maps(m)):
        x["uuid"] = new_uuid(0x1000 + n)


@mutation("own-document-id-changes", "The file has a new document-id", "form",
          GUIDE + "step 2 never changes", "By its identity this is another document, not the next edition.")
def _(m, d):
    release(m)
    root(m)["metadata"]["document-ids"][0]["identifier"] = new_uuid(14)


# ---------------------------------------------------------------- 6. meaning turned round

@mutation("subset-and-superset-swapped", "subset-of and superset-of are swapped in all entries", "unclear",
          GUIDE + "sections 1 and 6 the reading direction is easily confused",
          "Valid values, and it may be the correction of an old mistake. But the meaning of over 600 entries turns "
          "round, or only the reading direction did.")
def _(m, d):
    release(m)
    need({"subset-of", "superset-of"} <= {x["relationship"] for x in all_maps(m)}, "both values")
    for x in all_maps(m):
        x["relationship"] = INVERSE.get(x["relationship"], x["relationship"])


@mutation("mapping-direction-turned", "One mapping goes from Grundschutz++ to IT-Grundschutz, consistently", "form",
          GUIDE + "section 1 the relationship turns round when source and target are swapped",
          "The same statements from the other side. Who takes sources for the old compendium reads it wrongly.")
def _(m, d):
    release(m)
    mp = method(m)
    for a, b in (("source-resource", "target-resource"), ("source-gap-summary", "target-gap-summary")):
        mp[a], mp[b] = mp[b], mp[a]
    for x in mp["maps"]:
        x["sources"], x["targets"] = x["targets"], x["sources"]
        x["relationship"] = INVERSE.get(x["relationship"], x["relationship"])


@mutation("method-mapping-gone", "The whole mapping to the Methodik is gone, with its resource", "unclear",
          "conceivable", "The rest is consistent, but 172 statements vanish at once. Withdrawn, or an export error?")
def _(m, d):
    release(m)
    mp, r = method(m), resource(m, "Methodik")
    root(m)["mappings"].remove(mp)
    root(m)["back-matter"]["resources"].remove(r)


# ---------------------------------------------------------------- 7. types, cardinality, values, characters

@mutation("relationship-spelling", "One relationship is written subset_of", "form", "conceivable",
          "An unknown value. Whoever filters for subset-of loses the entry.")
def _(m, d):
    release(m)
    first((x for x in kernel(m)["maps"] if x["relationship"] == "subset-of"), "subset-of")["relationship"] = "subset_of"


@mutation("targets-as-object", "targets of one entry is an object, not a list", "form", "conceivable",
          "Typical for converters that unwrap lists of one. A loop over it runs over the keys.")
def _(m, d):
    release(m)
    x = first((x for x in kernel(m)["maps"] if len(x["targets"]) == 1), "an entry with one target")
    x["targets"] = x["targets"][0]


@mutation("uuids-in-capitals", "alt-identifier of all targets is in capital letters", "form", "conceivable",
          "The same uuid by the RFC, but not the same text. A join with the catalog finds nothing.")
def _(m, d):
    release(m)
    n = 0
    for x in all_maps(m):
        for t in x["targets"]:
            for p in t.get("props", []):
                if p["name"] == "alt-identifier":
                    n += p["value"] != p["value"].upper()
                    p["value"] = p["value"].upper()
    need(n, "uuids with letters")


@mutation("space-after-id", "One source id ends with a space", "form", "conceivable",
          "Cannot be seen, but it is another id: the source is split in two.")
def _(m, d):
    release(m)
    kernel(m)["maps"][0]["sources"][0]["id-ref"] += " "


# ---------------------------------------------------------------- 8. structure and bytes

@mutation("ascii-escapes", "Umlauts and the arrow are written as \\u escapes", "content", "conceivable",
          "Must not matter: the same JSON value, only the default setting of many tools.")
def _(m, d):
    return lambda b: json.dumps(json.loads(b), indent=2).encode()


@mutation("byte-order-mark", "The file starts with a byte order mark", "form", "conceivable",
          "Many JSON readers refuse the file, others skip the mark.")
def _(m, d):
    return lambda b: b"\xef\xbb\xbf" + b


@mutation("key-twice", "One entry has the key relationship twice, with different values", "form", "conceivable",
          "Most readers keep the last value without a word, others the first. The file has two meanings.")
def _(m, d):
    release(m)
    line = b'"relationship": "subset-of",'
    return replace_once(line, line + b'\n            "relationship": "superset-of",')


