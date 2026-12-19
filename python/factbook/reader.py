"""Building the fact book of one state (sections 1.3 to 6)."""

import os
import re

from . import canon
from .errors import FactbookError, q
from .inputfile import decode_utf8, read_regular_file
from .strictcsv import MAX_CSV_BYTES, parse_table
from .strictjson import loads
from .text import (
    Context,
    check_no_mn,
    collapse_ws,
    name_hash,
    norm,
    norm_with,
    scan_checked,
    sha256_hex,
    simple_lower,
    strip_ws,
)

MAX_CATALOG_BYTES = 64 * 1024 * 1024

_UUID = r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"
UUID_RE = re.compile(_UUID)
ID_UUID_RE = re.compile("_" + _UUID)
NUMBER_RE = re.compile(r"0|[1-9][0-9]*")

NAMESPACE_FILES = {
    "practices.csv": ("Kürzel", "Schwerpunkt", "Nummerierung"),
    "target_object_categories.csv": ("Zielobjekt", "UUID", "ChildOfUUID", "Typ", "Kategorie"),
    "basethreats.csv": ("ID", "uuid"),
    "tags.csv": ("Tag",),
    "documentation_guidelines.csv": ("Begriff",),
    "action_words.csv": ("Infinitiv", "UUID"),
}

ART_ORDER = {"anforderung": 0, "gruppe": 1, "praktik": 2, "zielobjekt": 3}

FB1_FIELDS = {
    "praktik": ("art", "form", "uuid", "kennung", "titel", "beschreibung", "schwerpunkt",
                "nummerierung", "widersprueche"),
    "gruppe": ("art", "form", "praktik", "uuid", "kennung", "titel", "widersprueche"),
    "anforderung": ("art", "form", "uuid", "kennung", "praktik", "gruppe", "eltern",
                    "pflichtgrad", "stufe", "aufwand", "zielobjekte", "voraussetzungen",
                    "parameter", "texte", "bindung", "widersprueche"),
    "zielobjekt": ("art", "uuid", "name", "eltern", "widersprueche"),
}

SCHUTZZIELE = (
    ("confidentiality", "vertraulichkeit"),
    ("integrity", "integritaet"),
    ("availability", "verfuegbarkeit"),
    ("authenticity", "authentizitaet"),
)


def utf8_key(s):
    return s.encode("utf-8")


def check_uuid(value, where):
    if not UUID_RE.fullmatch(value):
        raise FactbookError("%s is not a lowercase UUID: %s" % (where, q(value)))
    return value


# ---------------------------------------------------------------- JSON access


def get_str(obj, key, where, required):
    if key not in obj:
        if required:
            raise FactbookError("%s has no %s" % (where, q(key)))
        return None
    v = obj[key]
    if not isinstance(v, str):
        raise FactbookError("%s: %s is not a string" % (where, q(key)))
    return v


def get_list(obj, key, where):
    """A list of objects; an absent key is an empty list."""
    if key not in obj:
        return []
    v = obj[key]
    if not isinstance(v, list):
        raise FactbookError("%s: %s is not a list" % (where, q(key)))
    for item in v:
        if not isinstance(item, dict):
            raise FactbookError("%s: %s holds a value that is not an object" % (where, q(key)))
    return v


def props_map(obj, where):
    """The props of an element, part or parameter by name. A prop name that
    occurs more than once is an error."""
    out = {}
    for p in get_list(obj, "props", where):
        name = get_str(p, "name", where + " prop", True)
        if name in out:
            raise FactbookError("%s: prop %s occurs more than once" % (where, q(name)))
        out[name] = p
    return out


def prop_value(props, name, where):
    # SPEC-QUESTION: the type of a prop "value" is checked only for props this
    # reader reads; an unread prop with a non-string value is accepted.
    p = props.get(name)
    if p is None:
        return None
    return get_str(p, "value", "%s prop %s" % (where, q(name)), True)


