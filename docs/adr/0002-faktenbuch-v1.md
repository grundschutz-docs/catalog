# 0002: Faktenbuch v1: was ein Fakt ist

Status: angenommen, 2026-12-19 (vorgeschlagen 2026-12-18)

## Kontext

Nach [ADR 0001](0001-zweck-und-grenzen.md) erzeugt dieses Repository je BSI-Stand ein Faktenbuch. Damit zwei
unabhängige Implementierungen dasselbe Faktenbuch erzeugen können, muss festgelegt sein, was ein Fakt ist, woran ein
Element erkannt wird und wie Texte verglichen werden.

Die Daten des BSI setzen dafür harte Bedingungen. Gemessen über alle 14 Stände der Katalogdatei
`Grundschutz++-resolved_catalog.json` (2026-07-27 bis 2026-12-18), Dokumentation in
`documentation/datamodel/OSCAL-Felder-BSI.md` (im Folgenden „Doku“):

- **Lesbare Kennungen sind keine Schlüssel.** Das BSI nummeriert um. Laut Doku werden die Labels von Untergruppen und
  Anforderungen nach ihrer Position nummeriert (`label-normalization`). Mit
  [`91e640d`](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek/commit/91e640d) wurde außerdem die `id` zu
  `_<uuid>`, die lesbare Kennung steht seitdem im Prop `label`. Bei Gruppen stand sie vorher in der `id` (`GC.12`),
  das `label` enthielt nur die Nummer (`12`).
- **UUIDs sind nicht überall Schlüssel.**
  - Die UUIDs der Anforderungen sind in jedem Stand eindeutig.
  - Bei Praktiken wurde keine UUID neu vergeben, aber die Menge änderte sich: Mit `91e640d` entfiel RISK, RRM und RBT
    kamen hinzu.
  - Gruppen hatten vor `91e640d` 140 Einträge, aber nur 120 UUIDs. Gleich benannte Gruppen in verschiedenen Praktiken
    teilten sich eine. Das Paar aus Praktik-UUID und Gruppen-UUID war in jedem Stand eindeutig. Mit `91e640d` bekamen
    19 Gruppen eine neue UUID, obwohl die Doku sagt, die Kennung bleibe „über alle Fassungen derselben Gruppe stabil“.
- **Parameter-IDs wandern mit.** Bei gleicher Position in der Anforderung änderte sich die ID in `93fbe83` bei 9
  Parametern (die alte ID enthielt die Kennung der Anforderung) und in `91e640d` bei 224 von 225. Das Prop
  `alt-identifier` der Parameter ist ab `0dd4442` stabil, vorher war es gleich der UUID der Anforderung.
- **Ein Stand kann Formen mischen.** In `91e640d` trägt ein Parameter noch eine ID der alten Form
  (`risk.1.1-prm1`). Vier Anforderungen hängen direkt an einer Praktik, ohne Gruppe.
- **Platzhalter haben zwei Formen.** Im Anforderungstext steht `{{ insert: param, <id> }}`. In den Props `result`
  und `result_specification` steht meist das Label selbst, zum Beispiel `nach {{einem anerkannten Standard}}`, seit
  `91e640d` vereinzelt auch die `insert`-Form. In 12 Ständen passte die Label-Form an ein bis zwei Stellen nicht zum
  Label des Parameters.
- **Die Daten widersprechen sich teilweise selbst.** Ein Beispiel: Das Prop `sort-id` der Praktiken ist doppelt
  vergeben (RBT und PERS haben beide `8`).
- **Das BSI definiert selbst, wann zwei Anforderungen gleich sind** (Doku, Abschnitt zu Kopien): Verglichen wird der
  `statement`-Part mit seinen `item`-Parts in ihrer Reihenfolge, ohne Groß- und Kleinschreibung, ohne überzähligen
  Leerraum und ohne Unterschied zwischen gleichwertigen Unicode-Schreibweisen.

