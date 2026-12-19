import copy
import hashlib
import json
import unittest

from helpers import (
    U_A1, U_G1, U_P1, U_P2, U_PA, U_PB, U_R1, U_R2, U_R3, U_T1, U_Z1, U_Z2,
    StateTestCase, base_csvs, cat, del_prop, practice, prop, req1, set_prop, sha, stmt,
)


class BaseStateTest(StateTestCase):
    def test_base_entries(self):
        entries, fp, book = self.run_state()
        self.assertTrue(fp.startswith("fb1:"))
        self.assertEqual(len(fp), 4 + 64)
        arts = [e["art"] for e in entries]
        self.assertEqual(arts, ["anforderung"] * 3 + ["gruppe", "praktik"] + ["zielobjekt"] * 2)
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertEqual(r["kennung"], "P.1.1")
        self.assertEqual(r["form"], "kennung")
        self.assertEqual(r["praktik"], U_P1)
        self.assertEqual(r["gruppe"], U_G1)
        self.assertNotIn("eltern", r)
        self.assertEqual(r["pflichtgrad"], "MUSS")
        self.assertEqual(r["stufe"], "normal-SdT")
        self.assertEqual(r["aufwand"], "2")
        self.assertEqual(r["schutzziele"], {"vertraulichkeit": "1", "integritaet": "0"})
        self.assertEqual(r["handlungswort"], U_A1)
        self.assertEqual(r["zielobjekte"], [U_Z1])
        self.assertEqual(r["gefaehrdungen"], [U_T1])
        self.assertEqual(r["tags"], [sha("Zero Trust")])
        self.assertEqual(r["dokumente"], [sha("Richtlinie")])
        self.assertEqual(r["voraussetzungen"], [U_R2])
        self.assertEqual(r["verwandt"], [U_P1])
        self.assertEqual(r["parameter"], [{"alt": U_PA, "label": sha("einem Standard")},
                                          {"alt": U_PB, "label": sha("einer Frist")}])
        self.assertEqual(r["texte"], {
            "titel": sha("Titel eins"),
            "anforderung": sha("Die Institution MUSS nach {{param}} regeln."),
            "erlaeuterung": sha("Hinweis."),
            "ergebnis": sha("Regeln nach {{param}}"),
            "ergebnis_zusatz": sha("binnen {{param}}"),
        })
        self.assertEqual(r["bindung"], {"anforderung": [0], "ergebnis": [0], "ergebnis_zusatz": [1]})
        self.assertEqual(r["ersatz"], sha("die institution muss nach {{einem standard}} regeln."))
        self.assertEqual(r["praktik_prop"], sha("Praktik Eins"))
        self.assertEqual(r["widersprueche"], [])
        sub = self.entry(entries, "anforderung", uuid=U_R3)
        self.assertEqual(sub["eltern"], U_R1)
        self.assertEqual(sub["gruppe"], U_G1)
        self.assertEqual(sub["schutzziele"], {})
        self.assertEqual(sub["bindung"], {})
        self.assertEqual(sub["voraussetzungen"], [])
        self.assertEqual(sub["parameter"], [])
        for key in ("zielobjekte", "gefaehrdungen", "tags", "dokumente", "handlungswort",
                    "pflichtgrad", "stufe", "aufwand", "praktik_prop"):
            self.assertNotIn(key, sub)
        direct = self.entry(entries, "anforderung", uuid=U_R2)
        self.assertNotIn("gruppe", direct)
        self.assertNotIn("eltern", direct)
        p = self.entry(entries, "praktik")
        self.assertEqual(p, {"art": "praktik", "form": "kennung", "uuid": U_P1, "kennung": "P",
                             "titel": sha("Praktik Eins"), "beschreibung": sha("Beschreibung der Praktik"),
                             "sort_id": "1", "schwerpunkt": "Technisch", "nummerierung": 1,
                             "widersprueche": []})
        g = self.entry(entries, "gruppe")
        self.assertEqual(g, {"art": "gruppe", "form": "kennung", "praktik": U_P1, "uuid": U_G1,
                             "kennung": "P.1", "titel": sha("Gruppe"), "widersprueche": []})
        z1 = self.entry(entries, "zielobjekt", uuid=U_Z1)
        self.assertEqual(z1, {"art": "zielobjekt", "uuid": U_Z1, "name": sha("Server"), "eltern": U_Z2,
                              "typ": "IT-System", "kategorie": "Technisch", "widersprueche": []})
        z2 = self.entry(entries, "zielobjekt", uuid=U_Z2)
        self.assertEqual(z2, {"art": "zielobjekt", "uuid": U_Z2, "name": sha("IT-Systeme"),
                              "kategorie": "-", "widersprueche": []})

    def test_lines_are_canonical(self):
        entries, fp, book = self.run_state()
        self.assertTrue(book.endswith(b"\n"))
        for line, e in zip(book.split(b"\n"), entries):
            self.assertEqual(line, json.dumps(e, sort_keys=True, separators=(",", ":")).encode())

    def test_fb1_leaf_projection(self):
        entries, fp, _ = self.run_state()
        keep = {
            "praktik": {"art", "form", "uuid", "kennung", "titel", "beschreibung", "schwerpunkt",
                        "nummerierung", "widersprueche"},
            "gruppe": {"art", "form", "praktik", "uuid", "kennung", "titel", "widersprueche"},
            "anforderung": {"art", "form", "uuid", "kennung", "praktik", "gruppe", "eltern",
                            "pflichtgrad", "stufe", "aufwand", "zielobjekte", "voraussetzungen",
                            "parameter", "texte", "bindung", "widersprueche"},
            "zielobjekt": {"art", "uuid", "name", "eltern", "widersprueche"},
        }
        leaves = []
        for e in entries:
            leaf = {k: v for k, v in e.items() if k in keep[e["art"]]}
            leaves.append(json.dumps(leaf, sort_keys=True, separators=(",", ":")).encode())
        h = lambda b: hashlib.sha256(b).digest()

        def mth(ls):
            if len(ls) == 1:
                return h(b"\x00" + ls[0])
            k = 1 << ((len(ls) - 1).bit_length() - 1)
            return h(b"\x01" + mth(ls[:k]) + mth(ls[k:]))

        self.assertEqual(len(leaves), 7)
        self.assertEqual(fp, "fb1:" + mth(leaves).hex())
        # sort_id, schutzziele and ersatz are not in a leaf.
        self.assertNotIn(b"sort_id", b"".join(leaves))
        self.assertNotIn(b"ersatz", b"".join(leaves))

    def test_order(self):
        entries, _, _ = self.run_state()
        uu = [e["uuid"] for e in entries if e["art"] == "anforderung"]
        self.assertEqual(uu, sorted(uu))