def check_parts(obj, where, top):
    """Check part names (once per element) and prop names on every part."""
    names = set()
    for part in get_list(obj, "parts", where):
        name = get_str(part, "name", where + " part", True)
        if top:
            if name in names:
                raise FactbookError("%s: part %s occurs more than once" % (where, q(name)))
            names.add(name)
        pwhere = "%s part %s" % (where, q(name))
        props_map(part, pwhere)
        check_parts(part, pwhere, False)


def part_named(obj, name, where):
    for part in get_list(obj, "parts", where):
        if part.get("name") == name:
            return part
    return None


# ------------------------------------------------------------------ elements


class Element:
    def __init__(self, kind, obj, where):
        self.kind = kind
        self.obj = obj
        self.id = get_str(obj, "id", "%s without id (%s)" % (kind, where), True)
        self.where = "%s %s" % (kind, q(self.id))
        self.props = props_map(obj, self.where)
        alt = prop_value(self.props, "alt-identifier", self.where)
        if alt is None:
            raise FactbookError("%s has no prop \"alt-identifier\"" % self.where)
        self.uuid = check_uuid(alt, self.where + " alt-identifier")
        self.contradictions = set()
        if ID_UUID_RE.fullmatch(self.id):
            self.form = "uuid"
            label = prop_value(self.props, "label", self.where)
            if label is None:
                raise FactbookError("%s has form uuid but no prop \"label\"" % self.where)
            self.kennung = label
            if self.id[1:] != self.uuid:
                self.contradictions.add("id-ungleich-alt-identifier")
        else:
            self.form = "kennung"
            self.kennung = self.id
        self.title = get_str(obj, "title", self.where, True)
        check_parts(obj, self.where, True)
        self.params = []
        self.param_ids = {}
        for k, p in enumerate(get_list(obj, "params", self.where)):
            pwhere = self.where + " parameter %d" % k
            pid = get_str(p, "id", pwhere, True)
            label = get_str(p, "label", pwhere, True)
            pprops = props_map(p, pwhere)
            palt = prop_value(pprops, "alt-identifier", pwhere)
            if palt is not None:
                check_uuid(palt, pwhere + " alt-identifier")
            if pid in self.param_ids:
                raise FactbookError("%s: two parameters with the id %s" % (self.where, q(pid)))
            self.param_ids[pid] = k
            self.params.append((pid, label, palt))
        self.practice = None
        self.group = None
        self.parent = None


class Catalog:
    def __init__(self, root):
        if not isinstance(root, dict):
            raise FactbookError("the catalogue is not a JSON object")
        if "catalog" not in root or not isinstance(root["catalog"], dict):
            raise FactbookError("the catalogue has no object \"catalog\"")
        catalog = root["catalog"]
        # SPEC-QUESTION: a catalogue without "groups" is read as zero practices,
        # not as an error. Links of practices and groups are not read (section
        # 3.3 only defines links of requirements).
        self.allowed = {id(catalog): ("groups",)}
        self.practices = []
        self.groups = []
        self.requirements = []
        self.by_id = {}
        for k, p in enumerate(get_list(catalog, "groups", "catalog")):
            pe = self._element("praktik", p, "catalog.groups[%d]" % k, ("groups", "controls"))
            self.practices.append(pe)
            for j, g in enumerate(get_list(p, "groups", pe.where)):
                ge = self._element("gruppe", g, "%s groups[%d]" % (pe.where, j), ("controls",))
                ge.practice = pe
                self.groups.append(ge)
                for i, c in enumerate(get_list(g, "controls", ge.where)):
                    self._requirement(c, "%s controls[%d]" % (ge.where, i), pe, ge, None)
            for i, c in enumerate(get_list(p, "controls", pe.where)):
                self._requirement(c, "%s controls[%d]" % (pe.where, i), pe, None, None)
        self._check_placement(root)

    def _element(self, kind, obj, where, allowed):
        e = Element(kind, obj, where)
        if e.id in self.by_id:
            raise FactbookError("two elements with the id %s" % q(e.id))
        self.by_id[e.id] = e
        self.allowed[id(obj)] = allowed
        return e

    def _requirement(self, obj, where, pe, ge, parent):
        re_ = self._element("anforderung", obj, where, ("controls",))
        re_.practice = pe
        re_.group = ge
        re_.parent = parent
        self.requirements.append(re_)
        for i, c in enumerate(get_list(obj, "controls", re_.where)):
            self._requirement(c, "%s controls[%d]" % (re_.where, i), pe, ge, re_)

    def _check_placement(self, root):
        """A groups or controls key anywhere else is an error, even if empty."""
        stack = [root]
        while stack:
            node = stack.pop()
            if isinstance(node, dict):
                allowed = self.allowed.get(id(node), ())
                for key in ("groups", "controls"):
                    if key in node and key not in allowed:
                        raise FactbookError("key %s in a place where it is not allowed" % q(key))
                stack.extend(node.values())
            elif isinstance(node, list):
                stack.extend(node)


