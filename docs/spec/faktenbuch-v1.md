# Fact book v1 (`faktenbuch.jsonl`)

Status: **version 1, binding since 2026-12-19.** The decisions behind it are in [ADR 0002](../adr/0002-faktenbuch-v1.md).
Two independent implementations (Go and Python, each written from this text alone) produce byte-identical fact books
for every BSI state and agree on 48 edge cases with their expected verdicts; the test vectors are in section 8.

A change that alters any output byte for any input needs a new version of this text. A clarification that changes no
output is allowed in place and must keep both implementations and the test vectors passing.

Key words: MUST, MUST NOT and MAY are used as in RFC 2119. Character properties (general category, `White_Space`,
simple lowercase mapping) are those of **Unicode 17.0.0**; an implementation MUST use tables of that version (Go 1.27
and Python 3.15 ship them; older Python versions do not). Field names are German where they are names in the
catalog (`praktik`, `pflichtgrad`); everything else is English.

An **error** means: the state is rejected, the implementation writes no fact book for it and exits with a failure.
A **contradiction** (section 5) is a fact about the BSI data; it is written to the fact book and never stops reading.
Where this text does not say which of the two applies, it is an error.

## 1. Input

The **inputs** are, in [`BSI-Bund/Stand-der-Technik-Bibliothek`](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek):

- the catalog `control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json`;
- the namespace files in `documentation/namespaces/`: `practices.csv`, `target_object_categories.csv`,
  `basethreats.csv`, `tags.csv`, `documentation_guidelines.csv`, `action_words.csv`.

A **state** is a commit that changes at least one input, read with all inputs as they are at that commit. A catalog
commit can come before the namespace files that fit it (on 2026-12-18, `91e640d` added the practices RRM and RBT to
the catalog, `6f7bfa3` added them to `practices.csv`); both are states.

An implementation MUST NOT rely on any other tool having checked the input. Everything this text relies on, it
checks itself.

### 1.1 Reading JSON

The catalog is an error if it is not valid UTF-8, contains an unpaired surrogate escape, a duplicate object key,
data after the top-level value, more than 256 nested objects and arrays (the top-level object counts as 1), or more
than 64 MiB. A byte order mark before the top-level value is an error. Inputs MUST be regular files; a symbolic link
or any other kind of file is an error (only the file itself is checked, not the directories on its path).

### 1.2 Reading CSV

CSV files are RFC 4180 with `,` as delimiter and `"` as quote, UTF-8 without byte order mark, at most 16 MiB, first
row is the header. A field may hold any character except the delimiter, the quote and line ends outside quotes (the
ASCII restriction of RFC 4180 does not apply). A row ends with LF or
CRLF (the BSI files use LF). An empty line is a row with one empty field and therefore fails the field count. Columns MUST be found
by their header name, never by position (the column `Beispiel` was inserted in the middle of
`target_object_categories.csv` on 2026-10-01). Every row MUST have as many fields as the header. A missing column
named below, a duplicate header name, or a file that is not valid UTF-8 is an error.

### 1.3 Elements and their form

The catalog is a tree: `catalog.groups[]` are **practices**; `groups[]` of a practice are **groups**; `controls[]`
of a practice or group are **requirements**; `controls[]` of a requirement are **sub-requirements** (to any depth).
Any other placement of `groups` or `controls` is an error. A catalog with no practice is an error: an empty fact
book would look like a valid state.

Every practice, group and requirement has one of two forms, decided **per element** by its `id`:

| Form | Condition | Readable identifier (`kennung`) |
|---|---|---|
| `uuid` | the whole `id` matches `_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}` | the `value` of the prop `label` |
| `kennung` | any other `id` | the `id` |

In both forms the element's UUID is the `value` of the prop `alt-identifier`. In the `uuid` form this value MUST
equal the `id` without the leading `_`; if not, the element gets the contradiction `id-ungleich-alt-identifier`.

