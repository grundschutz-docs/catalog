# Fact book v1 (`faktenbuch.jsonl`)

Status: **draft**. The decisions behind it are in [ADR 0002](../adr/0002-faktenbuch-v1.md). The values become binding
when two independent implementations produce byte-identical fact books for every BSI state; until then this text may
change.

Key words: MUST, MUST NOT and MAY are used as in RFC 2119. Field names are German where they are names in the
catalogue (`praktik`, `pflichtgrad`); everything else is English.

## 1. Input

A **state** is one commit of [`BSI-Bund/Stand-der-Technik-Bibliothek`](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek).
An implementation reads, from that commit only:

- the catalogue `control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json`;
- the namespace files in `documentation/namespaces/`: `practices.csv`, `target_object_categories.csv`,
  `basethreats.csv`, `tags.csv`, `documentation_guidelines.csv`, `action_words.csv`.

A state MUST have passed the form guard (`cmd/formguard check`) before it is read. An implementation MUST NOT read a
state the guard stopped.

### 1.1 Reading JSON

The catalogue MUST be rejected if it is not valid UTF-8, contains an unpaired surrogate escape, a duplicate object key,
data after the top-level value, nesting deeper than 256, or more than 64 MiB.

### 1.2 Reading CSV

CSV files are RFC 4180 with `,` as delimiter and `"` as quote, UTF-8, first row is the header. Columns MUST be found
by their header name, never by position (a column was inserted in the middle of `target_object_categories.csv` on
2026-10-23). Every row MUST have as many fields as the header. A missing column the spec names below is an error.

### 1.3 Elements and their form

The catalogue is a tree: `catalog.groups[]` are **practices**; `groups[]` of a practice are **groups**; `controls[]`
of a practice or group are **requirements**; `controls[]` of a requirement are **sub-requirements** (to any depth).

Every element has one of two forms, decided **per element** by its `id`:

| Form | Condition | Readable identifier (`kennung`) |
|---|---|---|
| `uuid` | `id` matches `_` followed by a lowercase UUID | the `value` of the prop `label` |
| `kennung` | anything else | the `id` |

In both forms the element's UUID is the `value` of the prop `alt-identifier`. In the `uuid` form it MUST equal the
`id` without the leading `_`; if not, the element gets the contradiction `id-ungleich-alt-identifier`.

Source: `documentation/datamodel/OSCAL-Felder-BSI.md`, rows `id`, `label`, `alt-identifier`. The old form is the
"Bestand" the same document mentions; measured over all states up to `6d4a2b8`.

## 2. Output

`faktenbuch.jsonl`: one **entry** per line, each a JSON object. The file ends with a newline.

### 2.1 Canonical JSON

Each line MUST be written exactly like this:

- object keys sorted by their UTF-8 bytes, no whitespace anywhere;
- strings in ASCII: every code point outside U+0020..U+007E, and `"` and `\`, is written as `\uXXXX` with
  **lowercase** hex (code points above U+FFFF as a surrogate pair); no other escapes (`\n`, `\/` …) are used;
- numbers are non-negative integers in decimal without leading zeros; there are no fractions;
- `true`, `false` and `null` are not used;
- an **absent** field is left out. An empty list is written as `[]` only where this text says the field is always
  present.

### 2.2 Order

Entries are sorted by `art`, then by the key of their kind (section 3; for `gruppe` first `praktik`, then `uuid`),
comparing UTF-8 bytes. `art` values sort as
`anforderung` < `gruppe` < `praktik` < `zielobjekt`.

### 2.3 Hashes

`sha256(x)` is the lowercase hex SHA-256 of the UTF-8 bytes of `x`. A **name** (a title, a label, a tag, a document
or target object name) is always written as `sha256(norm(name))` (section 4.3).

## 3. Kinds of entries

### 3.1 `praktik`

| Field | Value | Source |
|---|---|---|
| `art` | `"praktik"` | |
| `uuid` | UUID (section 1.3) | **key** |
| `kennung` | section 1.3 | |
| `titel` | `sha256(norm(title))` | |
| `beschreibung` | `sha256(norm(text))`: form `uuid`: `prose` of the part named `overview`; form `kennung`: the `remarks` of the prop `label`. Absent if there is none. | measured |
| `sort_id` | `value` of the prop `sort-id`, as a string. Absent if there is none. | `OSCAL-Felder-BSI.md`, row `sort-id` |
| `schwerpunkt` | column `Schwerpunkt` of the row in `practices.csv` whose `Kürzel` equals `kennung` | `practices.csv` |
| `nummerierung` | column `Nummerierung` of that row, as an integer | `practices.csv` |
| `widersprueche` | always present, section 5 | |

### 3.2 `gruppe`

| Field | Value | Source |
|---|---|---|
| `art` | `"gruppe"` | |
| `praktik` | UUID of the practice it belongs to | **key**, part 1 |
| `uuid` | UUID (section 1.3) | **key**, part 2 |
| `kennung` | section 1.3 | |
| `titel` | `sha256(norm(title))` | |
| `widersprueche` | always present | |

The key is the pair because group UUIDs were shared between practices before `91e640d` (140 groups, 120 UUIDs).

### 3.3 `anforderung`

Requirements and sub-requirements alike.

| Field | Value | Source |
|---|---|---|
| `art` | `"anforderung"` | |
| `uuid` | UUID (section 1.3) | **key** |
| `kennung` | section 1.3 | |
| `form` | `"uuid"` or `"kennung"` (section 1.3) | |
| `praktik` | UUID of the practice the element is below | the tree, never the prefix of `kennung` |
| `gruppe` | UUID of the group the element is below. Absent if it is directly below a practice. | |
| `eltern` | UUID of the requirement it is directly below. Absent for a requirement directly below a practice or group. | |
| `pflichtgrad` | `value` of the prop `modal_verb` of the part `statement` | |
| `stufe` | `value` of the prop `sec_level` | |
| `aufwand` | `value` of the prop `effort_level` | |
| `schutzziele` | object with the `value` of the props `confidentiality`, `integrity`, `availability`, `authenticity` under the keys `vertraulichkeit`, `integritaet`, `verfuegbarkeit`, `authentizitaet`; a missing prop is left out | |
| `handlungswort` | UUID from `action_words.csv` (column `UUID`) of the row whose `Infinitiv` equals the prop `action_word` of the part `statement` | |
| `zielobjekte` | list (section 4.1) of the prop `target_object_categories` of the part `statement`, each mapped to the column `UUID` of `target_object_categories.csv` via `Zielobjekt` | |
| `gefaehrdungen` | list (section 4.1) of the prop `threats`, each mapped to the column `uuid` of `basethreats.csv` via `ID` | |
| `tags` | list (section 4.1) of the prop `tags`, each as `sha256(norm(name))`, looked up in column `Tag` of `tags.csv` | |
| `dokumente` | list (section 4.1) of the prop `documentation` of the part `statement`, each as `sha256(norm(name))`, looked up in column `Begriff` of `documentation_guidelines.csv` | |
| `voraussetzungen` | sorted list of the UUIDs of the elements that the links with `rel` `required` point to | |
| `verwandt` | sorted list of the UUIDs of the elements that the links with `rel` `related` point to | |
| `parameter` | always present; list in the order of `params`, each an object: `alt` (the prop `alt-identifier` of the parameter, absent if none), `label` (`sha256(norm(label))`) | |
| `texte` | object, see below | |
| `bindung` | object, see below | |
| `ersatz` | `sha256` of the substitute key, section 4.4 | |
| `praktik_prop` | `sha256(norm(value))` of the prop `practice` of the part `statement`; absent if there is none | kept raw on purpose (ADR 0002, 9) |
| `widersprueche` | always present | |

Absent props are left out (`pflichtgrad`, `stufe`, `aufwand`, `handlungswort`, the lists). A list that comes from a
present prop is always written, sorted by bytes.

A link `href` is `#` followed by the `id` of an element (any form). It is resolved to that element's UUID.

**`texte`** has one key per text field that is present, each `sha256(norm(text))`:

| Key | Text |
|---|---|
| `titel` | `title` |
| `anforderung` | the statement text, section 4.3 |
| `erlaeuterung` | `prose` of the part `guidance` |
| `ergebnis` | `value` of the prop `result` of the part `statement` |
| `ergebnis_zusatz` | `value` of the prop `result_specification` of the part `statement` |

**`bindung`** has one key per entry of `texte` that contains at least one placeholder (section 4.2): the list of the
0-based positions in `parameter` that the placeholders name, in order of appearance. A placeholder that names no
parameter is written as `-1`.

### 3.4 `zielobjekt`

One entry per row of `target_object_categories.csv`.

| Field | Value |
|---|---|
| `art` | `"zielobjekt"` |
| `uuid` | column `UUID`, **key** |
| `name` | `sha256(norm(Zielobjekt))` |
| `eltern` | column `ChildOfUUID`; absent if empty |
| `typ` | column `Typ`; absent if empty |
| `kategorie` | column `Kategorie`, as it is (`-` included); absent if empty |
| `widersprueche` | always present |

## 4. Rules

### 4.1 Lists in one prop

The props `target_object_categories`, `threats`, `tags` and `documentation` hold a list in one value. It is split at
every `,`; each item is trimmed of white space (section 4.3). Empty items are an error. A duplicate item is an error.
None of the names in the namespace files contains a comma (measured).