# ---------------------------------------------------------------- namespaces


class Lookup:
    """norm(cell) -> row numbers of one column (section 4.1)."""

    def __init__(self, table, column, list_column):
        # SPEC-QUESTION: every cell of a lookup column is checked eagerly (Mn,
        # placeholders, comma), even if no item is ever looked up in it. Two
        # rows with the same norm are an error only when an item matches them
        # ("more than one matching row"), and the output columns UUID/uuid of
        # action_words.csv and basethreats.csv are checked only for matched
        # rows ("where section 3 reads them").
        self.table = table
        self.index = {}
        for row, cell in enumerate(table.column(column)):
            if list_column and "," in cell:
                raise FactbookError(
                    "%s column %s: a cell contains a comma: %s" % (q(table.name), q(column), q(cell))
                )
            self.index.setdefault(norm(cell, None), []).append(row)

    def find(self, item_norm, field):
        rows = self.index.get(item_norm, [])
        if len(rows) > 1:
            raise FactbookError(
                "%s: more than one row matches %s for %s" % (q(self.table.name), q(item_norm), field)
            )
        return rows[0] if rows else None


class Namespaces:
    def __init__(self, directory):
        self.tables = {}
        for fname, cols in NAMESPACE_FILES.items():
            path = os.path.join(directory, fname)
            table = parse_table(read_regular_file(path, MAX_CSV_BYTES), fname)
            table.require(cols)
            self.tables[fname] = table
        prac = self.tables["practices.csv"]
        self.practice_rows = {}
        for row, k in enumerate(prac.column("Kürzel")):
            if k in self.practice_rows:
                raise FactbookError("practices.csv: two rows with the Kürzel %s" % q(k))
            self.practice_rows[k] = row
        self.zielobjekt = Lookup(self.tables["target_object_categories.csv"], "Zielobjekt", True)
        self.threats = Lookup(self.tables["basethreats.csv"], "ID", True)
        self.tags = Lookup(self.tables["tags.csv"], "Tag", True)
        self.docs = Lookup(self.tables["documentation_guidelines.csv"], "Begriff", True)
        # SPEC-QUESTION: section 4.1 forbids commas in "a column used for such a
        # lookup", "such" being the lookups of the four list props. Infinitiv is
        # looked up for handlungswort, which is not split, so the comma rule is
        # not applied to it.
        self.action = Lookup(self.tables["action_words.csv"], "Infinitiv", False)


# ------------------------------------------------------------------- entries


def statement_text(stmt, where):
    """Section 4.3: prose of statement, then " " + prose of every item part
    inside it, depth first, in document order. None if neither exists."""
    prose = get_str(stmt, "prose", where + " statement", False)
    items = []

    def walk(part):
        for sub in get_list(part, "parts", where):
            if sub.get("name") == "item":
                p = get_str(sub, "prose", where + " item part", False)
                if p is None:
                    raise FactbookError("%s: part item without prose" % where)
                items.append(p)
            walk(sub)

    walk(stmt)
    if prose is None and not items:
        return None
    return (prose or "") + "".join(" " + p for p in items)


