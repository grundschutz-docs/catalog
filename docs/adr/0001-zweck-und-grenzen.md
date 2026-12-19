# 0001: Zweck und Grenzen

Status: angenommen, 2026-12-19 (vorgeschlagen 2026-12-18)

## Kontext

Das BSI veröffentlicht den Grundschutz++-Katalog als OSCAL-JSON im Repository
[`BSI-Bund/Stand-der-Technik-Bibliothek`](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek), dazu
CSV-Dateien und eine Dokumentation der Felder. Zwischen dem 2026-07-27 und dem 2026-12-18 haben 14 Commits die
Katalogdatei geändert. Einige davon haben nicht nur den Inhalt geändert, sondern auch die Form der Daten.

Zwei öffentliche Projekte lesen dieses Format heute, jedes für sich:
[`grundschutz-docs/docs`](https://github.com/grundschutz-docs/docs) (ein Generator für eine Website) und
[`grundschutz-docs/rag`](https://github.com/grundschutz-docs/rag) (ein Datensatz für Retrieval). Jeder Leser muss
dieselben Fragen neu beantworten, und jede Antwort kann auf ihre eigene Weise falsch sein:

- **Woran erkennt man eine Anforderung?** Die lesbare Kennung ist nicht stabil. Im Änderungsprotokoll der Website
  meldete der Vergleich über die Kennung statt über die UUID für einen Stand 12 neue und 11 entfernte Anforderungen.
  Tatsächlich gab es eine neue und keine entfernte
  ([Befund](https://grundschutz-docs.de/befunde/aenderungsprotokoll-ueber-id-statt-uuid/)).
- **Was hat das BSI geändert, Inhalt oder Form?** Mit
  [`91e640d`](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek/commit/91e640d) (2026-12-18) wurde die `id`
  der Anforderungen zu `_<uuid>`, die lesbare Kennung wanderte in das Prop `label`, und weitere Props änderten ihre
  Form. Ein Leser, der einen solchen Wechsel nicht bemerkt, läuft weiter und erzeugt plausible, falsche Ergebnisse.
- **Stimmt eine Zahl?** Eine Zahl, die derselbe Code erzeugt und prüft, bestätigt sich selbst, auch wenn beides
  falsch ist.

## Entscheidung

`catalog` macht aus dem BSI-Katalog eine geprüfte, versionierte Datengrundlage, die andere Anwendungen nutzen, ohne
das Format des BSI zu kennen.

**Dazu gehört:**

1. BSI-Stände verfolgen (Commit, Datum) und die Form der Daten überwachen. Ein Wechsel der Form hält die Verarbeitung
   an, bis ein Mensch ihn angenommen hat.
2. Eine Übersetzung des BSI-Formats in eine kanonische Form, festgelegt durch eine schriftliche Spezifikation mit
   Prüfwerten.
3. Ein Faktenbuch je BSI-Stand, zweimal erzeugt von unabhängigen Lesern. Beide Ergebnisse müssen gleich sein.
4. Alle früheren BSI-Stände als Regressionstest.
5. Sichten für konkrete Anwendungsfälle, aber nur für einen Nutzer, der sie tatsächlich verwendet.
6. Releases mit Manifest, Prüfsummen und Herkunft bis zum BSI-Commit.

**Nicht dazu gehört:**

- Seiten, Texte und Gestaltung einer Website. Das bleibt in `docs`.
- Bewertungen, Empfehlungen oder Auslegungen von Anforderungen. Die Daten sagen, was im Katalog steht. Wo sich die
  Daten des BSI selbst widersprechen, wird das als Fakt gemeldet.
- Embeddings, Indizes oder Modelle. Das bleibt bei den Nutzern, etwa `rag`.
- Alles, was nur ein einzelner Nutzer intern braucht.

**Maßstab:** klein, aber genau. Jede Sicht hat einen Nutzer, jede Zahl einen zweiten, unabhängigen Weg zum selben
Ergebnis.

## Alternativen

- **Jeder Nutzer liest das BSI-Format weiter selbst.** Das ist der heutige Zustand. Jeder wiederholt dieselbe Arbeit
  und dieselben Fehler, und keiner bemerkt einen Wechsel der Form von sich aus.
- **Das BSI bitten, Formatwechsel anzukündigen oder ein Änderungsprotokoll zu führen.** Das wäre hilfreich und
  schließt dieses Repository nicht aus. Es hängt aber von Abläufen ab, auf die wir keinen Einfluss haben, und
  beantwortet die Frage nach geprüften Zahlen nicht. Funde in den Daten des BSI werden ohnehin dem BSI gemeldet.
- **Eine gemeinsame Bibliothek statt gemeinsamer Daten.** Nutzer in anderen Sprachen bräuchten je eine Anbindung, und
  die Bibliothek würde das Lesen nur in den Build jedes Nutzers verlagern. Ein Daten-Release lässt sich einmal prüfen,
  über Prüfsummen, und mit jedem JSON-Parser lesen.
- **Die Übersetzung in `docs` lassen und deren Ergebnis veröffentlichen.** Das Ergebnis gibt es dort schon. Dann wäre
  der Website-Generator aber der einzige Leser, und seine Prüfungen wären Prüfungen seines eigenen Ergebnisses. Ein
  eigenes Repository gibt der Übersetzung eine eigene Spezifikation, eigene Tests und eigene Releases, und sie lässt
  sich gegen einen zweiten Leser prüfen, der keinen Code mit ihr teilt.
- **Mehr erzeugen, als jetzt gebraucht wird** (jede denkbare Sicht, jedes Format). Jede Sicht ist ein Versprechen,
  das gehalten werden muss. Eine Sicht ohne Nutzer wird nicht durch echten Gebrauch geprüft.

## Belege und Grenzen

- Gelesen: das Repository des BSI und seine Dokumentation der OSCAL-Felder (`documentation/datamodel/`), die
  Git-Historie der Katalogdatei `Grundschutz++-resolved_catalog.json` (14 Commits, vollständiger Klon), der oben
  verlinkte Befund der Website.
- Nachgeprüft: Den Wechsel der `id` brachte `91e640d`, nicht `6f7bfa3`. `6f7bfa3` änderte nur drei CSV-Dateien unter
  `documentation/namespaces/` und ist der Stand, ab dem Katalog und `practices.csv` zusammenpassen.
- Angenommen, nicht gemessen: dass außer `docs` und `rag` weitere Anwendungen die Daten nutzen wollen. Die Regel „keine
  Sicht ohne Nutzer“ hält diese Annahme billig.
- Spezifikation, Faktenbuch und Leser werden in eigenen ADRs entschieden. Dieser ADR entscheidet nur, dass sie
  hierher gehören.

## Folgen

- `docs` und `rag` können Schritt für Schritt vom Lesen des BSI-Formats zum Lesen eines Releases wechseln. Bis dahin
  prüft `catalog` ihre Ergebnisse, statt sie zu ersetzen.
- Ein Wechsel der Form beim BSI verzögert ein Release, bis ein Mensch ihn angesehen hat. Das ist langsamer als einfach
  weiterzulesen, und das ist gewollt.
- Daten, die aus dem Katalog abgeleitet sind, bleiben unter CC BY-SA 4.0, wie es die Lizenz des BSI verlangt. Der
  Code steht unter Apache-2.0 (siehe `REUSE.toml`).
- Neue Wünsche werden zuerst an der Liste „Nicht dazu gehört“ gemessen.

---

Autor: giordano137