class FormTest(StateTestCase):
    def uuid_form_catalog(self):
        c = cat()
        r = req1(c)
        r["id"] = "_" + U_R1
        set_prop(r, "label", "P.1.1")
        return c

    def test_uuid_form_uses_label(self):
        entries, _, _ = self.run_state(self.uuid_form_catalog())
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertEqual(r["form"], "uuid")
        self.assertEqual(r["kennung"], "P.1.1")
        self.assertIn("form-gemischt:parameter", r["widersprueche"])

    def test_uuid_form_with_uuid_params_not_mixed(self):
        c = self.uuid_form_catalog()
        r = req1(c)
        r["params"][0]["id"] = "_" + U_PA
        r["params"][1]["id"] = "_" + U_PB
        stmt(r)["prose"] = "X {{ insert: param, _%s }}." % U_PA
        entries, _, _ = self.run_state(c)
        self.assertNotIn("form-gemischt:parameter", self.entry(entries, "anforderung", uuid=U_R1)["widersprueche"])

    def test_uuid_form_needs_label(self):
        c = self.uuid_form_catalog()
        del_prop(req1(c), "label")
        self.assert_error(c, contains="label")

    def test_id_differs_from_alt_identifier(self):
        c = cat()
        g = practice(c)["groups"][0]
        g["id"] = "_" + U_R3.replace("6", "7")
        set_prop(g, "label", "P.1")
        entries, _, _ = self.run_state(c)
        e = self.entry(entries, "gruppe")
        self.assertEqual(e["form"], "uuid")
        self.assertEqual(e["widersprueche"], ["id-ungleich-alt-identifier"])

    def test_uppercase_uuid_id_is_kennung_form(self):
        c = cat()
        g = practice(c)["groups"][0]
        g["id"] = "_" + U_Z2.upper()
        entries, _, _ = self.run_state(c)
        self.assertEqual(self.entry(entries, "gruppe")["form"], "kennung")

    def test_missing_id(self):
        c = cat()
        del req1(c)["id"]
        self.assert_error(c, contains="without id")

    def test_missing_alt_identifier(self):
        c = cat()
        del_prop(req1(c), "alt-identifier")
        self.assert_error(c, contains="alt-identifier")

    def test_alt_identifier_not_uuid(self):
        c = cat()
        set_prop(req1(c), "alt-identifier", U_Z2.upper())
        self.assert_error(c, contains="UUID")

    def test_param_alt_identifier_not_uuid(self):
        c = cat()
        req1(c)["params"][0]["props"][0]["value"] = "x"
        self.assert_error(c, contains="UUID")

    def test_duplicate_id(self):
        c = cat()
        practice(c)["controls"][0]["id"] = "P.1.1"
        self.assert_error(c, contains="two elements")

    def test_duplicate_requirement_uuid(self):
        c = cat()
        set_prop(practice(c)["controls"][0], "alt-identifier", U_R1)
        self.assert_error(c, contains="same key")

    def test_duplicate_prop_on_element(self):
        c = cat()
        req1(c)["props"].append(prop("tags", "Zero Trust"))
        self.assert_error(c, contains="more than once")

    def test_duplicate_prop_on_part(self):
        c = cat()
        guidance = [p for p in req1(c)["parts"] if p["name"] == "guidance"][0]
        guidance["props"] = [prop("x", "1"), prop("x", "2")]
        self.assert_error(c, contains="more than once")

    def test_duplicate_prop_on_nested_part(self):
        c = cat()
        stmt(req1(c))["parts"] = [{"name": "item", "prose": "a",
                                   "props": [prop("label", "a"), prop("label", "b")]}]
        self.assert_error(c, contains="more than once")

    def test_duplicate_prop_on_parameter(self):
        c = cat()
        req1(c)["params"][0]["props"].append(prop("alt-identifier", U_PA))
        self.assert_error(c, contains="more than once")

    def test_duplicate_part(self):
        c = cat()
        req1(c)["parts"].append({"name": "guidance", "prose": "x"})
        self.assert_error(c, contains="more than once")

    def test_param_without_label_or_id(self):
        c = cat()
        del req1(c)["params"][1]["label"]
        self.assert_error(c, contains="label")
        c = cat()
        del req1(c)["params"][1]["id"]
        self.assert_error(c, contains="id")

    def test_duplicate_param_id(self):
        c = cat()
        req1(c)["params"][1]["id"] = "p.1.1-prm1"
        self.assert_error(c, contains="two parameters")


