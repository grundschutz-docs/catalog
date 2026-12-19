#!/usr/bin/env python3
"""Differential test of two fact book readers.

Builds small variants of one real BSI state, each changed at one place, and runs
every reader on each. A case passes when every reader gives the expected verdict
(accept or reject) and, when accepted, all readers write byte-identical fact books.
The expected verdict catches two readers that are wrong in the same way.

The variants are built at run time from a BSI state on disk; no BSI data is stored
in this repository.

Usage: differential.py <state dir with catalog.json and ns/> <work dir> <reader> [<reader> ...]
A reader is a command; it is called with -catalog FILE -namespaces DIR -out FILE.
Exit codes: 0 all cases pass, 1 a case fails, 2 usage error.
"""
import copy
import csv
import json
import os
import shlex
import shutil
import subprocess
import sys

if len(sys.argv) < 4:
    print(__doc__.split("Usage:")[1].split("\n")[0].strip(), file=sys.stderr)
    sys.exit(2)
BASE, OUT, READERS = sys.argv[1], sys.argv[2], [shlex.split(r) for r in sys.argv[3:]]
cat0 = json.load(open(f"{BASE}/catalog.json", encoding="utf-8"))


def controls(d):
    st = [d["catalog"]]
    while st:
        k = st.pop()
        st += k.get("groups", []) + k.get("controls", [])
        if "class" in k:
            yield k


def by_label(d, lab):
    for k in controls(d):
        if any(p["name"] == "label" and p["value"] == lab for p in k.get("props", [])):
            return k
    raise SystemExit(f"base state has no requirement {lab}")


def stmt(k):
    return next(p for p in k["parts"] if p["name"] == "statement")


def sprop(k, name):
    return next((q for q in stmt(k).get("props", []) if q["name"] == name), None)


def read_csv(name):
    return list(csv.reader(open(f"{BASE}/ns/{name}", encoding="utf-8", newline="")))


def write_csv(dirp, name, rows, term="\n"):
    with open(f"{dirp}/ns/{name}", "w", encoding="utf-8", newline="") as f:
        csv.writer(f, lineterminator=term).writerows(rows)


CASES = []


def case(name, expected):
    def deco(fn):
        CASES.append((name, expected, fn))
        return fn
    return deco


# --- questions of the Python reader ---
@case("01 Komma in Infinitiv-Zelle (nicht nachgeschlagen)", "accept")
def _(d, p):
    r = read_csv("action_words.csv"); r[-1][r[0].index("Infinitiv")] = "a,b"; write_csv(p, "action_words.csv", r)
@case("02 practice-Prop mit Leerraum vor dem Praktiktitel", "accept")
def _(d, p):
    k = by_label(d, "GC.1.1"); q = sprop(k, "practice"); q["value"] = " " + q["value"]
@case("03 leeres action_word", "accept")
def _(d, p): sprop(by_label(d, "GC.1.1"), "action_word")["value"] = ""
@case("04 ungueltige UUID in nie getroffener basethreats-Zeile", "reject")
def _(d, p):
    r = read_csv("basethreats.csv"); r.append(["G 9.99", "x", "y", "NOT-A-UUID"]); write_csv(p, "basethreats.csv", r)
@case("05 Label-Platzhalter im Parameter-Label", "reject")
def _(d, p):
    k = next(k for k in controls(d) if k.get("params")); k["params"][0]["label"] = "{{x}}"
@case("06 ungelesenes Prop mit Zahl als Wert", "reject")
def _(d, p): by_label(d, "GC.1.1")["props"].append({"name": "foo", "value": 1})
@case("07 catalog ohne groups", "reject")
def _(d, p): d["catalog"]["groups"] = []
@case("08 zwei basethreats-Zeilen mit derselben uuid, beide getroffen", "reject")
def _(d, p):
    r = read_csv("basethreats.csv"); h = r[0]; row = next(x for x in r[1:] if x[h.index("ID")] == "G 0.1")
    nr = list(row); nr[h.index("ID")] = "G 9.98"; r.append(nr); write_csv(p, "basethreats.csv", r)
    k = next(k for k in controls(d) if any(q["name"] == "threats" for q in k.get("props", [])))
    t = next(q for q in k["props"] if q["name"] == "threats"); t["value"] = "G 0.1, G 9.98"
@case("09 BOM vor dem JSON", "reject")
def _(d, p): d["__bom__"] = True
@case("11 Nicht-ASCII in CSV-Feldern", "accept")
def _(d, p):
    r = read_csv("tags.csv"); r[1][1] = r[1][1] + " ÄÖÜ ß €"; write_csv(p, "tags.csv", r)
# --- more edge cases ---
@case("12 Link an einer Praktik mit rel reference", "accept")
def _(d, p): d["catalog"]["groups"][0].setdefault("links", []).append({"rel": "reference", "href": "#x"})
@case("13 doppelter Eintrag in threats", "reject")
def _(d, p):
    k = next(k for k in controls(d) if any(q["name"] == "threats" for q in k.get("props", [])))
    t = next(q for q in k["props"] if q["name"] == "threats"); t["value"] = "G 0.1, G 0.1"