def split_items(value, field, ctx):
    """Section 4.1: split at ',', trim, no empty item, no two equal norms."""
    items = []
    seen = set()
    for raw in value.split(","):
        item = strip_ws(raw)
        if item == "":
            raise FactbookError("prop for %s has an empty item: %s" % (field, q(value)))
        n = norm(item, ctx)
        if n in seen:
            raise FactbookError("prop for %s has two items with the same norm: %s" % (field, q(value)))
        seen.add(n)
        items.append(n)
    return items


def practice_entry(pe, ns, sort_counts):
    e = {"art": "praktik", "form": pe.form, "uuid": pe.uuid, "kennung": pe.kennung}
    e["titel"] = name_hash(pe.title, None)
    if pe.form == "uuid":
        ov = part_named(pe.obj, "overview", pe.where)
        desc = get_str(ov, "prose", pe.where + " part overview", False) if ov is not None else None
    else:
        lab = pe.props.get("label")
        desc = get_str(lab, "remarks", pe.where + " prop label", False) if lab is not None else None
    if desc is not None:
        e["beschreibung"] = name_hash(desc, None)
    sort_id = prop_value(pe.props, "sort-id", pe.where)
    if sort_id is not None:
        e["sort_id"] = sort_id
    contr = set(pe.contradictions)
    row = ns.practice_rows.get(pe.kennung)
    table = ns.tables["practices.csv"]
    if row is None:
        contr.add("praktik-nicht-in-csv")
    else:
        sp = table.cell(row, "Schwerpunkt")
        if sp != "":
            e["schwerpunkt"] = sp
        num = table.cell(row, "Nummerierung")
        if num != "":
            if not NUMBER_RE.fullmatch(num):
                raise FactbookError(
                    "practices.csv: Nummerierung of %s is not a decimal number: %s" % (q(pe.kennung), q(num))
                )
            e["nummerierung"] = int(num)
    if sort_id is not None and "nummerierung" in e and sort_id != str(e["nummerierung"]):
        contr.add("sort-id-ungleich-nummerierung")
    if sort_id is not None and sort_counts[sort_id] > 1:
        contr.add("sort-id-doppelt")
    e["widersprueche"] = sorted(contr, key=utf8_key)
    return e


def group_entry(ge):
    return {
        "art": "gruppe",
        "form": ge.form,
        "praktik": ge.practice.uuid,
        "uuid": ge.uuid,
        "kennung": ge.kennung,
        "titel": name_hash(ge.title, None),
        "widersprueche": sorted(ge.contradictions, key=utf8_key),
    }