class PlacementTest(StateTestCase):
    def test_groups_in_group(self):
        c = cat()
        practice(c)["groups"][0]["groups"] = []
        self.assert_error(c, contains="groups")

    def test_controls_in_catalog(self):
        c = cat()
        c["catalog"]["controls"] = []
        self.assert_error(c, contains="controls")

    def test_groups_in_requirement(self):
        c = cat()
        req1(c)["groups"] = []
        self.assert_error(c, contains="groups")

    def test_controls_elsewhere(self):
        c = cat()
        c["catalog"]["metadata"]["controls"] = []
        self.assert_error(c, contains="controls")
        c = cat()
        stmt(req1(c))["controls"] = []
        self.assert_error(c, contains="controls")


class PracticeTest(StateTestCase):
    def test_not_in_csv(self):
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nQ,Technisch,1\n"
        entries, _, _ = self.run_state(csvs=csvs)
        p = self.entry(entries, "praktik")
        self.assertEqual(p["widersprueche"], ["praktik-nicht-in-csv"])
        self.assertNotIn("schwerpunkt", p)
        self.assertNotIn("nummerierung", p)

    def test_kuerzel_byte_equal(self):
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP ,Technisch,1\n"
        entries, _, _ = self.run_state(csvs=csvs)
        self.assertEqual(self.entry(entries, "praktik")["widersprueche"], ["praktik-nicht-in-csv"])

    def test_empty_cells(self):
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,,\n"
        entries, _, _ = self.run_state(csvs=csvs)
        p = self.entry(entries, "praktik")
        self.assertNotIn("schwerpunkt", p)
        self.assertNotIn("nummerierung", p)
        self.assertEqual(p["widersprueche"], [])

    def test_nummerierung_must_be_decimal(self):
        for bad in ("01", "1.0", "+1", " 1", "١"):
            csvs = base_csvs()
            csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,T,%s\n" % bad
            self.assert_error(csvs=csvs, contains="Nummerierung")

    def test_nummerierung_zero(self):
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,T,0\n"
        entries, _, _ = self.run_state(csvs=csvs)
        p = self.entry(entries, "praktik")
        self.assertEqual(p["nummerierung"], 0)
        self.assertEqual(p["widersprueche"], ["sort-id-ungleich-nummerierung"])

    def test_duplicate_kuerzel(self):
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,T,1\nP,T,2\n"
        self.assert_error(csvs=csvs, contains="two rows")

    def test_sort_id_double_and_unequal(self):
        c = cat()
        p2 = {"id": "Q", "title": "Zwei", "props": [prop("alt-identifier", U_P2), prop("sort-id", "1")]}
        c["catalog"]["groups"].append(p2)
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,T,1\nQ,T,2\n"
        entries, _, _ = self.run_state(c, csvs)
        self.assertEqual(self.entry(entries, "praktik", uuid=U_P1)["widersprueche"], ["sort-id-doppelt"])
        self.assertEqual(self.entry(entries, "praktik", uuid=U_P2)["widersprueche"],
                         ["sort-id-doppelt", "sort-id-ungleich-nummerierung"])
        q = self.entry(entries, "praktik", uuid=U_P2)
        self.assertNotIn("beschreibung", q)

    def test_uuid_form_description_from_overview(self):
        c = cat()
        p = practice(c)
        p["id"] = "_" + U_P1
        p["parts"] = [{"name": "overview", "prose": "Ueberblick  hier"}]
        req1(c)["links"] = [{"href": "#_" + U_P1, "rel": "related"}]
        entries, _, _ = self.run_state(c)
        self.assertEqual(self.entry(entries, "praktik")["beschreibung"], sha("Ueberblick hier"))

    def test_insert_in_practice_title(self):
        c = cat()
        practice(c)["title"] = "{{ insert: param, p.1.1-prm1 }}"
        self.assert_error(c, contains="does not belong")


