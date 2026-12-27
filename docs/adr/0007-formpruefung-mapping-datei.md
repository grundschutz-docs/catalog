# 0007: Der Formwächter prüft auch die Mapping-Datei

Status: angenommen, 2026-12-27

## Kontext

Die Mapping-Datei des BSI ordnet Anforderungen des IT-Grundschutz-Kompendiums 2023 den Anforderungen von Grundschutz++
zu. Website und rag lesen sie aus dem freigegebenen Stand. Weder Formwächter noch Faktenbuch sehen sie an. Deshalb hält
die Schleuse bei jeder Änderung an (`halt-mapping`, ADR 0005, Punkt 6), und ein Mensch prüft von Hand.

Der Halt sagt nur, *dass* sich die Datei geändert hat, nicht *was*. Bei 1,4 MB und 1185 Zuordnungen ist eine Prüfung von
Hand ohne Hilfe kaum möglich. Am 18. Dezember 2026 hat das BSI die Datei nur zur Hälfte auf die neue Schreibweise
umgestellt. Das ist genau die Art Mischung, die ADR 0004 beim Katalog anhalten lässt. Der Generator der Website behandelt
die neue Schreibweise, catalog selbst hat sie nicht gemeldet.

## Entscheidung

**1. Der Formwächter leitet auch die Form der Mapping-Datei ab**, nach den Regeln aus ADR 0004: Aussagen je Pfad,
Vergleich mit dem letzten angenommenen Stand, Pflichtfelder, Zeichenprofil, geschlossene Listen (zum Beispiel
`relationship`). Die Elemente sind die Sammlung, die Zuordnungsgruppe (`mappings`) und die Zuordnung (`maps`). Metadaten,
Herkunftsangaben und `back-matter` werden gemeldet, halten aber nicht an, außer der OSCAL-Version.

**2. Verweise werden über die UUID geprüft.** Ein Ziel mit einer UUID, die der Katalog desselben Stands nicht hat, hält
an. Ein Ziel ohne UUID hält an, außer es steht in einer kurzen Liste bekannter Ausnahmen. Heute ist das nur `VRB.1.2`.
Ein Ziel in der Schreibweise `_<uuid>` muss zu seiner eigenen UUID passen.

**3. Veraltete Kennungen halten nicht an.** Nennt ein Ziel eine Kennung, die nicht (mehr) zu seiner UUID gehört, steht das
mit Anzahl und Beispielen im Freigabe-Pull-Request. Maßgeblich ist die UUID; Website und rag lesen sie schon so.

**4. Eine Änderung in angenommener Form hält nicht mehr an.** Dafür nennt der Freigabe-Pull-Request, was sich geändert hat:
neue und entfernte Zuordnungen, geänderte Ziele und geänderte Beziehungen, gezählt über die UUID der Zuordnung. Ein
Mensch liest das vor dem Merge, wie die Wort-Diffs der Anforderungen.

**5. Die angenommene Form steht in einer eigenen Datei** neben `accepted-form.json`. So bleibt deren Format gleich, und
ein Halt sagt sofort, welche der beiden Dateien ihn ausgelöst hat. `halt-mapping` heißt danach: Die Form der
Mapping-Datei ist neu, oder ein Verweis geht ins Leere.

**6. Der Prüfstand bekommt Angriffe auf die Mapping-Datei**, geschrieben ohne Blick in den Formwächter wie die
bisherigen. Der Nachlauf prüft die Datei in allen freigegebenen Ständen.

## Alternativen

- **So lassen: jede Änderung hält an.** Das ist sicher und kostet nichts, und die Datei ändert sich selten. Dagegen
  spricht der 18. Dezember: Ein Halt ohne Gründe verleitet dazu, ungelesen anzunehmen.
- **Nur eine Auskunft, der Halt bleibt bei jeder Änderung** (Punkte 1 bis 3 ohne Punkt 4). Das ist die vorsichtigere
  Variante und bleibt als Rückfall: Punkt 4 lässt sich weglassen, ohne den Rest zu ändern. Nicht gewählt, weil der
  Mensch die Änderung ohnehin im Pull Request sieht und ihn mergen muss.
- **Die Mapping-Datei ins Faktenbuch aufnehmen, mit zwei unabhängigen Lesern.** Der stärkste Nachweis. Abgelehnt für
  jetzt: Es bräuchte eine neue Fassung der Spezifikation und zwei Umsetzungen, für eine Datei, die das BSI selbst als
  Entwurf kennzeichnet. Wird sie endgültig, ist das neu zu entscheiden.
- **Veraltete Kennungen halten an.** Abgelehnt: Die Schleuse stünde wegen der 67 Fälle von heute, bis das BSI sie
  berichtigt, und die Daten sind über die UUID richtig lesbar.
- **Eine zweite Prüfung neben dem Formwächter.** Abgelehnt: Sie bräuchte dieselben Regeln, und beide könnten
  auseinanderlaufen.

## Belege und Grenzen

Gemessen an den 20 freigegebenen Ständen:

- Die Mapping-Datei gibt es in drei Fassungen, sie hat sich also zweimal geändert: am 8. und am 18. Dezember 2026. Die
  1185 Zuordnungen und ihre Beziehungen sind in allen drei gleich verteilt.
- Ein Python-Prototyp der Form-Regeln, unabhängig vom Formwächter in Go, hätte an **beiden** Wechseln angehalten: am
  8. Dezember wegen neuer und entfallener Felder, am 18. Dezember nur wegen zweier Aussagen, `id-ref shapes=_uuid|kennung`
  bei den Zielen und dasselbe bei den nicht zugeordneten Anforderungen.