Ein Faktenbuch, das diese Eigenheiten nicht von Anfang an trennt, meldet Änderungen, die es nicht gibt, oder
übersieht welche, die es gibt.

## Entscheidung

**1. Drei Schichten.** Ein Form-Adapter liest eine erkannte Form der BSI-Daten. Das Faktenbuch ist die einzige
Schnittstelle zwischen dieser Form und allem, was daraus entsteht. Eine neue Form des BSI ist ein neuer Adapter,
kein neues Faktenbuch.

**2. Arten und Einträge.** Es gibt vier Arten von Einträgen: Anforderung, Praktik, Gruppe, Zielobjektkategorie.
Parameter sind keine eigene Art, sondern Teil ihrer Anforderung. Je Eintrag gibt es eine Zeile kanonisches JSON mit
sortierten Schlüsseln, ohne Leerzeichen und **nur in ASCII**:
- Freie Texte und Namen (Titel, Anforderungstext, Erläuterung, Labels von Parametern) stehen nur als SHA-256 über den
  normalisierten Text darin, nie im Wortlaut.
- Kennungen, UUIDs, Zahlen und Werte geschlossener Aufzählungen stehen als Wert darin. Ist ein solcher Wert nicht
  ASCII, wird er mit `\uXXXX` in Kleinbuchstaben geschrieben. Die vollständige Liste der Felder und
  ihrer Behandlung legt die Spezifikation fest.

**3. Schlüssel je Art, so wie gemessen.** Ein lesbares Label ist nie Teil eines Schlüssels.

| Art | Schlüssel | Beleg |
|---|---|---|
| Anforderung | UUID | eindeutig in allen 14 Ständen |
| Praktik | UUID | keine neu vergeben in 14 Ständen |
| Gruppe | Praktik-UUID und Gruppen-UUID | als Paar eindeutig in allen 14 Ständen; nicht stabil über `91e640d` |
| Zielobjektkategorie | UUID aus `documentation/namespaces/target_object_categories.csv` | der Katalog nennt nur den Namen |
| Parameter (innerhalb der Anforderung) | Position in der Liste `params` | in keinem Übergang umsortiert; `alt-identifier` ist ein zusätzlicher Fakt |

Verweise zwischen Elementen (Links, Eltern, Voraussetzungen) werden auf den Schlüssel des Ziels aufgelöst. Sie
stehen nie als lesbare Kennung im Faktenbuch. Eine Anforderung ohne Gruppe hat ihre Praktik als Elternteil, das Feld
der Gruppe bleibt leer.

**4. Ersatzschlüssel und Brücke.** Jede Anforderung hat einen Ersatzschlüssel aus dem Inhalt nach der Regel des BSI
für gleiche Anforderungen: `statement` mit seinen `item`-Parts in Reihenfolge, Platzhalter durch das Label des
Parameters ersetzt, ohne Groß- und Kleinschreibung, Leerraum zusammengefasst. Bricht ein Schlüssel
(neu vergebene UUIDs), wird daraus eine **Brücke** vom alten zum neuen Schlüssel vorgeschlagen.
- Vorgeschlagen werden nur eindeutige 1:1-Treffer. Mehrdeutige Treffer ergeben keinen Vorschlag.
- Ein Vorschlag, bei dem sich zugleich die Praktik geändert hat, wird eigens markiert.
- Eine Brücke gilt erst, wenn ein Mensch sie bestätigt hat, und wird mit Beleg als Fakt gespeichert.
- Für Gruppen und Praktiken gilt dasselbe Verfahren mit Praktik und Titel als Inhalt.

**5. Gelesen wird nach erkannter Form, je Element.** Welche Form ein Element hat, entscheidet seine Struktur, nicht
das Datum des Stands. Jedes Element muss einer bekannten Form entsprechen, sonst wird der Stand abgelehnt. Ein Stand
mit gemischten Formen ist lesbar, wenn jedes Element für sich lesbar ist. Die Mischung wird als Fakt vermerkt.