class GroupKeyTest(StateTestCase):
    def test_same_group_uuid_in_two_practices(self):
        c = cat()
        g2 = copy.deepcopy(practice(c)["groups"][0])
        g2["id"] = "Q.1"
        g2["controls"] = []
        c["catalog"]["groups"].append({"id": "Q", "title": "Zwei", "props": [prop("alt-identifier", U_P2)],
                                       "groups": [g2]})
        entries, _, _ = self.run_state(c)
        gs = [e for e in entries if e["art"] == "gruppe"]
        self.assertEqual([(g["praktik"], g["uuid"]) for g in gs], sorted([(U_P1, U_G1), (U_P2, U_G1)]))

    def test_same_group_uuid_in_one_practice(self):
        c = cat()
        g2 = copy.deepcopy(practice(c)["groups"][0])
        g2["id"] = "P.9"
        g2["controls"] = []
        practice(c)["groups"].append(g2)
        self.assert_error(c, contains="same key")


class ListTest(StateTestCase):
    def test_split_trim_sort_unknown(self):
        c = cat()
        stmt(req1(c))["props"][4]["value"] = " IT-Systeme ,Server, Drucker"
        entries, _, _ = self.run_state(c)
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertEqual(r["zielobjekte"], sorted([U_Z1, U_Z2]))
        self.assertEqual(r["widersprueche"], ["unbekannt:zielobjekte:" + sha("Drucker")])

    def test_all_unknown_written_empty(self):
        c = cat()
        set_prop(req1(c), "tags", "Foo")
        entries, _, _ = self.run_state(c)
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertEqual(r["tags"], [])
        self.assertEqual(r["widersprueche"], ["unbekannt:tags:" + sha("Foo")])

    def test_lookup_uses_norm(self):
        c = cat()
        set_prop(req1(c), "tags", "Zero  Trust")
        entries, _, _ = self.run_state(c)
        self.assertEqual(self.entry(entries, "anforderung", uuid=U_R1)["tags"], [sha("Zero Trust")])

    def test_empty_item(self):
        c = cat()
        set_prop(req1(c), "threats", "G 0.1, ")
        self.assert_error(c, contains="empty item")

    def test_duplicate_item(self):
        c = cat()
        set_prop(req1(c), "threats", "G 0.1,G  0.1")
        self.assert_error(c, contains="same norm")

    def test_comma_in_lookup_cell(self):
        csvs = base_csvs()
        csvs["tags.csv"] = 'Tag,Bedeutung\nZero Trust,x\n"a,b",y\n'
        self.assert_error(csvs=csvs, contains="comma")

    def test_two_matching_rows(self):
        csvs = base_csvs()
        csvs["documentation_guidelines.csv"] = "Begriff,Definition\nRichtlinie,a\nRichtlinie ,b\n"
        self.assert_error(csvs=csvs, contains="same norm")

    def test_mn_in_lookup_cell(self):
        csvs = base_csvs()
        csvs["tags.csv"] = "Tag,Bedeutung\nZero Trust,x\nGrün,y\n"
        self.assert_error(csvs=csvs, contains="non-spacing")

    def test_handlungswort_unknown(self):
        c = cat()
        stmt(req1(c))["props"][1]["value"] = "tanzen"
        entries, _, _ = self.run_state(c)
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertNotIn("handlungswort", r)
        self.assertEqual(r["widersprueche"], ["unbekannt:handlungswort:" + sha("tanzen")])

    def test_threat_uuid_checked(self):
        csvs = base_csvs()
        csvs["basethreats.csv"] = "ID,uuid\nG 0.1,nope\n"
        self.assert_error(csvs=csvs, contains="UUID")