@case("14 leerer Eintrag in threats", "reject")
def _(d, p):
    k = next(k for k in controls(d) if any(q["name"] == "threats" for q in k.get("props", [])))
    t = next(q for q in k["props"] if q["name"] == "threats"); t["value"] = "G 0.1, , G 0.2"
@case("15 Label-Platzhalter mit Leerraum innen", "accept")
def _(d, p):
    for k in controls(d):
        q = sprop(k, "result_specification")
        if q and "{{" in q["value"] and "insert" not in q["value"]:
            i = q["value"].index("{{"); j = q["value"].index("}}", i)
            q["value"] = q["value"][:i+2] + "  " + q["value"][i+2:j] + " " + q["value"][j:]; return
@case("16 insert ohne Leerzeichen", "accept")
def _(d, p):
    for k in controls(d):
        s = stmt(k)
        if "{{ insert: param, " in s.get("prose", ""): s["prose"] = s["prose"].replace("{{ insert: param, ", "{{insert:param,").replace(" }}", "}}"); return
@case("17 kaputter insert (Leerzeichen vor Komma)", "reject")
def _(d, p):
    for k in controls(d):
        s = stmt(k)
        if "{{ insert: param, " in s.get("prose", ""): s["prose"] = s["prose"].replace("{{ insert: param, ", "{{ insert: param , ", 1); return
@case("18 verschachtelte Klammern", "reject")
def _(d, p): stmt(by_label(d, "GC.1.1"))["prose"] += " {{a{{b}}"
@case("19 offenes {{ ohne Ende", "reject")
def _(d, p): stmt(by_label(d, "GC.1.1"))["prose"] += " {{offen"
@case("20 NBSP, U+202F und U+001C im Text", "accept")
def _(d, p): stmt(by_label(d, "GC.1.1"))["prose"] += " a b\u001cc"
@case("21 U+2028 und Tab im Text", "accept")
def _(d, p): stmt(by_label(d, "GC.1.1"))["prose"] += " x\ty"
@case("22 Sigma am Wortende und Dotted I im Anforderungstext", "accept")
def _(d, p): stmt(by_label(d, "GC.1.1"))["prose"] += " ΟΔΟΣ İstanbul ẞ"
@case("23 CSV mit CRLF", "accept")
def _(d, p): write_csv(p, "tags.csv", read_csv("tags.csv"), term="\r\n")
@case("24 Nummerierung mit fuehrender Null", "reject")
def _(d, p):
    r = read_csv("practices.csv"); r[1][r[0].index("Nummerierung")] = "01"; write_csv(p, "practices.csv", r)
@case("25 Schwerpunkt leer", "accept")
def _(d, p):
    r = read_csv("practices.csv"); r[1][r[0].index("Schwerpunkt")] = ""; write_csv(p, "practices.csv", r)
@case("26 Nummerierung leer", "accept")
def _(d, p):
    r = read_csv("practices.csv"); r[1][r[0].index("Nummerierung")] = ""; write_csv(p, "practices.csv", r)
@case("27 ChildOfUUID in Grossbuchstaben", "reject")
def _(d, p):
    r = read_csv("target_object_categories.csv"); h = r[0]
    row = next(x for x in r[1:] if x[h.index("ChildOfUUID")]); row[h.index("ChildOfUUID")] = row[h.index("ChildOfUUID")].upper()
    write_csv(p, "target_object_categories.csv", r)
@case("28 item-Parts im Statement", "accept")
def _(d, p):
    stmt(by_label(d, "GC.1.1")).setdefault("parts", []).extend([{"name": "item", "prose": "Erstens"}, {"name": "item", "prose": "Zweitens", "parts": [{"name": "item", "prose": "Unterpunkt"}]}])
@case("29 Statement ohne prose", "accept")
def _(d, p): stmt(by_label(d, "GC.1.1")).pop("prose", None)
@case("30 Parameter ohne label", "reject")
def _(d, p):
    k = next(k for k in controls(d) if k.get("params")); k["params"][0].pop("label")
@case("31 doppelter Schluessel im JSON", "reject")
def _(d, p): d["__dupkey__"] = True
@case("32 NaN im JSON", "reject")
def _(d, p): d["__nan__"] = True
@case("33 einzelnes Surrogat", "reject")
def _(d, p): stmt(by_label(d, "GC.1.1"))["prose"] += "\ud800"
@case("34 Form uuid ohne label", "reject")
def _(d, p):
    k = by_label(d, "GC.1.1"); k["props"] = [x for x in k["props"] if x["name"] != "label"]
@case("35 groups leer unter einer Gruppe", "reject")
def _(d, p):
    g = d["catalog"]["groups"][0]["groups"][0]; g["groups"] = []