def requirement_entry(r, cat, ns):
    w = r.where
    ctx = Context(r.param_ids)
    contr = set(r.contradictions)
    e = {"art": "anforderung", "form": r.form, "uuid": r.uuid, "kennung": r.kennung,
         "praktik": r.practice.uuid}
    if r.group is not None:
        e["gruppe"] = r.group.uuid
    if r.parent is not None:
        e["eltern"] = r.parent.uuid

    stmts = [p for p in get_list(r.obj, "parts", w) if p.get("name") == "statement"]
    if len(stmts) != 1:
        raise FactbookError("%s: part statement occurs %d times, not once" % (w, len(stmts)))
    stmt = stmts[0]
    sw = w + " part statement"
    sprops = props_map(stmt, sw)

    v = prop_value(sprops, "modal_verb", sw)
    if v is not None:
        e["pflichtgrad"] = v
    v = prop_value(r.props, "sec_level", w)
    if v is not None:
        e["stufe"] = v
    v = prop_value(r.props, "effort_level", w)
    if v is not None:
        e["aufwand"] = v
    sz = {}
    for prop, key in SCHUTZZIELE:
        v = prop_value(r.props, prop, w)
        if v is not None:
            sz[key] = v
    e["schutzziele"] = sz

    # handlungswort: one item, looked up as in section 4.1, not split.
    # SPEC-QUESTION: the empty-item rule of 4.1 is part of splitting, so an
    # empty action_word is not an error; norm("") is looked up like any item.
    v = prop_value(sprops, "action_word", sw)
    if v is not None:
        n = norm(v, ctx)
        row = ns.action.find(n, "handlungswort")
        if row is None:
            contr.add("unbekannt:handlungswort:" + sha256_hex(n))
        else:
            e["handlungswort"] = check_uuid(
                ns.tables["action_words.csv"].cell(row, "UUID"), "action_words.csv UUID"
            )

    def list_field(field, value, lookup, write):
        out = []
        for n in split_items(value, field, ctx):
            row = lookup.find(n, field)
            if row is None:
                contr.add("unbekannt:%s:%s" % (field, sha256_hex(n)))
            else:
                out.append(write(row, n))
        # SPEC-QUESTION: two items matching rows with the same output value
        # (e.g. two basethreats rows sharing a uuid) are both written; the
        # text says "sorted", not "each once".
        e[field] = sorted(out, key=utf8_key)

    v = prop_value(sprops, "target_object_categories", sw)
    if v is not None:
        t = ns.tables["target_object_categories.csv"]
        list_field("zielobjekte", v, ns.zielobjekt,
                   lambda row, n: check_uuid(t.cell(row, "UUID"), "target_object_categories.csv UUID"))
    v = prop_value(r.props, "threats", w)
    if v is not None:
        t2 = ns.tables["basethreats.csv"]
        list_field("gefaehrdungen", v, ns.threats,
                   lambda row, n: check_uuid(t2.cell(row, "uuid"), "basethreats.csv uuid"))
    v = prop_value(r.props, "tags", w)
    if v is not None:
        list_field("tags", v, ns.tags, lambda row, n: sha256_hex(n))
    v = prop_value(sprops, "documentation", sw)
    if v is not None:
        list_field("dokumente", v, ns.docs, lambda row, n: sha256_hex(n))

    req, rel = set(), set()
    for link in get_list(r.obj, "links", w):
        href = get_str(link, "href", w + " link", True)
        kind = get_str(link, "rel", w + " link", True)
        if kind not in ("required", "related"):
            raise FactbookError("%s: link with rel %s" % (w, q(kind)))
        target = cat.by_id.get(href[1:]) if href.startswith("#") else None
        if target is None:
            raise FactbookError("%s: link href names no element: %s" % (w, q(href)))
        (req if kind == "required" else rel).add(target.uuid)
    e["voraussetzungen"] = sorted(req, key=utf8_key)
    e["verwandt"] = sorted(rel, key=utf8_key)

    label_norms = []
    plist = []
    for pid, label, palt in r.params:
        # SPEC-QUESTION: a parameter label is a text of the requirement, so an
        # insert placeholder in it is allowed if it names a parameter. Label
        # placeholders inside a label are only replaced by {{param}}; they are
        # not resolved (resolution would need norm(label) itself), so neither
        # the "more than one" error nor a contradiction can come from them.
        ln = norm(label, ctx)
        label_norms.append(ln)
        item = {"label": sha256_hex(ln)}
        if palt is not None:
            item["alt"] = palt
        plist.append(item)
    e["parameter"] = plist
    if r.form == "uuid" and any(not ID_UUID_RE.fullmatch(pid) for pid, _, _ in r.params):
        contr.add("form-gemischt:parameter")

    texts = {"titel": r.title}
    st = statement_text(stmt, w)
    if st is not None:
        texts["anforderung"] = st
    gd = part_named(r.obj, "guidance", w)
    if gd is not None:
        v = get_str(gd, "prose", w + " part guidance", False)
        if v is not None:
            texts["erlaeuterung"] = v
    v = prop_value(sprops, "result", sw)
    if v is not None:
        texts["ergebnis"] = v
    v = prop_value(sprops, "result_specification", sw)
    if v is not None:
        texts["ergebnis_zusatz"] = v

    def resolve(ph, field):
        if ph.kind == "insert":
            return r.param_ids[ph.value]
        n = collapse_ws(ph.value)
        hits = [k for k, ln in enumerate(label_norms) if ln == n]
        if len(hits) > 1:
            raise FactbookError("%s: label placeholder names more than one parameter: %s" % (w, q(ph.value)))
        if not hits:
            if field is not None:
                contr.add("platzhalter-ohne-parameter:" + field)
            return -1
        return hits[0]

    texte, bindung = {}, {}
    for key, text in texts.items():
        check_no_mn(text)
        found = scan_checked(text, ctx)
        texte[key] = sha256_hex(norm_with(text, found))
        if found:
            bindung[key] = [resolve(ph, key) for ph in found]
    e["texte"] = texte
    e["bindung"] = bindung

    # Section 4.4: substitute key.
    st = st if st is not None else ""
    found = scan_checked(st, ctx)
    out, pos = [], 0
    for ph in found:
        out.append(st[pos:ph.start])
        if ph.kind == "insert":
            out.append("{{" + r.params[r.param_ids[ph.value]][1] + "}}")
        else:
            resolve(ph, None)
            out.append("{{" + strip_ws(ph.value) + "}}")
        pos = ph.end
    out.append(st[pos:])
    e["ersatz"] = sha256_hex(collapse_ws(simple_lower("".join(out))))

    v = prop_value(sprops, "practice", sw)
    if v is not None:
        pn = norm(v, ctx)
        e["praktik_prop"] = sha256_hex(pn)
        # SPEC-QUESTION: "differs from titel" is read as: the written values
        # differ, i.e. norm(prop) != norm(title), not the raw strings.
        if pn != norm(r.practice.title, None):
            contr.add("praktik-prop-ungleich-baum")

    e["widersprueche"] = sorted(contr, key=utf8_key)
    return e