**6. Platzhalter: Wortlaut und Bindung getrennt.** In der Prüfsumme eines Texts wird jeder Platzhalter, in beiden
Formen, zu einem festen `{{param}}`. Welcher Parameter an welcher Stelle steht, ist ein eigener Fakt, die
**Bindung**: je Textfeld die Liste der Parameter-Positionen. Den Text in den Klammern der Label-Form hält sie nicht
fest: Er ist das Label, und das steht schon als eigener Fakt beim Parameter (sonst bräche Invarianz 3). Passt ein Platzhalter zu keinem Parameter, steht das als Widerspruch im Faktenbuch. Die genaue
Syntax beider Formen legt die Spezifikation fest.

**7. Normalisierung.** Vor dem Hashen wird Leerraum zusammengefasst. Anders als beim Ersatzschlüssel bleibt die Groß-
und Kleinschreibung erhalten, damit jede Änderung am Wortlaut auffällt. Eine Unicode-Normalisierung gibt es nicht: Texte
müssen bereits in NFC vorliegen, und der Formwächter hält an, sobald in einem Text ein kombinierendes Zeichen auftaucht.
Für deutschen Text ist das die Form, in der eine andere Schreibweise desselben Zeichens auftritt („u“ mit
kombinierendem Trema statt „ü“).

**8. Eindeutige Grundregeln.** „Leer“, `null` und „fehlt“ sind verschieden und je Feld festgelegt. Sortiert wird nach
Bytes. Doppelte Einträge in einer Menge führen zur Ablehnung, sie werden nicht still entfernt.

**9. Widersprüche des BSI sind Fakten.** Wo die Daten sich widersprechen, etwa das Prop `practice` und die Stellung im
Baum, stehen beide Werte im Faktenbuch, roh. Das Faktenbuch entscheidet nicht, welcher richtig ist.

**10. Jedes Feld hat eine Fundstelle** in der Doku oder, wo die Doku schweigt oder den Daten widerspricht, eine
Messung über die Stände.