- **Punkt 4 hätte bisher also keinen Halt erspart.** Der Gewinn an den echten Daten ist die Auskunft: zwei genaue Gründe
  statt „hat sich geändert“. Ob künftige Änderungen ruhig durchgehen, ist eine Annahme.
- Die Ziele im Stand vom 18. Dezember (`6f7bfa3`):

  | Anzahl | Ziel |
  |---|---|
  | 946 | Kennung passt zur UUID |
  | 156 | Schreibweise `_<uuid>`, passt |
  | 59 | Kennung gehört heute einer anderen Anforderung (19 verschiedene, zum Beispiel `DET.4.11`, gemeint ist `DET.4.12`) |
  | 8 | Kennung gibt es nicht mehr |
  | 16 | `VRB.1.2`, ohne UUID und nicht im Katalog |

  Keine UUID ist unbekannt. Ursache der 67 veralteten Kennungen ist die Umnummerierung im Katalog vom selben Tag.
- Website und rag ordnen nach ihrem Code über die UUID zu. Gelesen, nicht an ihren Ausgaben nachgerechnet.

Grenzen:

- Geprüft werden Form und Verweise, nicht, ob eine Zuordnung fachlich stimmt.
- Die Seite der Quellen (Kompendium 2023) lässt sich nicht prüfen: Der Katalog des Kompendiums liegt nicht im
  freigegebenen Stand.
- Es gibt keinen zweiten Leser. Ein Fehler des Formwächters an dieser Datei fiele nur dem Prüfstand auf.
- Auch in der Liste der nicht zugeordneten Anforderungen sind 9 von 659 Kennungen nicht im Katalog. Sie haben dort keine
  UUID, deshalb lässt sich nicht sagen, welche Anforderung gemeint ist. Sie werden wie veraltete Kennungen gemeldet.

## Nachtrag, 2026-12-27: Ergebnis der Angriffe

Der Prüfstand (Punkt 6) hat 64 Angriffe, 37 davon ändern die Form. Der Formwächter hat 14 davon zuerst nicht bemerkt.

- Sieben sind geschlossen. Er hält jetzt auch an, wenn sich die Datei selbst widerspricht: zwei Schreibweisen der Ziele
  in einer Zuordnungsgruppe, eine Kennung mit zwei UUIDs, dasselbe Paar zweimal, eine Anforderung zugeordnet und
  zugleich als nicht zugeordnet geführt, Leerzeichen in einer Kennung. Alle freigegebenen Fassungen erfüllen das.
- Sieben bleiben offen, mit Begründung in `conformance/mutations/known-mapping-failures.tsv`. Drei betreffen Metadaten und
  `back-matter` (Punkt 1) und eine veraltete Kennungen (Punkt 3). Eine hält die Prüfung des Katalogs an. Zwei betreffen
  die Vollständigkeit der Listen nicht zugeordneter Anforderungen. Die prüft niemand; Punkt 4 muss Änderungen an diesen
  Listen deshalb im Pull Request nennen.

## Nachtrag, 2026-12-27, zweiter Teil: Punkt 4 ist umgesetzt

- Der Freigabe-Pull-Request hat einen Abschnitt zur Mapping-Datei, erzeugt von `freigabe bericht`. Er steht auch da, wenn
  sich nur der Katalog geändert hat, weil dadurch Kennungen veralten können.
- Er zeigt mehr, als Punkt 4 verlangt: geänderte Quellen, Zuordnungen, die nur eine neue UUID haben, und Anforderungen,
  die weder zugeordnet noch als nicht zugeordnet geführt sind, vorher aber eins von beidem waren. Das Letzte schließt
  die Lücke der beiden Angriffe auf diese Listen für den Menschen, nicht für den Formwächter.
- Die Listen nicht zugeordneter Anforderungen nennen keine UUID. Zwei Einträge gelten deshalb als gleich, wenn UUID oder
  Kennung passt, sonst sähe eine neue Schreibweise wie hunderte Änderungen aus (gemessen am 18. Dezember: 95 angeblich
  verschwundene, tatsächlich keine). Der Preis: Hat eine andere Anforderung die veraltete Kennung übernommen, kann eine
  Änderung unbemerkt bleiben.
- Ein Halt des Prüfstands (`halt-pruefstand`) bleibt auch bei angenommener Form möglich: Ändert das BSI, worauf ein
  Angriff zielt, wird erst die Angriffsliste angepasst.

## Folgen

- Der angenommene Ausgangsstand ist der vom 18. Dezember, mit der Mischung der Schreibweisen. Stellt das BSI den Rest um,
  hält die Schleuse noch einmal an. Das ist gewollt.
- Der Formwächter, `scripts/freigabe-vorschlag.sh`, der Nachlauf, der Prüfstand und der Text des Freigabe-Pull-Requests
  ändern sich. `docs/releasing-by-hand.md` wird angepasst.
- Faktenbücher, ihre Spezifikation, Fingerabdrücke und Releases ändern sich nicht. Leser der freigegebenen Stände auch nicht.
- Umsetzung in dieser Reihenfolge: erst die Formprüfung mit dem Nachlauf über alle Stände, dann die Angriffe, zuletzt die
  Schleuse. Bis dahin hält sie wie bisher bei jeder Änderung der Mapping-Datei an.
- ADR 0005 bekommt bei Punkt 6 einen Verweis hierher, sobald dieser ADR angenommen und umgesetzt ist.