class LinkTest(StateTestCase):
    def test_sorted_once(self):
        c = cat()
        req1(c)["links"] = [{"href": "#P.2", "rel": "related"}, {"href": "#P.1", "rel": "related"},
                            {"href": "#P.2", "rel": "related"}]
        entries, _, _ = self.run_state(c)
        self.assertEqual(self.entry(entries, "anforderung", uuid=U_R1)["verwandt"], sorted([U_R2, U_G1]))

    def test_bad_rel(self):
        c = cat()
        req1(c)["links"].append({"href": "#P.2", "rel": "reference"})
        self.assert_error(c, contains="rel")

    def test_unknown_href(self):
        c = cat()
        req1(c)["links"].append({"href": "#P.9", "rel": "related"})
        self.assert_error(c, contains="names no element")
        c = cat()
        req1(c)["links"].append({"href": "P.2", "rel": "related"})
        self.assert_error(c, contains="names no element")


class BindingTest(StateTestCase):
    def test_label_placeholder_without_parameter(self):
        c = cat()
        stmt(req1(c))["props"][2]["value"] = "nach {{einem Unbekannten}} und {{ einer Frist }}"
        entries, _, _ = self.run_state(c)
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertEqual(r["bindung"]["ergebnis"], [-1, 1])
        self.assertEqual(r["widersprueche"], ["platzhalter-ohne-parameter:ergebnis"])
        self.assertEqual(r["texte"]["ergebnis"], sha("nach {{param}} und {{param}}"))

    def test_ambiguous_label(self):
        c = cat()
        req1(c)["params"][1]["label"] = "einem  Standard"
        self.assert_error(c, contains="more than one parameter")

    def test_insert_unknown_param(self):
        c = cat()
        stmt(req1(c))["prose"] = "{{ insert: param, p.9 }}"
        self.assert_error(c, contains="names no parameter")

    def test_placeholder_in_title(self):
        c = cat()
        req1(c)["title"] = "Titel {{ insert: param, p.1.1-prm2 }}"
        entries, _, _ = self.run_state(c)
        self.assertEqual(self.entry(entries, "anforderung", uuid=U_R1)["bindung"]["titel"], [1])