A **UUID** is 36 characters matching `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`, lowercase. Every
value this text reads as a UUID (the prop `alt-identifier` of an element or parameter, the CSV columns `UUID`, `uuid`
and `ChildOfUUID` where section 3 reads them) MUST match it, else error (except an empty `ChildOfUUID`, which means no
parent). Measured: every such value in every state matches.

Errors: an element without `id`; an element without `alt-identifier`; form `uuid` without the prop `label`; two
elements with the same `id`; two entries of the same kind with the same key (section 3); a prop name that occurs more
than once on one element, part or parameter, or a part name that occurs more than once on one element (measured:
never in any state up to `6d4a2b8`); a parameter without `id` or without `label`; two parameters of one element with
the same `id`; a parameter `label` that contains `{{`; a prop whose `value` is not a string, whether this text reads
the prop or not, anywhere in the document (metadata included). These rules for parameters hold for the parameters of
every element, practices and groups included. A `groups` or `controls` key in any other place is an error even if its list is empty.

Source: `documentation/datamodel/OSCAL-Felder-BSI.md`, rows `id`, `label`, `alt-identifier`. The old form is the
"Bestand" the same document mentions. Measured: every element of every state up to `6d4a2b8` has one of the two
forms, all states before `91e640d` use `kennung`, `91e640d` uses `uuid` for all elements.

## 2. Output

`faktenbuch.jsonl`: one **entry** per line, each a JSON object followed by one U+000A. Nothing else is in the file.

### 2.1 Canonical JSON

Each line MUST be written exactly like this:

- no white space between tokens;
- object keys sorted by their UTF-8 bytes;
- strings in ASCII: every code point outside U+0020..U+007E, and `"` and `\`, is written as `\u` followed by four
  **lowercase** hex digits (code points above U+FFFF as a surrogate pair); no other escapes (`\n`, `\/` …) are used;
- numbers are integers in decimal without leading zeros; the only negative number is `-1` (section 3.3, `bindung`);
- `true`, `false` and `null` are not used;
- lists keep the order this text gives for them.

Fields are either **always present** (written as `[]` or `{}` when empty) or **optional** (left out when there is no
value). Each table below says which.

### 2.2 Order

Entries are sorted by `art`, then by the key of their kind (for `gruppe` first `praktik`, then `uuid`), comparing UTF-8
bytes. `art` values sort as `anforderung` < `gruppe` < `praktik` < `zielobjekt`.

### 2.3 Hashes and names

`sha256(x)` is the lowercase hex SHA-256 of the UTF-8 bytes of `x`. A **name** (a title, a label, a tag, a document or
target object name, a description) is always written as `sha256(norm(name))` (section 4.3).

## 3. Kinds of entries

Every entry has the fields `art` (always), `form` (always, except `zielobjekt`) and `widersprueche` (always; sorted,
without duplicates).

### 3.1 `praktik`

| Field | Value | Presence |
|---|---|---|
| `uuid` | UUID (section 1.3), **key** | always |
| `kennung` | section 1.3 | always |
| `titel` | name: `title` | always |
| `beschreibung` | name: form `uuid`: `prose` of the part named `overview`; form `kennung`: the `remarks` of the prop `label` | optional |
| `sort_id` | `value` of the prop `sort-id`, as a string | optional |
| `schwerpunkt` | column `Schwerpunkt` of the row of `practices.csv` whose `Kürzel` is byte-equal to `kennung` | optional: absent if there is no such row or the cell is empty |
| `nummerierung` | column `Nummerierung` of that row, as an integer. It MUST be decimal digits without leading zeros, else error. | optional: absent if there is no such row or this cell is empty |

Two rows of `practices.csv` with the same `Kürzel` are an error.

### 3.2 `gruppe`

| Field | Value | Presence |
|---|---|---|
| `praktik` | UUID of the practice it belongs to, **key** part 1 | always |
| `uuid` | UUID (section 1.3), **key** part 2 | always |
| `kennung` | section 1.3 | always |
| `titel` | name: `title` | always |

The key is the pair because group UUIDs were shared between practices before `91e640d` (140 groups, 120 UUIDs).

### 3.3 `anforderung`

Requirements and sub-requirements alike.

| Field | Value | Presence |
|---|---|---|
| `uuid` | UUID (section 1.3), **key** | always |
| `kennung` | section 1.3 | always |
| `praktik` | UUID of the practice the element is below (the tree, never the prefix of `kennung`) | always |
| `gruppe` | UUID of the nearest group the element is below | optional: absent if no group is above it |
| `eltern` | UUID of the requirement it is directly below | optional: absent for a requirement directly below a practice or group |
| `pflichtgrad` | `value` of the prop `modal_verb` of the part `statement` | optional |
| `stufe` | `value` of the prop `sec_level` | optional |
| `aufwand` | `value` of the prop `effort_level` | optional |
| `schutzziele` | object with the `value` of the props `confidentiality`, `integrity`, `availability`, `authenticity` under the keys `vertraulichkeit`, `integritaet`, `verfuegbarkeit`, `authentizitaet`; a missing prop is left out | always (`{}` if none) |
| `handlungswort` | UUID from `action_words.csv` (column `UUID`), looked up (section 4.1) in column `Infinitiv` with the prop `action_word` of the part `statement` | optional |
| `zielobjekte` | list (section 4.1) of the prop `target_object_categories` of the part `statement`, looked up in column `Zielobjekt` of `target_object_categories.csv`, each written as the column `UUID` | present if the prop is |
| `gefaehrdungen` | list of the prop `threats`, looked up in column `ID` of `basethreats.csv`, each written as the column `uuid` | present if the prop is |
| `tags` | list of the prop `tags`, looked up in column `Tag` of `tags.csv`, each written as a name | present if the prop is |
| `dokumente` | list of the prop `documentation` of the part `statement`, looked up in column `Begriff` of `documentation_guidelines.csv`, each written as a name | present if the prop is |
| `voraussetzungen` | UUIDs of the elements the links with `rel` `required` point to, sorted, each once | always |
| `verwandt` | UUIDs of the elements the links with `rel` `related` point to, sorted, each once | always |
| `parameter` | in the order of `params`, each an object: `alt` (the prop `alt-identifier` of the parameter; optional), `label` (name) | always |
| `texte` | object, see below | always |
| `bindung` | object, see below | always (`{}` if no text has a placeholder) |
| `ersatz` | `sha256` of the substitute key (section 4.4) | always |
| `praktik_prop` | name: `value` of the prop `practice` of the part `statement` | optional |

The part `statement` MUST occur exactly once. A part `statement` without `prose` and without `item` parts gives no
`texte.anforderung`, and `ersatz` is computed from the empty text. A part `item` without `prose` is an error.

Links are read on requirements only; links of practices and groups are not read. A link `href` is `#` followed by
the `id` of an element (any form) and is written as that element's UUID. An `href`
that names no element, or a link with a `rel` other than `required` and `related`, is an error.

**`texte`** has one key per text field that is present, each a name:

| Key | Text |
|---|---|
| `titel` | `title` |
| `anforderung` | the statement text, section 4.3 |
| `erlaeuterung` | `prose` of the part `guidance` |
| `ergebnis` | `value` of the prop `result` of the part `statement` |
| `ergebnis_zusatz` | `value` of the prop `result_specification` of the part `statement` |

**`bindung`** has one key per key of `texte` whose text contains at least one placeholder (section 4.2): the list of
the 0-based positions in `parameter` that the placeholders name, in order of appearance. A placeholder that names no
parameter is written as `-1`.

### 3.4 `zielobjekt`

One entry per row of `target_object_categories.csv`; two rows with the same `UUID` are an error.

| Field | Value | Presence |
|---|---|---|
| `uuid` | column `UUID`, **key** | always |
| `name` | name: column `Zielobjekt` | always |
| `eltern` | column `ChildOfUUID` | optional: absent if empty |
| `typ` | column `Typ` | optional: absent if empty |
| `kategorie` | column `Kategorie`, as it is (`-` included) | optional: absent if empty |