An item is **looked up** by comparing `norm(item)` with `norm(cell)` of the named column. An item that matches no row
is left out of the list and recorded as the contradiction `unbekannt:<feld>:<sha256(norm(item))>`. The same holds for
`handlungswort`.

### 4.2 Placeholders

There are two syntaxes:

- **insert**: `{{`, optional white space, `insert:`, optional white space, `param,`, optional white space, the `id` of
  a parameter, optional white space, `}}`. The id names a parameter of the same element.
- **label**: `{{`, any text without `}`, `}}`, where the text does not start with optional white space and `insert:`.
  The text is the label of a parameter. It names the parameter whose `norm(label)` equals `norm(text)`; if none does,
  the placeholder names no parameter.

In `norm`, every placeholder of either syntax is replaced by the 9 characters `{{param}}`.

### 4.3 `norm(text)` and the statement text

`norm(text)`:

1. Replace every placeholder (section 4.2) by `{{param}}`.
2. Replace every maximal run of white space by one U+0020 and remove white space at both ends. White space is every
   code point with the Unicode property `White_Space`.

There is no Unicode normalisation. Texts MUST be NFC already; the form guard stops a state whose texts contain
combining marks (ADR 0002, 7).

The **statement text** is the `prose` of the part `statement`, followed, for every part named `item` inside it (depth
first, in document order), by one U+0020 and that part's `prose`.

### 4.4 Substitute key (`ersatz`)

From the BSI's own rule for equal requirements (`OSCAL-Felder-BSI.md`, section on copies):

1. Take the statement text (section 4.3).
2. Replace every placeholder by `{{`, the `label` of the parameter it names, `}}`. A label-syntax placeholder keeps
   its own text. An insert placeholder that names no parameter keeps the id.
3. Map every code point to its simple lowercase mapping (UnicodeData.txt, field 13; Go `unicode.ToLower`).
   Special casing is not used.
4. Collapse white space as in section 4.3, step 2.

`ersatz` is the `sha256` of the result.

## 5. Contradictions (`widersprueche`)

A sorted list of codes, each ASCII. A contradiction is a fact; it never stops reading.

| Code | Meaning |
|---|---|
| `id-ungleich-alt-identifier` | form `uuid`, but `id` is not `_` + `alt-identifier` |
| `form-gemischt:parameter` | a requirement of form `uuid` has a parameter whose `id` is not of form `uuid` |
| `praktik-nicht-in-csv` | no row of `practices.csv` has this `kennung` |
| `sort-id-ungleich-nummerierung` | `sort_id` is present and differs from `nummerierung` |
| `praktik-prop-ungleich-baum` | `praktik_prop` is present and differs from `sha256(norm(title))` of the practice the requirement is below |
| `platzhalter-ohne-parameter:<feld>` | a placeholder in text field `<feld>` names no parameter |
| `unbekannt:<feld>:<sha256(item)>` | an item of a list in field `<feld>`, or the `handlungswort`, is not in its namespace file |

## 6. Content fingerprint `fb1`

1. For every entry, the **leaf** is the canonical JSON (section 2.1) of the entry reduced to the fields listed for its
   kind below. Fields added to the fact book later do not change a leaf of `fb1`.
2. The leaves are taken in the order of section 2.2.
3. `fb1` is the Merkle tree hash of RFC 6962, section 2.1, over the leaves (leaf hash `SHA-256(0x00 || leaf)`, node
   hash `SHA-256(0x01 || left || right)`), written as `fb1:` followed by lowercase hex.

| Kind | Fields in the leaf of `fb1` |
|---|---|
| `praktik` | `art`, `uuid`, `kennung`, `titel`, `beschreibung`, `schwerpunkt`, `nummerierung` |
| `gruppe` | `art`, `praktik`, `uuid`, `kennung`, `titel` |
| `anforderung` | `art`, `uuid`, `kennung`, `praktik`, `gruppe`, `eltern`, `pflichtgrad`, `stufe`, `aufwand`, `zielobjekte`, `voraussetzungen`, `parameter`, `texte`, `bindung` |
| `zielobjekt` | `art`, `uuid`, `name`, `eltern` |

## 7. Invariances

An implementation MUST produce:

| Change to the input | Expected fact book |
|---|---|
| keys of the JSON reordered, white space between tokens changed | byte-identical |
| a requirement renumbered (its `label`, and in form `kennung` its `id` and the links to it) | only `kennung` of that entry changes |
| the `label` of a parameter changed (and the label-syntax placeholders with it) | only `parameter[].label` and `ersatz` of that entry change; `texte` and `bindung` stay the same |

## 8. Test vectors

`tests/vectors/` will hold, per BSI state, the fact book and its `fb1`. They are added when two independent
implementations agree on them; until then this section is empty.