class StatementTest(StateTestCase):
    def test_items(self):
        c = cat()
        s = stmt(req1(c))
        s["prose"] = "Es gilt:"
        s["parts"] = [{"name": "item", "prose": "a {{ insert: param, p.1.1-prm2 }}",
                       "parts": [{"name": "item", "prose": "a1"}]},
                      {"name": "other", "parts": [{"name": "item", "prose": "b"}]}]
        entries, _, _ = self.run_state(c)
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertEqual(r["texte"]["anforderung"], sha("Es gilt: a {{param}} a1 b"))
        self.assertEqual(r["bindung"]["anforderung"], [1])
        self.assertEqual(r["ersatz"], sha("es gilt: a {{einer frist}} a1 b"))

    def test_item_without_prose(self):
        c = cat()
        stmt(req1(c))["parts"] = [{"name": "item"}]
        self.assert_error(c, contains="item")

    def test_statement_without_prose(self):
        c = cat()
        del stmt(req1(c))["prose"]
        entries, _, _ = self.run_state(c)
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertNotIn("anforderung", r["texte"])
        self.assertNotIn("anforderung", r["bindung"])
        self.assertEqual(r["ersatz"], sha(""))

    def test_statement_missing(self):
        c = cat()
        req1(c)["parts"] = [p for p in req1(c)["parts"] if p["name"] != "statement"]
        self.assert_error(c, contains="statement")


class SubstituteKeyTest(StateTestCase):
    def ersatz(self, prose, label="einem Standard"):
        c = cat()
        stmt(req1(c))["prose"] = prose
        req1(c)["params"][0]["label"] = label
        entries, _, _ = self.run_state(c, sub=sha(prose + label)[:8])
        return self.entry(entries, "anforderung", uuid=U_R1)["ersatz"]

    def test_case_and_space_insensitive(self):
        a = self.ersatz("Die  Institution MUSS {{ insert: param, p.1.1-prm1 }}.")
        b = self.ersatz("die institution\nmuss {{insert: param, p.1.1-prm1}}.")
        self.assertEqual(a, b)

    def test_label_form_equals_insert_form(self):
        a = self.ersatz("X {{ insert: param, p.1.1-prm1 }}.")
        b = self.ersatz("X {{ einem Standard }}.")
        self.assertEqual(a, b)

    def test_depends_on_label(self):
        a = self.ersatz("X {{ insert: param, p.1.1-prm1 }}.")
        b = self.ersatz("X {{ insert: param, p.1.1-prm1 }}.", label="einer Norm")
        self.assertNotEqual(a, b)

    def test_simple_lowercase(self):
        self.assertEqual(self.ersatz("İSTANBUL ΟΔΟΣ"), sha("istanbul οδοσ"))


class ContradictionTest(StateTestCase):
    def test_practice_prop_differs(self):
        c = cat()
        stmt(req1(c))["props"][6]["value"] = "Andere Praktik"
        entries, _, _ = self.run_state(c)
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertEqual(r["praktik_prop"], sha("Andere Praktik"))
        self.assertEqual(r["widersprueche"], ["praktik-prop-ungleich-baum"])

    def test_practice_prop_white_space_only(self):
        c = cat()
        stmt(req1(c))["props"][6]["value"] = " Praktik Eins"
        entries, _, _ = self.run_state(c)
        self.assertEqual(self.entry(entries, "anforderung", uuid=U_R1)["widersprueche"], [])