@case("36 unbekannter Tag", "accept")
def _(d, p):
    k = next(k for k in controls(d) if any(q["name"] == "tags" for q in k.get("props", [])))
    t = next(q for q in k["props"] if q["name"] == "tags"); t["value"] = t["value"] + ", Gibtesnicht"
@case("37 kombinierendes Zeichen im Titel", "reject")
def _(d, p): by_label(d, "GC.1.1")["title"] += " Büro"
@case("38 Kuerzel mit Leerzeichen am Ende", "accept")
def _(d, p):
    r = read_csv("practices.csv"); r[1][r[0].index("Kürzel")] += " "; write_csv(p, "practices.csv", r)
@case("39 zwei Links auf dasselbe Ziel", "accept")
def _(d, p):
    k = next(k for k in controls(d) if k.get("links")); k["links"].append(dict(k["links"][0]))
@case("40 genau 256 Ebenen", "accept")
def _(d, p): d["__deep__"] = 254
@case("41 257 Ebenen", "reject")
def _(d, p): d["__deep__"] = 255
@case("42 sort-id gleich einer anderen", "accept")
def _(d, p):
    gs = d["catalog"]["groups"]; sid = lambda g: next(x for x in g["props"] if x["name"] == "sort-id")
    sid(gs[3])["value"] = sid(gs[2])["value"]
@case("43 Wert value als Zahl in gelesenem Prop", "reject")
def _(d, p): next(x for x in by_label(d, "GC.1.1")["props"] if x["name"] == "sec_level")["value"] = 1

@case("44 Kuerzel doppelt nach norm", "reject")
def _(d, p):
    r = read_csv("practices.csv"); h = r[0]; nr = list(r[1]); nr[h.index("Kürzel")] = r[1][h.index("Kürzel")] + " "
    nr[h.index("UUID")] = "00000000-0000-0000-0000-000000000000"; r.append(nr); write_csv(p, "practices.csv", r)
@case("45 Zahl als Wert eines Metadaten-Props", "reject")
def _(d, p): d["catalog"]["metadata"].setdefault("props", []).append({"name": "foo", "value": 1})
@case("46 leere Infinitiv-Zelle", "reject")
def _(d, p):
    r = read_csv("action_words.csv"); r[-1][r[0].index("Infinitiv")] = ""; write_csv(p, "action_words.csv", r)
@case("47 action_word nur Leerraum", "accept")
def _(d, p): sprop(by_label(d, "GC.1.1"), "action_word")["value"] = "  "
@case("48 Platzhalter im Label eines Parameters an einer Praktik", "reject")
def _(d, p): d["catalog"]["groups"][0].setdefault("params", []).append({"id": "_11111111-1111-1111-1111-111111111111", "label": "{{x}}"})
@case("49 Parameter ohne id an einer Gruppe", "reject")
def _(d, p): d["catalog"]["groups"][0]["groups"][0].setdefault("params", []).append({"label": "x"})


def serialize(d):
    flags = {k: d.pop(k) for k in list(d) if k.startswith("__")}
    s = json.dumps(d, ensure_ascii=False)
    head = '{"catalog": {'
    if "__dupkey__" in flags:
        s = s.replace(head, head + '"uuid": "a", "uuid": "b", ', 1)
    if "__nan__" in flags:
        s = s.replace(head, head + '"x": NaN, ', 1)
    if "__deep__" in flags:
        n = flags["__deep__"]
        s = s.replace(head, head + '"deep": ' + "[" * n + "]" * n + ", ", 1)
    b = s.encode("utf-8", "surrogatepass")
    if "__bom__" in flags:
        b = b"\xef\xbb\xbf" + b
    return b


def main():
    shutil.rmtree(OUT, ignore_errors=True)
    os.makedirs(OUT)
    failures = 0
    for name, expected, fn in CASES:
        p = os.path.join(OUT, name[:2])
        shutil.copytree(BASE, p)
        d = copy.deepcopy(cat0)
        fn(d, p)
        with open(f"{p}/catalog.json", "wb") as f:
            f.write(serialize(d))
        verdicts, outputs = [], []
        for i, r in enumerate(READERS):
            out = f"{p}/out{i}.jsonl"
            res = subprocess.run(r + ["-catalog", f"{p}/catalog.json", "-namespaces", f"{p}/ns", "-out", out],
                                 capture_output=True)
            verdicts.append("accept" if res.returncode == 0 else "reject")
            outputs.append(open(out, "rb").read() if res.returncode == 0 else None)
        ok = all(v == expected for v in verdicts) and (expected == "reject" or len(set(outputs)) == 1)
        if not ok:
            failures += 1
        print(f"{'ok  ' if ok else 'FAIL'} {name}: expected {expected}, got {', '.join(verdicts)}"
              + ("" if ok or expected == "reject" or len(set(outputs)) == 1 else ", fact books differ"))
    print(f"differential: {len(CASES) - failures} of {len(CASES)} cases pass")
    sys.exit(1 if failures else 0)


main()
