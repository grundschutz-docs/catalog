# 0004: Der Formwächter vergleicht mit dem letzten angenommenen Stand

Status: angenommen, 2026-12-20

## Kontext

Der Formwächter (`internal/form`) beschreibt die Form eines BSI-Stands als Menge von Aussagen, zum Beispiel
`control.id shapes=_uuid` oder `control.props[label] card=1`. Bisher vergleicht er einen neuen Stand mit der
**Vereinigung** aller Aussagen, die je angenommen wurden. Pflichtfelder sind die Felder, die in **jedem** angenommenen
Stand überall vorkamen.

Der Prüfstand in `conformance/mutations` greift den Formwächter mit 87 Änderungen am neuesten Stand an. Er hat fünf
blinde Flecken gefunden, die alle durchkommen und das Faktenbuch still verändern:

- Drei entstehen aus der Vereinigung. Die alte Form (lesbare Kennungen, Beschreibung in `remarks`) und die neue Form
  (UUIDs, Beschreibung als Teil `overview`) wurden beide einmal angenommen. Eine Mischung aus beiden hat es nie
  gegeben, sie besteht aber jede einzelne Prüfung. Ein Pflichtfeld, das in frühen Ständen fehlte, ist nie Pflicht
  geworden, auch wenn es seit Monaten überall steht.
- Zwei entstehen, weil der Formwächter in Texten nur kombinierende Zeichen erfasst. Ein Leerzeichen ohne Breite
  (U+200B) oder ein weiches Trennzeichen (U+00AD) in einer Anforderung ändert den Text unbemerkt.

Das muss jetzt entschieden werden, weil die zweite, unabhängige Umsetzung des Formwächters noch aussteht. Sie soll
gegen die richtige Regel geschrieben werden, nicht gegen eine, die gleich wieder geändert wird.

## Entscheidung

**1. Struktur wird mit dem letzten angenommenen Stand verglichen.** Eine Aussage über Inhalt hält an, wenn sie im
zuletzt angenommenen Stand nicht vorkam. Pflichtfelder sind die Felder, die im zuletzt angenommenen Stand bei jedem
Element ihrer Art vorkamen.

**2. Zwei Dinge sind Wortschatz und bleiben dauerhaft angenommen:**
- **Enumerationen.** Was einmal als geschlossene Liste galt, bleibt eine (wie bisher). Ihre Werte zählen aber zur
  Struktur: Ein Wert, der verschwunden war und zurückkommt, hält an.
- **Zeichen.** Eine Zeichenaussage hält nur an, wenn das Zeichen an diesem Pfad in **keinem** angenommenen Stand
  vorkam. Zeichen kommen und gehen mit jeder Textänderung; ein • , das aus einem Text verschwindet und später
  wiederkommt, ist Inhalt, keine Form.

**3. Zeichenprofil je Pfad.** Für jeden Textpfad im Katalog und jede Spalte einer CSV-Datei wird erfasst, welche
Zeichen vorkommen:
- druckbares ASCII (U+0020 bis U+007E) gar nicht,
- die Buchstaben von Latin-1 (U+00C0 bis U+00FF ohne × und ÷: Umlaute, ß, é) als eine Klasse, `char=Latin-1`,
- alles andere genau als Codepunkt: `char=U+00AD`, `char=U+200B`, `char=U+0009`, auch Buchstaben anderer Schriften
  (kyrillisches a: `char=U+0430`) und Buchstaben, die wie ASCII aussehen (`char=U+01C0`, `char=U+FF21`).

Die Regel ist ein Bereich, keine Unicode-Eigenschaft. Sie hängt nicht von der Unicode-Version oder einer Tabelle der
Schriften ab und lässt sich in jeder Sprache gleich umsetzen.

**4. Nichts geht verloren.** Die Datei `accepted-form.json` (Format 2) hält neben den Aussagen des letzten Stands unter
`earlier` alle Aussagen früherer angenommener Stände, die im letzten fehlen. Damit
- sagt ein Haltegrund, ob eine Aussage **neu** ist oder eine frühere Form **zurück**kommt,
- prüft der Formwächter Zeichen gegen alle Stände (Punkt 2),
- lässt sich jede andere Regel später aus der Datei nachrechnen, ohne die Historie neu abzuspielen.

Format 1 wird mit einer klaren Meldung abgelehnt.

## Alternativen

- **Vereinigung behalten und die Mischungen einzeln verbieten** (etwa „Kennungen und UUIDs nie zusammen“). Abgelehnt:
  Das sind Regeln aus der Hand, für Fehler, die man schon kennt. Die nächste Mischung wäre wieder nicht dabei.
- **Alles mit dem letzten Stand vergleichen, auch Zeichen.** Abgelehnt aus Grundsatz: Der Formwächter würde dann bei
  Textänderungen anhalten, die nichts an der Form ändern. In den 20 Ständen bis heute ergibt es keinen Unterschied
  (siehe unten), die Regel muss aber auch für künftige Stände tragen.