**11. Inhalts-Fingerabdruck `fb1:<hex>`.** Merkle-Wurzel nach
[RFC 6962, Abschnitt 2.1](https://www.rfc-editor.org/rfc/rfc6962#section-2.1) über alle Einträge eines Stands, sortiert
nach Art und Schlüssel. Ein Blatt ist **nicht** die Zeile des Faktenbuchs, sondern eine Projektion auf eine für `fb1`
eingefrorene Liste von Feldern. Ein neues Feld im Faktenbuch ändert `fb1` deshalb nicht. Soll es in den
Fingerabdruck, entsteht `fb2`, und im Übergang werden beide angegeben. Der Fingerabdruck ergänzt die Kennung des BSI
(Commit, `metadata.version`), er ersetzt sie nicht.

**12. Invarianzen.** Jede Implementierung muss sie bestehen:

| Veränderung an den Rohdaten | erwartetes Faktenbuch |
|---|---|
| Schlüssel im JSON umsortieren, Leerraum ändern | byte-gleich, `fb1` gleich |
| Anforderung umnummerieren (Label und, in der alten Form, `id` und Links) | nur der Fakt der Kennung dieser Anforderung ändert sich |
| Label eines Parameters ändern | Text-Prüfsummen gleich, nur der Fakt des Labels und der Ersatzschlüssel ändern sich (der Ersatzschlüssel enthält das Label, Entscheidung 4) |

**13. Ein Faktenbuch je Stand, für alle Stände.** Auch Verläufe über mehrere Stände entstehen aus Faktenbüchern,
nicht aus den Rohdaten.

## Alternativen

- **Wortlaut statt Prüfsummen.** Lesbarer, aber das Faktenbuch würde zur zweiten Ausgabe des Katalogs, und ein
  byte-gleicher Vergleich zweier Implementierungen hinge an der Ausgabe von Sonderzeichen durch ihre
  JSON-Bibliotheken. Prüfsummen erkennen jede Textänderung ebenso.
- **Lesbare Kennung als Schlüssel**, auch nur für Gruppen. Durch Umnummerierungen und die Doku
  (`label-normalization`) widerlegt. Für Gruppen ist sie außerdem doppeldeutig: vor `91e640d` stand sie in der `id`,
  danach im `label`.
- **UUID allein als Schlüssel für jede Art.** Für Gruppen vor `91e640d` widerlegt (140 Gruppen, 120 UUIDs).
- **`alt-identifier` als Schlüssel der Parameter.** Erst ab `0dd4442` stabil. Die Position ist über alle Stände
  stabil.
- **Platzhalter als Parameter-ID in der Prüfsumme** (`{{param:<id>}}`). Die ID wechselte in `91e640d` bei 224 von 225
  Parametern. Fast jeder Text mit Parameter hätte als geändert gegolten.
- **Platzhalter als Position in der Prüfsumme** (`{{param:N}}`). Über die Stände stabil, aber für die Label-Form
  müsste die Prüfsumme über das Label auflösen. Das schlug in 12 Ständen fehl, und die Regel für diesen Fall wäre die
  Stelle, an der zwei Implementierungen am leichtesten auseinanderlaufen.
- **Die Regel des BSI für gleiche Anforderungen auch für die Prüfsummen.** Sie übersieht Änderungen der Groß- und
  Kleinschreibung. Für die Identität passt sie, für die Erkennung von Änderungen nicht.
- **Ersatzschlüssel mit `{{param}}` statt Label.** In jedem Stand gibt es dann ein Paar mit gleichem Schlüssel
  (GEB.9.1.3 und GEB.9.1.4 unterscheiden sich nur im Parameter). Mit Label gibt es keines.
- **Lesart nach Datum** („ab 2026-12-18 neue Form“). Das Datum eines Commits sagt nichts über die Form, und `91e640d`
  zeigt, dass ein Stand Formen mischen kann.
- **Unicode-NFC im Leser** (über `golang.org/x/text`, die Standardbibliothek von Go kann es nicht). Normalisiert auch
  künftige Texte in anderer Schreibweise ohne Halt, bringt aber eine Abhängigkeit in einen Leser, der nur die
  Standardbibliothek nutzen soll. Gemessen sind alle Stände bereits NFC. Sollte sich das ändern, hält der Formwächter an,
  und NFC wird dann bewusst nachgerüstet.
- **Einfacher Hash statt Merkle-Wurzel.** Gleich gut für den Vergleich ganzer Stände. Die Merkle-Wurzel kostet kaum
  mehr und lässt später Nachweise für einzelne Einträge zu, ohne den Fingerabdruck zu ändern.

## Belege und Grenzen

- **Gemessen** über die 14 Commits, die die Katalogdatei geändert haben:
  - Eindeutigkeit der Schlüssel je Art;
  - Wechsel der Parameter-IDs;
  - beide Formen der Platzhalter und die Fälle ohne passendes Label;
  - Umsortierungen der Parameter (keine).

  Alle `{{` im Stand `91e640d` sind Platzhalter: 453, davon 232 in der `insert`-Form (226 im Anforderungstext, 6 in
  `result` und `result_specification`) und 221 in der Label-Form.
- **Ersatzschlüssel, simuliert:** Alle Kennungen und UUIDs wurden als unbekannt behandelt, die Zuordnung lief nur
  über den Ersatzschlüssel nach Entscheidung 4.

  | Übergang | dieselben laut UUID | über den Ersatzschlüssel richtig | falsch |
  |---|---|---|---|
  | `c770407` → `91e640d` | 1001 | 981 | 0 |
  | `10f3c22` → `93fbe83` | 1000 | 998 | 0 |
  | `8f0bcd1` → `91e640d` | 1000 | 948 | 0 |

  Über alle 91 Paare von Ständen gab es keinen falschen Partner, und in keinem Stand haben zwei Anforderungen denselben
  Ersatzschlüssel. Der Rest sind echte Textänderungen.
- **Angenommen nach zwei unabhängigen Umsetzungen** (2026-12-19): Ein Leser in Go und einer in Python, jeweils nur
  aus der Spezifikation geschrieben, ohne den anderen zu kennen, erzeugen für alle 20 BSI-Stände Byte für Byte
  dasselbe Faktenbuch und bestehen einen Differenztest mit 48 Randfällen samt erwartetem Ergebnis. Die Prüfwerte
  stehen in `conformance/states/factbook-vectors`.
- **Eine unabhängige Prüfung** hat alle Zahlen dieses ADR selbst nachgemessen und die Lücken gefunden, die in diese
  Fassung eingeflossen sind (Mischformen, Schlüssel der Gruppen, Verweise, ASCII, Blatt des Fingerabdrucks).
- **RFC 6962** im Original gelesen: Die Teilungsregel gilt für jede Zahl von Blättern. Die Sortierung ist eine eigene
  Festlegung, das RFC verlangt nur eine feste Reihenfolge.
- **Grenzen des Ersatzschlüssels:**
  - Viele Anforderungen sind nach Schablonen gebaut und unterscheiden sich nur im Subjekt am Satzanfang, zum Beispiel
    „… MUSS die Verfahren und Regelungen dokumentieren“ in mehreren Praktiken. Ließe das BSI das Subjekt im Text weg,
    entstünden mehrdeutige Treffer. Die ergeben nach Entscheidung 4 keinen Vorschlag, aber mehr Handarbeit.
  - Gleichzeitig neu vergebene UUIDs und eine Praktik, die den Namen einer entfallenen übernimmt, könnten einen
    falschen 1:1-Treffer erzeugen. Dafür gibt es die Markierung bei geänderter Praktik und die Bestätigung durch einen
    Menschen.
  - Für Gruppen und Praktiken ist das Verfahren nicht simuliert.
- **NFC gemessen:** In allen 14 Ständen ist jeder der rund 1,4 Millionen Texte bereits NFC, und kein Text enthält ein
  kombinierendes Zeichen. Das gilt auch für die CSV-Dateien des Stands `91e640d`. Die Prüfung des Formwächters erkennt
  zerlegte Schreibweisen über kombinierende Zeichen, nicht jede denkbare Abweichung von NFC.
- **Noch nicht festgelegt** und Sache der Spezifikation: die Syntax der Platzhalter,
  die Felder und Bytes eines Blatts von `fb1` samt der Reihenfolge der Arten und der Schreibweise zusammengesetzter
  Schlüssel. Bis dahin ist die Byte-Gleichheit zweier Implementierungen ein Ziel, kein Nachweis.

## Folgen

- Ein Textvergleich über Stände ist unempfindlich gegen Umnummerieren, neue ID-Formen und neue Labels. Wer wissen will,
  ob sich die Zuordnung eines Parameters geändert hat, liest die Bindung.
- Gespeicherte Fingerabdrücke bleiben nachrechenbar, weil das Blatt von `fb1` eingefroren ist. Dafür braucht ein neues
  Feld, das in den Fingerabdruck soll, eine neue Fassung.
- Ein Bruch der Schlüssel beim BSI erzeugt Arbeit für einen Menschen (die Brücke bestätigen), aber keine unbestätigte
  Zuordnung. Wie gut das trägt, hängt davon ab, wie viele Vorschläge markiert sind. Bei einem Bruch wie am 18.12. wären
  es 981 eindeutige und 20 offene Fälle gewesen.
- Wo die Doku des BSI und seine Daten sich widersprechen, folgt das Faktenbuch den Daten und vermerkt den
  Widerspruch.

---

Autor: giordano137