class ZielobjektTest(StateTestCase):
    def test_duplicate_uuid(self):
        csvs = base_csvs()
        csvs["target_object_categories.csv"] = (
            "Zielobjekt,UUID,ChildOfUUID,Typ,Kategorie\nServer,%s,,,\nClient,%s,,,\n" % (U_Z1, U_Z1)
        )
        self.assert_error(csvs=csvs, contains="two rows")

    def test_bad_parent(self):
        csvs = base_csvs()
        csvs["target_object_categories.csv"] = (
            "Zielobjekt,UUID,ChildOfUUID,Typ,Kategorie\nServer,%s,x,,\n" % U_Z1
        )
        self.assert_error(csvs=csvs, contains="ChildOfUUID")

    def test_bad_uuid(self):
        csvs = base_csvs()
        csvs["target_object_categories.csv"] = (
            "Zielobjekt,UUID,ChildOfUUID,Typ,Kategorie\nServer,%s,,,\n" % U_Z2.upper()
        )
        self.assert_error(csvs=csvs, contains="UUID")


class DifferentialRulesTest(StateTestCase):
    """Rules added after the differential test (spec commit 4eb71fe)."""

    def test_unread_prop_value_must_be_string(self):
        for place in ("element", "part", "parameter"):
            c = cat()
            r = req1(c)
            target = {"element": r, "part": stmt(r), "parameter": r["params"][0]}[place]
            target["props"].append({"name": "foo", "value": 1})
            self.assert_error(c, contains="not a string")
            c = cat()
            target = {"element": req1(c), "part": stmt(req1(c)), "parameter": req1(c)["params"][0]}[place]
            target["props"].append({"name": "foo", "value": "1"})
            self.run_state(c, sub="ok-" + place)
        c = cat()
        req1(c)["props"].append({"name": "foo"})
        self.assert_error(c, contains="value")

    def test_no_practice(self):
        c = cat()
        c["catalog"]["groups"] = []
        self.assert_error(c, contains="no practice")
        c = cat()
        del c["catalog"]["groups"]
        self.assert_error(c, contains="no practice")

    def test_equal_norm_in_unused_lookup_rows(self):
        csvs = base_csvs()
        csvs["tags.csv"] = "Tag,Bedeutung\nZero Trust,x\nA b,y\nA  b,z\n"
        self.assert_error(csvs=csvs, contains="same norm")
        csvs = base_csvs()
        csvs["action_words.csv"] = "Infinitiv,UUID\nregeln,%s\nx,%s\n x ,%s\n" % (U_A1, U_Z1, U_Z2)
        self.assert_error(csvs=csvs, contains="same norm")
        csvs["action_words.csv"] = "Infinitiv,UUID\nregeln,%s\nx,%s\ny,%s\n" % (U_A1, U_Z1, U_Z2)
        self.run_state(csvs=csvs)

    def test_bad_uuid_in_unused_rows(self):
        for fname, text in (
            ("basethreats.csv", "ID,uuid\nG 0.1,%s\nG 0.2,nope\n" % U_T1),
            ("action_words.csv", "Infinitiv,UUID\nregeln,%s\nx,%s\n" % (U_A1, U_A1.upper().replace("C", "X"))),
        ):
            csvs = base_csvs()
            csvs[fname] = text
            self.assert_error(csvs=csvs, contains="UUID")

    def test_duplicate_uuid_in_unused_rows(self):
        for fname, text in (
            ("basethreats.csv", "ID,uuid\nG 0.1,%s\nG 0.2,%s\n" % (U_T1, U_T1)),
            ("action_words.csv", "Infinitiv,UUID\nregeln,%s\nx,%s\ny,%s\n" % (U_A1, U_Z1, U_Z1)),
        ):
            csvs = base_csvs()
            csvs[fname] = text
            self.assert_error(csvs=csvs, contains="two rows")

    def test_child_of_uuid_may_repeat(self):
        csvs = base_csvs()
        csvs["target_object_categories.csv"] = (
            "Zielobjekt,UUID,ChildOfUUID,Typ,Kategorie\nServer,%s,%s,,\nClient,%s,%s,,\nIT-Systeme,%s,,,\n"
            % (U_Z1, U_Z2, U_T1, U_Z2, U_Z2)
        )
        entries, _, _ = self.run_state(csvs=csvs)
        self.assertEqual(sum(1 for e in entries if e.get("eltern") == U_Z2 and e["art"] == "zielobjekt"), 2)

    def test_nummerierung_checked_in_every_row(self):
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,T,1\nQ,T,01\n"
        self.assert_error(csvs=csvs, contains="Nummerierung")
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,T,1\nQ,T,\n"
        self.run_state(csvs=csvs)

    def test_parameter_label_with_braces(self):
        c = cat()
        req1(c)["params"][1]["label"] = "einer {{Frist}}"
        self.assert_error(c, contains="label contains")
        c = cat()
        req1(c)["params"][1]["label"] = "einer {{ insert: param, p.1.1-prm1 }}"
        self.assert_error(c, contains="label contains")
        c = cat()
        req1(c)["params"][1]["label"] = "einer {Frist} }}"
        stmt(req1(c))["props"][3]["value"] = "binnen"
        self.run_state(c)

    def test_empty_action_word_is_contradiction(self):
        c = cat()
        stmt(req1(c))["props"][1]["value"] = ""
        entries, _, _ = self.run_state(c)
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertNotIn("handlungswort", r)
        self.assertEqual(r["widersprueche"], ["unbekannt:handlungswort:" + sha("")])
        c = cat()
        stmt(req1(c))["props"][1]["value"] = "  \n"
        entries, _, _ = self.run_state(c, sub="ws")
        r = self.entry(entries, "anforderung", uuid=U_R1)
        self.assertEqual(r["widersprueche"], ["unbekannt:handlungswort:" + sha("")])