## 4. Rules

### 4.1 Lists in one prop, and lookups

The props `target_object_categories`, `threats`, `tags` and `documentation` hold a list in one value. It is split at
every `,`, and each item is trimmed of white space (section 4.3). An empty item is an error. Two items with the same
`norm` are an error. A cell of a column used for the lookup of such a list (not `Infinitiv`) that contains a comma is
an error, because splitting could never match it (measured: no such cell in any state).

An item is **looked up** by comparing `norm(item)` with `norm(cell)` of the named column; more than one matching row is
an error. An `action_word` that is empty after `norm` (white space only included) matches no row, because no lookup cell may be
empty, and becomes a contradiction.

Every row of a namespace file is checked, whether a lookup hits it or not. In each column this text looks up in, no two
cells may have the same `norm`, and no cell may be empty after `norm`; `Kürzel` counts as such a column. Each column this text reads as a UUID MUST hold UUIDs (section 1.3), and in the columns
`UUID` and `uuid` that this text reads no UUID may occur twice (`ChildOfUUID` repeats by nature; the column `UUID` of
`practices.csv` is not read). The rule for `Nummerierung` (section 3.1) also applies to every row. Measured: no state
breaks these rules. An item that matches no row is left out and recorded as the contradiction
`unbekannt:<field>:<sha256(norm(item))>`, where `<field>` is the field name of section 3.3. The same holds for
`handlungswort`. The written list is sorted by bytes and written even if every item was left out.

### 4.2 Placeholders

A text is scanned from left to right. At every `{{` that is not part of a placeholder already found, exactly one of
these MUST match, starting at that `{{`, else it is an error:

- **insert**: the regular expression `\{\{\s*insert:\s*param,\s*([^}\s]+)\s*\}\}`. The captured id MUST name a
  parameter of the same element, else error.
- **label**: the regular expression `\{\{([^{}]*)\}\}` where the captured text, after removing leading white space,
  does not start with `insert:`. The text names the parameter whose `norm(label)` equals `norm(text)`. If none does,
  it names no parameter. If more than one does, it is an error.

`\s` means white space as defined in section 4.3. The scan continues after the end of the placeholder. An insert
placeholder in a text that does not belong to a requirement (a practice or group title, a CSV cell) is an error.

### 4.3 White space, `norm(text)` and the statement text

**White space** is exactly these code points (the Unicode property `White_Space`): U+0009..U+000D, U+0020, U+0085,
U+00A0, U+1680, U+2000..U+200A, U+2028, U+2029, U+202F, U+205F, U+3000.

`norm(text)`:

1. Replace every placeholder (section 4.2) by the 9 characters `{{param}}`.
2. Replace every maximal run of white space by one U+0020 and remove white space at both ends.

As a consequence, line breaks, no-break spaces (U+00A0, U+202F) and ordinary spaces are equal in a hash.

There is no Unicode normalisation. Every string that this text passes through `norm`, including CSV cells used for
a lookup, is an error if it contains a code point of the general category `Mn` (non-spacing mark): texts MUST be NFC,
and decomposed German text shows up as such marks (ADR 0002, 7).

The **statement text** is the `prose` of the part `statement`, followed, for every part named `item` inside it (depth
first, in document order), by one U+0020 and that part's `prose`. No state up to `6d4a2b8` has `item` parts; this
rule is untested against real data.

### 4.4 Substitute key (`ersatz`)

From the BSI's own rule for equal requirements (`OSCAL-Felder-BSI.md`, section on copies):

1. Take the statement text (section 4.3).
2. Replace every insert placeholder by `{{`, the `label` of the parameter it names, `}}`, and every label placeholder
   by `{{`, its text with white space removed at both ends, `}}`.
