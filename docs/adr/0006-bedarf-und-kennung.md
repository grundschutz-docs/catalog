# 0006: Nutzer erklären ihren Bedarf, jeder freigegebene Stand hat eine Kennung

Status: angenommen, 2026-12-27 (vorgeschlagen und umgesetzt 2026-12-20)

## Kontext

ADR 0005 macht catalog zur einzigen Stelle, die beim BSI liest. Die Spezifikation `freigabe-v1` sagt, was ein Leser
tun MUSS (Abschnitt 6): nur gelistete Dateien lesen, Größe und SHA-256 jeder Datei prüfen, Herkunft und Lizenz nennen.
Offen ist, wie das in der Praxis aussieht, und zwar nicht nur für rag und die Website, sondern für jedes Programm, das
die Daten später nutzt, auch außerhalb der Organisation.

Drei Lücken:

- **Jeder Leser würde die Regeln selbst umsetzen.** Zwei Umsetzungen in zwei Repositorys laufen auseinander; eine
  Lücke wird in einer geschlossen und bleibt in der anderen.
- **catalog weiß nicht, wer was liest.** Ändert das BSI `tags.csv`, sieht der Mensch, der freigibt, nicht, welche
  Teile der Organisation das trifft.
- **Ein freigegebener Stand hat keinen Namen.** Ob rag und die Website denselben Stand benutzen, lässt sich heute nur
  über den BSI-Commit erraten. Eine Empfangsquittung (catalog prüft, ob jeder Nutzer den neuen Stand angenommen hat)
  braucht eine Kennung, die man vergleichen kann.

## Entscheidung

Die Einzelheiten stehen in der Spezifikation `freigabe-v1`, Abschnitte 3 und 6 bis 10. Hier stehen die Entscheidungen
und ihre Gründe.

**1. Jeder freigegebene Stand hat eine Kennung:** `fg1:` gefolgt von der SHA-256 der Bytes von `freigabe.json`. Sie
benennt die Dateien des Stands (über Größe und SHA-256 jeder Datei) zusammen mit dem, was catalog über sie festhält:
BSI-Commit und Datum, Faktenbuch, Ruhefrist, Urheber, Lizenz. Gleiche Kennung heißt gleiche Bytes jeder Datei und
gleiche Angaben. Eine berichtigte Angabe ergibt eine neue Kennung für dieselben Dateien; das ist gewollt ein neuer
Stand. Damit eine Kennung nicht vom Weg abhängt, auf dem der Ordner ankam (Zeilenenden, ein Programm, das JSON neu
schreibt), verlangt jeder Leser die eine Byte-Form von `freigabe.json`. Die Kennung ist ein Name, kein
Herkunftsnachweis: Vertrauen kommt daher, wo der Ordner gelesen wurde, oder aus dem Vergleich mit einer erwarteten
Kennung.

**2. Ein Nutzer erklärt seinen Bedarf** in `freigabe-bedarf.json` in seinem eigenen Repository: `format` und eine
ausdrückliche Liste der Dateien, ohne Muster. Ein Muster wie `documentation/namespaces/*` hätte zur Folge, dass eine
neue Datei des BSI still mitgelesen wird und niemand weiß, ob sie gebraucht wird. Eine Angabe der Quelle steht nicht
darin: Der Leser bekommt einen Ordner und könnte sie nicht prüfen, und ein Spiegel außerhalb von GitHub (Plan „catalog
unabhängig von GitHub“) hätte jeden Bedarf ändern müssen.

**3. Ein Leser in catalog** (`reader/read_freigabe.py`, Python, nur Standardbibliothek, aus der Spezifikation
geschrieben) liefert genau die angeforderten Dateien, jede geprüft, dazu die Angaben aus `freigabe.json` und die
Kennung, oder er bricht ab; ein halbes Ergebnis gibt es nicht. Fehlt eine angeforderte Datei im Stand, bricht er ab:
Dort merkt ein Nutzer, dass das BSI eine Datei entfernt oder umbenannt hat, und er bleibt auf dem Stand davor.

Was ein sorgfältiger Leser tun muss, steht in der Spezifikation, nicht nur im Code: ohne Links in irgendeinem Teil des
Pfads öffnen, ohne zu blockieren, an der geöffneten Datei prüfen, höchstens `groesse` + 1 Bytes lesen. Ein Leser, der nur
„keine Links, Größe vor dem Lesen“ umsetzt, bliebe sonst an einem FIFO hängen oder läse aus einer wachsenden Datei ohne
Ende. Der Leser läuft auf Linux, macOS und anderen POSIX-Systemen. Auf Windows verweigert er den Dienst, statt weniger
sorgfältig zu lesen.

**4. Nutzer schreiben die Kennung in ihre Ergebnisse, zusammen mit BSI-Commit und `fb1`:** rag in die Metadaten seines
Exports, die Website in `src/data/upstream.json`. Die Kennung lässt sich nur mit dem Ordner von catalog nachprüfen;
BSI-Commit und `fb1` kann jeder ohne Vertrauen in catalog aus dem Repository des BSI nachrechnen. Wer abgeleitete Daten weitergibt (andere Form, Auswahl), nennt sie abgeleitet und nennt den
Stand über seine Kennung, statt „unverändert“ zu sagen. So lässt sich jeder abgeleitete Datensatz auf einen geprüften
Stand zurückführen: BSI-Commit, Freigabe in catalog durch den Merge eines Menschen, Ergebnis im Nutzer-Repository.