- **Buchstaben nach ihrer Schrift** (`char=Latin`, `char=Cyrillic`). Abgelehnt nach der unabhängigen Durchsicht:
  Buchstaben, die wie ASCII aussehen, gehören zur Schrift Latin (U+01C0 wie `|`, U+0131 ı, U+FF21 Ａ, U+FB01 ﬁ) und
  wären an jedem Pfad mit Umlauten still durchgegangen. Einige Buchstaben haben die Schrift „Common“ (µ). Python hat
  keine Schrifteigenschaft in der Standardbibliothek; die zweite Umsetzung hätte eine eigene Tabelle gebraucht.
- **Jedes Zeichen außerhalb von ASCII genau als Codepunkt.** Abgelehnt nach Messung: ein zusätzlicher Halt am
  18. Dezember (`6f7bfa3`), nur weil in einer CSV-Spalte zum ersten Mal ein ü stand, wo vorher nur ä vorkam. Deutsche
  Wörter bringen solche Umlaute ständig mit.
- **Zeichen als Menge je Pfad** (`chars=…`, wie `shapes=`). Abgelehnt: Dann würde auch ein Zeichen, das verschwindet,
  eine neue Menge erzeugen und anhalten.
- **Feste Liste verbotener Zeichen** (Leerzeichen ohne Breite, Steuerzeichen). Abgelehnt: Sie kennt nur die Zeichen,
  an die jemand gedacht hat. Das Profil leitet sich aus den Daten ab, wie alle anderen Aussagen.
- **`earlier` weglassen.** Abgelehnt: Die Datei wäre kleiner, aber die Unterscheidung neu/zurück und die Zeichenregel
  bräuchten dann eine zweite Liste, und jede spätere Regel müsste die Historie neu abspielen.

## Belege und Grenzen

Gemessen an den 20 BSI-Ständen vom 27. Juli bis 18. Dezember 2026 (`conformance/bsi-head`):

- Vergleich jedes Stands nur mit seinem Vorgänger, mit dem bisherigen Formwächter: ein zusätzlicher Halt, am
  13. August 2026 (`f0edb1b`): `subcontrol.params[].values[]` mit genau einem Wert war in früheren Ständen schon da,
  fehlte im Vorgänger und kam zurück. Die beiden bisherigen Halte (`0b9e780`, `91e640d`) bleiben.
- Zeichenprofil mit einem Python-Prototyp: neue Zeichen nur am 18. Dezember (`91e640d`: Tab, Zeilenumbruch und •
  in `guidance`), wo der Formwächter ohnehin anhält. Ob gegen den Vorgänger oder gegen alle Stände verglichen wird,
  ergibt hier keinen Unterschied.
- Die Klasse Latin-1 gegen die Einteilung nach Schriften: dieselben drei Halte, und die angenommene Form unterscheidet
  sich nur im Namen der Klasse (64 Aussagen `char=Latin` werden `char=Latin-1`). In keinem der 20 Stände steht ein
  Buchstabe außerhalb von Latin-1.
- Heute schon angenommen sind unter anderem U+00AD (nur in `guidance` und in `topics.csv`), U+00A0, U+202F, U+2011,
  U+2013, U+2014, „ “, §, …, ´, ≥, ®, °, ™ und U+1F512.

Grenzen:
- Ein Wagenrücklauf (U+000D) in einer CSV-Zelle in Anführungszeichen ist für das Profil unsichtbar, weil der
  CSV-Leser von Go `\r\n` dort zu `\n` macht. Der byte-genaue Vergleich der beiden Leser fängt ihn ab, der Formwächter
  nicht.
- Aussagen sind Zeichenketten in einem gemeinsamen Raum. Ein Schlüssel, Spaltenname oder Wert, der selbst
  ` char=` oder ` column ` enthält, könnte theoretisch eine Zeichenaussage nachbilden. Dafür bräuchte es einen neuen
  Schlüssel oder Spaltennamen, und der hält schon für sich an.
- Buchstaben aus Latin-1 bleiben eine Klasse: Ein Ø, wo bisher nur ä stand, hält nicht an.

## Folgen

- `conformance/states/expected-stops` enthält zusätzlich `f0edb1b`.
- `conformance/mutations/known-failures.tsv` wird leer; der Prüfstand lässt einen Eintrag, der nicht mehr fehlschlägt,
  nicht stehen.
- Pendelt das BSI zwischen zwei Formen, hält der Formwächter jedes Mal an. Ein Halt kostet einen Blick und ein
  `accept`.
- Die Leser, die Spezifikation und die Faktenbücher ändern sich nicht.
- Die zweite Umsetzung des Formwächters folgt dieser Regel.