class SecondDifferentialRulesTest(StateTestCase):
    """Rules added after the second differential test."""

    def test_kuerzel_equal_norm(self):
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,T,1\nGC,T,2\nGC ,T,3\n"
        self.assert_error(csvs=csvs, contains="same norm")
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,T,1\nGC,T,2\nGD,T,3\n"
        self.run_state(csvs=csvs)

    def test_kuerzel_empty_after_norm(self):
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Schwerpunkt,Nummerierung\nP,T,1\n ,T,2\n"
        self.assert_error(csvs=csvs, contains="empty after norm")

    def test_metadata_prop_value_must_be_string(self):
        c = cat()
        c["catalog"]["metadata"]["props"] = [{"name": "x", "value": 1}]
        self.assert_error(c, contains="not a string")
        c = cat()
        c["catalog"]["back-matter"] = {"resources": [{"props": [{"name": "x"}]}]}
        self.assert_error(c, contains="value")
        c = cat()
        c["catalog"]["metadata"]["props"] = [{"name": "x", "value": "1"}]
        self.run_state(c)

    def test_empty_lookup_cell(self):
        for fname, text in (
            ("action_words.csv", "Infinitiv,UUID\nregeln,%s\n,%s\n" % (U_A1, U_Z1)),
            ("action_words.csv", "Infinitiv,UUID\nregeln,%s\n　,%s\n" % (U_A1, U_Z1)),
            ("tags.csv", "Tag,Bedeutung\nZero Trust,x\n,y\n"),
        ):
            csvs = base_csvs()
            csvs[fname] = text
            self.assert_error(csvs=csvs, contains="empty after norm")
        csvs = base_csvs()
        csvs["tags.csv"] = "Tag,Bedeutung\nZero Trust,\n"
        self.run_state(csvs=csvs)


if __name__ == "__main__":
    unittest.main()