**5. Zurückgestellt: catalog liest die Bedarfsdateien der Nutzer.** Geplant war, dass catalog die Bedarfsdateien der
öffentlichen Repositorys der Organisation liest, im Freigabe-Pull-Request die betroffenen Nutzer nennt und mit einer
Empfangsquittung prüft, ob jeder den neuesten Stand trägt. Bei zwei Nutzern, beide in derselben Hand, wäre das ein
Überblick für sich selbst; dass ein Nutzer stehen bleibt, zeigt schon dessen eigene Meldung eines fehlgeschlagenen
Laufs und die Prüfung des Lebenszeichens (ADR 0005, Punkt 6). Auslöser, es zu bauen: ein dritter Nutzer, oder der erste
Nutzer außerhalb der Organisation, der danach fragt. Bis dahin bleibt die Bedarfsdatei trotzdem Pflicht für die
Nutzer der Organisation: Sie legt fest, was gelesen wird, und ist die Grundlage, falls Punkt 5 kommt.

**6. Nutzer der Organisation kopieren den Leser** in ihr Repository, statt ihn aus dem Checkout von catalog
auszuführen. Das ändert ADR 0005, Punkt 8 („führen keinen Code von catalog aus“): Sie führen Code von catalog aus, aber
nur als Kopie, die in ihrem eigenen Repository durch einen Pull Request gegangen ist. Grund für die Kopie: Der
Export-Job von rag erzeugt am Ende ein Token, das pushen darf. Code, der im selben Job frisch aus einem anderen
Repository kommt, könnte vorher etwa einen Git-Hook ablegen, der das Token beim Push mitliest (deshalb ist schon der
Formwächter-Job aus rag #12 getrennt). Ein Test in der Prüfung ihrer Pull Requests stellt fest, dass die Kopie einer
Fassung auf `main` von catalog gleicht; der stündliche Lauf hängt nicht davon ab.

**7. Die Kopie behält ihre Lizenz Apache-2.0** (Entscheidung Bruno, 2026-12-20): Die ersten vier Zeilen bleiben, mit
SPDX-Zeile und Herkunft. In catalog ändert sich an der Lizenz nichts. Was Apache-2.0 vom Nutzer-Repository verlangt
(wahrscheinlich den Lizenztext, etwa `LICENSES/Apache-2.0.txt`, und Hinweise aus `NOTICE`), wird vor dem ersten
Kopieren nachgelesen und in der Durchsicht geprüft. Ebenso offen: was die Lizenz der Daten (CC BY-SA 4.0) für
abgeleitete Daten in einem MIT-Repository bedeutet; der Leser nennt die Lizenz, prüfen muss es der Nutzer.

**8. Neue Formate kommen in fester Reihenfolge** (Spezifikation, Abschnitt 10): erst lernt der Leser in catalog das
neue Format, dann werden die Kopien aktualisiert und jeder Nutzer zeigt in seinen Ergebnissen die Kennung eines Stands,
den der neue Leser gelesen hat, erst dann schreibt catalog das neue Format. Frühere Formate bleibt der Leser lesen können, weil frühere Stände in der
Geschichte bleiben.

## Folgen

- Leser, Bedarf und Kennung sind ein öffentlicher Vertrag. Eine Änderung, die einen bestehenden Leser falsch lesen oder
  ablehnen ließe, auch ein neues Feld, braucht einen neuen `format`-Wert.
- Ein neuer Nutzer schließt sich mit einer Datei in seinem eigenen Repository und einer Kopie des Lesers an; catalog
  ändert sich dafür nicht.
- Die Kennung ist das, was man später signieren würde (Plan „catalog unabhängig von GitHub“). Signaturen sind nicht
  Teil dieser Entscheidung.
- Windows-Nutzer können den Leser nicht verwenden. Kommt die Frage auf, braucht es einen eigenen Weg, der dieselben
  Zusagen hält.

## Verworfen

- **catalog schiebt Stände zu den Nutzern** (Anstoß oder Push): braucht in catalog ein Token mit Rechten auf andere
  Repositorys.
- **Jeder Nutzer schreibt seinen eigenen Leser:** Umsetzungen laufen auseinander.
- **Bedarf als Muster:** neue Dateien würden still mitgelesen.
- **Kennung nur über die Dateien** (ohne die Angaben von catalog): Eine berichtigte Angabe bliebe dann für Nutzer
  unsichtbar. Wer nur die Dateien vergleichen will, vergleicht ihre SHA-256.
- **Quelle im Bedarf:** nicht prüfbar, und ein Spiegel hätte jeden Bedarf ändern müssen.
- **Eine zweite Quelle oder Ordner je Quelle schon jetzt:** Es gibt eine Quelle. Eine Struktur für Quellen, die es noch
  nicht gibt, wäre geraten. Der Leser hängt nicht an Ordner oder Quelle; eine zweite Quelle bekommt einen eigenen Ordner
  und einen eigenen `format`-Wert.