3. Map every code point on its own to its simple lowercase mapping (UnicodeData.txt, field 13). There is no special
   casing and no context: U+0130 becomes U+0069, U+03A3 always becomes U+03C3.
4. Collapse white space as in section 4.3, step 2.

`ersatz` is the `sha256` of the result.

## 5. Contradictions (`widersprueche`)

Each code is ASCII. `<field>` is a field name of section 3.3 or a key of `texte`.

| Code | On | Meaning |
|---|---|---|
| `id-ungleich-alt-identifier` | any | form `uuid`, but `id` is not `_` + `alt-identifier` |
| `form-gemischt:parameter` | `anforderung` | form `uuid`, but a parameter's `id` does not match the `uuid` form |
| `praktik-nicht-in-csv` | `praktik` | no row of `practices.csv` has this `kennung` |
| `sort-id-ungleich-nummerierung` | `praktik` | `sort_id` and `nummerierung` are both present and `sort_id` is not the decimal string of `nummerierung` |
| `sort-id-doppelt` | `praktik` | another practice has the same `sort_id` |
| `praktik-prop-ungleich-baum` | `anforderung` | `praktik_prop` is present and differs from `titel` of the practice the requirement is below (both are names, so they are compared after `norm`) |
| `platzhalter-ohne-parameter:<field>` | `anforderung` | a label placeholder in text `<field>` names no parameter |
| `unbekannt:<field>:<hash>` | `anforderung` | section 4.1 |

## 6. Content fingerprint `fb1`

1. For every entry, the **leaf** is the canonical JSON (section 2.1) of the entry reduced to the fields listed for its
   kind below, without the line end. Fields added to the fact book later do not change a leaf of `fb1`.
2. The leaves are taken in the order of section 2.2.
3. `fb1` is the Merkle tree hash of RFC 6962, section 2.1, over the leaves (leaf hash `SHA-256(0x00 || leaf)`, node
   hash `SHA-256(0x01 || left || right)`, for `n > 1` split at the largest power of two smaller than `n`), written as
   `fb1:` followed by lowercase hex.

| Kind | Fields in the leaf of `fb1` |
|---|---|
| `praktik` | `art`, `form`, `uuid`, `kennung`, `titel`, `beschreibung`, `schwerpunkt`, `nummerierung`, `widersprueche` |
| `gruppe` | `art`, `form`, `praktik`, `uuid`, `kennung`, `titel`, `widersprueche` |
| `anforderung` | `art`, `form`, `uuid`, `kennung`, `praktik`, `gruppe`, `eltern`, `pflichtgrad`, `stufe`, `aufwand`, `zielobjekte`, `voraussetzungen`, `parameter`, `texte`, `bindung`, `widersprueche` |
| `zielobjekt` | `art`, `uuid`, `name`, `eltern`, `widersprueche` |

## 7. Invariances

An implementation MUST produce:

| Change to the input | Expected fact book |
|---|---|
| keys of the JSON reordered, white space between tokens changed | byte-identical |
| a requirement renumbered (its `label`, and in form `kennung` its `id`, the ids of its parameters and the links and placeholders that use them) | only `kennung` of that entry changes |
| the `label` of a parameter changed, and the label placeholders that named it with it | only `parameter[].label` and `ersatz` of that entry change; `texte` and `bindung` stay the same |

The third holds as long as the new label differs, after `norm`, from every other label of the element and from every
label placeholder that named no parameter before.

## 8. Test vectors

`conformance/states/factbook-vectors` holds, for every released BSI state (`conformance/states/freigabe/`,
[freigabe-v1](freigabe-v1.md)), the commit, `fb1` and
the SHA-256 of the whole fact book. Two independent implementations (Go in `internal/factbook`, Python in
`python/factbook`) produce these values byte for byte; every pull request checks both against them. The fact books
themselves are not stored: they can be rebuilt from the BSI repository.

`scripts/differential.py` runs implementations on edge cases built from a real state, each with its expected verdict
(accept or reject), so that two implementations that are wrong in the same way are caught as well.