def zielobjekt_entries(ns):
    t = ns.tables["target_object_categories.csv"]
    seen = set()
    out = []
    for row in range(len(t.rows)):
        uuid = check_uuid(t.cell(row, "UUID"), "target_object_categories.csv UUID")
        if uuid in seen:
            raise FactbookError("target_object_categories.csv: two rows with the UUID %s" % q(uuid))
        seen.add(uuid)
        e = {"art": "zielobjekt", "uuid": uuid, "name": name_hash(t.cell(row, "Zielobjekt"), None)}
        parent = t.cell(row, "ChildOfUUID")
        if parent != "":
            e["eltern"] = check_uuid(parent, "target_object_categories.csv ChildOfUUID")
        for col, key in (("Typ", "typ"), ("Kategorie", "kategorie")):
            v = t.cell(row, col)
            if v != "":
                e[key] = v
        e["widersprueche"] = []
        out.append(e)
    return out


def sort_key(e):
    art = e["art"]
    if art == "gruppe":
        return (ART_ORDER[art], utf8_key(e["praktik"]), utf8_key(e["uuid"]))
    return (ART_ORDER[art], utf8_key(e["uuid"]))


def build_entries(root, ns):
    cat = Catalog(root)
    entries = []
    sort_counts = {}
    for pe in cat.practices:
        s = prop_value(pe.props, "sort-id", pe.where)
        if s is not None:
            sort_counts[s] = sort_counts.get(s, 0) + 1
    for pe in cat.practices:
        entries.append(practice_entry(pe, ns, sort_counts))
    for ge in cat.groups:
        entries.append(group_entry(ge))
    for r in cat.requirements:
        entries.append(requirement_entry(r, cat, ns))
    entries.extend(zielobjekt_entries(ns))
    keys = {}
    for e in entries:
        k = sort_key(e)
        if k in keys:
            raise FactbookError("two %s entries with the same key" % e["art"])
        keys[k] = True
    entries.sort(key=sort_key)
    return entries


def fb1(entries):
    leaves = []
    for e in entries:
        fields = FB1_FIELDS[e["art"]]
        leaves.append(canon.encode({k: e[k] for k in fields if k in e}).encode("ascii"))
    return "fb1:" + canon.merkle_root(leaves).hex()


def read_state(catalog_path, namespace_dir):
    """Return (fact book bytes, fb1 string). Raises FactbookError."""
    data = read_regular_file(catalog_path, MAX_CATALOG_BYTES)
    root = loads(decode_utf8(data, catalog_path))
    ns = Namespaces(namespace_dir)
    entries = build_entries(root, ns)
    book = "".join(canon.encode(e) + "\n" for e in entries).encode("ascii")
    return book, fb1(entries)
