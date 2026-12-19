"""Small hand-made fixtures for the reader tests."""

import copy
import hashlib
import json
import os
import tempfile
import unittest

from factbook.errors import FactbookError
from factbook.reader import read_state

U_P1 = "11111111-1111-4111-8111-111111111111"
U_P2 = "22222222-2222-4222-8222-222222222222"
U_G1 = "33333333-3333-4333-8333-333333333333"
U_R1 = "44444444-4444-4444-8444-444444444444"
U_R2 = "55555555-5555-4555-8555-555555555555"
U_R3 = "66666666-6666-4666-8666-666666666666"
U_PA = "77777777-7777-4777-8777-777777777777"
U_PB = "88888888-8888-4888-8888-888888888888"
U_Z1 = "99999999-9999-4999-8999-999999999999"
U_Z2 = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
U_T1 = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
U_A1 = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"


def sha(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def prop(name, value, **extra):
    p = {"name": name, "value": value}
    p.update(extra)
    return p


def base_catalog():
    """One practice P (form kennung) with one group and a requirement P.1.1
    that has a sub-requirement P.1.1.1; a requirement P.2 directly below P."""
    r1 = {
        "id": "P.1.1",
        "title": "Titel eins",
        "params": [
            {"id": "p.1.1-prm1", "label": "einem Standard",
             "props": [prop("alt-identifier", U_PA)]},
            {"id": "p.1.1-prm2", "label": "einer Frist",
             "props": [prop("alt-identifier", U_PB)]},
        ],
        "props": [
            prop("alt-identifier", U_R1),
            prop("sec_level", "normal-SdT"),
            prop("effort_level", "2"),
            prop("confidentiality", "1"),
            prop("integrity", "0"),
            prop("threats", "G 0.1"),
            prop("tags", "Zero Trust"),
        ],
        "links": [{"href": "#P.2", "rel": "required"}, {"href": "#P", "rel": "related"}],
        "parts": [
            {
                "id": "P.1.1_stm",
                "name": "statement",
                "props": [
                    prop("modal_verb", "MUSS"),
                    prop("action_word", "regeln"),
                    prop("result", "Regeln nach {{einem Standard}}"),
                    prop("result_specification", "binnen {{ einer  Frist }}"),
                    prop("target_object_categories", "Server"),
                    prop("documentation", "Richtlinie"),
                    prop("practice", "Praktik Eins"),
                ],
                "prose": "Die Institution MUSS nach {{ insert: param, p.1.1-prm1 }} regeln.",
            },
            {"id": "P.1.1_gdn", "name": "guidance", "prose": "Hinweis."},
        ],
        "controls": [
            {
                "id": "P.1.1.1",
                "title": "Unter",
                "props": [prop("alt-identifier", U_R3)],
                "parts": [{"name": "statement", "prose": "Unteranforderung."}],
            }
        ],
    }
    r2 = {
        "id": "P.2",
        "title": "Direkt",
        "props": [prop("alt-identifier", U_R2)],
        "parts": [{"name": "statement", "prose": "Direkt unter der Praktik."}],
    }
    practice = {
        "id": "P",
        "title": "Praktik Eins",
        "props": [prop("label", "P", remarks="Beschreibung der Praktik"),
                  prop("alt-identifier", U_P1), prop("sort-id", "1")],
        "groups": [
            {"id": "P.1", "title": "Gruppe", "props": [prop("label", "1"), prop("alt-identifier", U_G1)],
             "controls": [r1]},
        ],
        "controls": [r2],
    }
    return {"catalog": {"uuid": "x", "metadata": {"title": "t"}, "groups": [practice]}}


def base_csvs():
    return {
        "practices.csv": "Kürzel,Begriff,Schwerpunkt,Nummerierung\nP,Praktik Eins,Technisch,1\n",
        "target_object_categories.csv": (
            "Zielobjekt,Definition,Typ,Kategorie,ChildOfUUID,UUID\n"
            "Server,Ein Server,IT-System,Technisch,%s,%s\n"
            "IT-Systeme,Alle,,-,,%s\n" % (U_Z2, U_Z1, U_Z2)
        ),
        "basethreats.csv": "ID,Begriff,uuid\nG 0.1,Feuer,%s\n" % U_T1,
        "tags.csv": "Tag,Bedeutung\nZero Trust,Kein Vertrauen\n",
        "documentation_guidelines.csv": "Begriff,Definition\nRichtlinie,Ein Dokument\n",
        "action_words.csv": "Infinitiv,UUID\nregeln,%s\n" % U_A1,
    }


class StateTestCase(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.dir = self._tmp.name

    def tearDown(self):
        self._tmp.cleanup()

    def write_state(self, catalog=None, csvs=None, raw_catalog=None, sub="s"):
        d = os.path.join(self.dir, sub)
        ns = os.path.join(d, "ns")
        os.makedirs(ns, exist_ok=True)
        cat_path = os.path.join(d, "catalog.json")
        if raw_catalog is None:
            raw_catalog = json.dumps(catalog if catalog is not None else base_catalog(),
                                     ensure_ascii=False, indent=1)
        if isinstance(raw_catalog, str):
            raw_catalog = raw_catalog.encode("utf-8")
        with open(cat_path, "wb") as f:
            f.write(raw_catalog)
        for name, content in (csvs if csvs is not None else base_csvs()).items():
            if isinstance(content, str):
                content = content.encode("utf-8")
            with open(os.path.join(ns, name), "wb") as f:
                f.write(content)
        return cat_path, ns

    def run_state(self, catalog=None, csvs=None, raw_catalog=None, sub="s"):
        cat_path, ns = self.write_state(catalog, csvs, raw_catalog, sub)
        book, fp = read_state(cat_path, ns)
        entries = [json.loads(line) for line in book.decode("ascii").splitlines()]
        return entries, fp, book

    def assert_error(self, catalog=None, csvs=None, raw_catalog=None, contains=None):
        with self.assertRaises(FactbookError) as cm:
            self.run_state(catalog, csvs, raw_catalog)
        if contains:
            self.assertIn(contains, str(cm.exception))
        return cm.exception

    @staticmethod
    def entry(entries, art, **match):
        for e in entries:
            if e["art"] == art and all(e.get(k) == v for k, v in match.items()):
                return e
        raise AssertionError("no %s entry with %r" % (art, match))


def cat():
    return copy.deepcopy(base_catalog())


def practice(c):
    return c["catalog"]["groups"][0]


def req1(c):
    return practice(c)["groups"][0]["controls"][0]


def stmt(r):
    return [p for p in r["parts"] if p["name"] == "statement"][0]


def set_prop(obj, name, value):
    for p in obj["props"]:
        if p["name"] == name:
            p["value"] = value
            return
    obj["props"].append(prop(name, value))


def del_prop(obj, name):
    obj["props"] = [p for p in obj["props"] if p["name"] != name]
