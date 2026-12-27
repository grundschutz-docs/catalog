# 0005: catalog gibt BSI-Stände frei und verteilt sie

Status: angenommen, 2026-12-20 (nach zwei unabhängigen Durchsichten)

## Kontext

Drei öffentliche Repositorys der Organisation lesen die Daten des BSI: catalog, die Website (`grundschutz-docs/docs`)
und die Daten für Sprachmodelle (`grundschutz-docs/rag`). Jedes liest den neuesten Stand des BSI und entscheidet für
sich, ob es ihm traut. Nur catalog hat einen Formwächter und zwei unabhängige Leser.

Am 18. Dezember 2026 hat das BSI die Form seiner Daten geändert (UUID als `id`, die lesbare Kennung in einem Prop).
Der Formwächter von catalog hat angehalten. Der Export von rag lief durch und schrieb zwei Tage lang falsche Daten,
jeder Lauf grün. rag #11 und #12 haben den Einzelfall behoben; #12 baut den Formwächter in den Export ein.

Die Ursache bleibt: Jedes Repository liest für sich und prüft für sich. Dazu kommen:

- **Ungleiche Stände.** Die Website pinnt den letzten BSI-Commit, der eine Eingabe änderte (`src/data/upstream.json`,
  heute `6f7bfa3`), catalog pinnt den Kopf (`conformance/bsi-head`, heute `6d4a2b8`), rag liest den neuesten. Heute ist
  der Inhalt gleich, aber nichts sorgt dafür.
- **Halbfertige Stände.** Zweimal kam beim BSI der Katalog wenige Minuten vor den passenden Namensraum-Dateien
  (`93fbe83` am 23. November, `91e640d` am 18. Dezember 2026). Die täglichen Läufe haben diese Minuten nie getroffen.
  Das ist Glück. Der Stand vom 23. November besteht Formwächter und Leser: Form und Bytes allein erkennen ihn nicht.
- **Ungeprüfte Eingaben.** Website und rag lesen auch die Mapping-Datei (altes Kompendium zu Grundschutz++); der
  Formwächter prüft sie nicht. Sie änderte sich am 27. Juli, 8. Dezember und 18. Dezember 2026. Das Änderungsprotokoll
  der Website liest außerdem frühere Stände aus der Historie des BSI-Repositorys.
- **Angriffsfläche in jedem Leser.** Wer beim BSI liest, muss sich gegen Commits aus Forks, umgeschriebene Historie,
  Symlinks und Zwischenspeicher selbst schützen, in jedem Repository aufs Neue.

`conformance/bsi-head` wurde seit seiner Einführung am 19. Dezember nie bewegt. Einen Ablauf, mit dem ein neuer
BSI-Stand angenommen wird, gibt es noch nicht.

## Entscheidung

**1. catalog ist die einzige Stelle, die beim BSI liest.** Website und rag lesen die Daten des BSI nur noch aus
catalog, in genau den Bytes, die catalog geprüft hat. Sie berühren das Repository des BSI nicht mehr.

**2. Eine Freigabe ist ein Commit auf `main` von catalog**, der den Ordner `conformance/states/freigabe/` ändert. Darin:

- die Eingabedateien eines BSI-Stands unter ihrem Pfad beim BSI: der Katalog, jede Datei des Namensraum-Ordners, die
  Mapping-Datei;
- `freigabe.json`: BSI-Commit, sein Datum beim BSI, `fb1`, ob der Stand vollständig ist, und je Datei Pfad, Größe,
  Git-Blob-ID beim BSI und SHA-256. Die SHA-256 ist eine Auskunft für Leser außerhalb von Git, kein Schutz: Sie liegt im
  selben Commit wie die Datei.

Derselbe Commit zieht `accepted-form.json`, die Testvektoren und `expected-stops` nach. Eine Freigabe ist damit
unteilbar: alles oder nichts. Sie entsteht nur durch einen Pull Request, den ein Mensch merged. `conformance/bsi-head`
geht in `freigabe.json` auf. Die Historie des Ordners ist die Liste der freigegebenen Stände.

**3. Was catalog vor einer Freigabe prüft** (CI, Pflicht-Check):

- Der BSI-Commit der **neuen** Freigabe ist von `main` des BSI erreichbar (`git merge-base --is-ancestor` nach vollem
  Abruf), und er ist ein Nachfahre des zuletzt freigegebenen. Ein Commit aus einem Fork und eine ältere Freigabe nach
  einer neueren werden so abgewiesen. Frühere Freigaben werden nicht erneut gegen das BSI geprüft; sie liegen in catalog.
- Jede Datei im Ordner hat genau die Blob-ID, die der Baum des BSI-Commits für ihren Pfad nennt, und dort den Modus
  `100644`. Symlinks (`120000`), Submodule (`160000`) und Unterordner (`040000`) im Namensraum-Ordner halten an.
  Dateinamen werden mit `-z` gelesen; höchstens 64 Dateien, Größengrenzen wie in Formwächter und Lesern.
- Formwächter ruhig, beide Leser byte-gleich, Prüfstand mit seinen erwarteten Ergebnissen.
- **Ruhefrist:** Vorgeschlagen wird nur ein BSI-Commit, nach dem seit mindestens 12 Stunden keine Eingabedatei mehr
  geändert wurde, und nur der neueste. Halbfertige Stände entstanden bisher in Minuten; eine Frist erkennt sie, wo Form
  und Bytes es nicht tun.
- Ehrlich dazu: Die Testvektoren und `freigabe.json` schreibt derselbe Lauf, ihr Vergleich ist kein zweiter Beweis.
  Unabhängig sind nur die beiden Leser und der Abgleich mit dem Baum des BSI.

**4. Der Nachlauf spielt nur freigegebene Stände ab**, aus der Historie von `conformance/states/freigabe/`, nicht mehr
aus der Historie des BSI. Ein übersprungener Zwischenstand (halbfertig, oder mehrere Commits an einem Tag) kann catalog
damit nicht dauerhaft rot machen. Schreibt das BSI seine Historie um, bleibt alles Freigegebene lesbar, weil es in
catalog liegt.

**5. Rückwirkend** werden alle 20 bisherigen Stände seit dem 27. Juli 2026 so übernommen, wie sie waren, je Stand ein
Commit, ohne die Historie umzuschreiben. Die beiden halbfertigen (`93fbe83`, `91e640d`) bleiben drin und tragen in
`freigabe.json` „nicht vollständig“. So bleiben Release v0.1.0, die Testvektoren, `expected-stops` und das
Änderungsprotokoll der Website gültig. Das Datum eines Stands kommt aus `freigabe.json`, nicht aus dem Datum des
Commits in catalog. Künftig gibt die Ruhefrist keine halbfertigen Stände mehr frei.

**6. Regelmäßig prüft catalog den neuesten Stand des BSI** (Zeitplan und von Hand; anfangs täglich, seit dem Nachtrag
vom 2026-12-20, zweiter Teil, stündlich), in zwei getrennten Jobs:

- Job „prüfen“ (nur Leserechte, ohne Token der App): liest den BSI-Stand, prüft wie in Punkt 3 und schreibt ein kleines
  Ergebnis als Artefakt: Urteil, BSI-Commit, Blob-IDs, Haltegründe, Auskunft für den Pull Request.
- Job „melden“ (Token der App): lädt nur das Artefakt desselben Laufs, prüft Größe und Schema, holt die Dateien selbst
  beim BSI nach Blob-ID (`git cat-file`, ohne sie zu lesen oder zu deuten) und stellt sie in den Pull Request. Was er
  aus dem Artefakt in Text übernimmt, entschärft er (Punkt 7). Die CI des Pull Requests prüft alles erneut (Punkt 3).
  Je nach Ergebnis:
  - keine Eingabe geändert: nichts;
  - alles ruhig und Ruhefrist vorbei: ein Pull Request „BSI-Stand <Datum> freigeben“ auf einem **eigenen Zweig je
    BSI-Commit**. Ein Zweig wird nie überschrieben; ein neuerer Stand bekommt einen neuen Zweig, der ältere Pull Request
    verweist auf ihn und bleibt offen, bis ein Mensch ihn schließt;
  - Formwächter hält an, Leser weichen ab oder **die Mapping-Datei hat sich geändert**: kein Pull Request, sondern ein
    Issue mit den Gründen. Eine neue Form nimmt ein Mensch von Hand an (ADR 0004). Die Mapping-Datei hat noch keine
    Formprüfung; bis sie eine hat, wird jede Änderung von Hand geprüft (geändert durch ADR 0007: sie hat eine, und nur
    eine neue Form, ein Widerspruch oder ein Verweis ins Leere hält noch an);
  - liegt ein neuer vollständiger Stand seit **7 Tagen** ohne Freigabe vor: ein Issue, damit niemand still veraltet.
  - Issues werden nicht doppelt geöffnet: ein offenes Issue je Grund bekommt einen Kommentar, wenn sich der Grund
    ändert, und wird beim nächsten freigegebenen Stand geschlossen (wie beim täglichen Abgleich der Website).
- **Lebenszeichen:** GitHub schaltet Zeitpläne in öffentlichen Repositorys nach 60 Tagen ohne Aktivität ab. Website und
  rag prüfen deshalb in ihrem täglichen Lauf über die API, wann der Lauf von catalog zuletzt erfolgreich war, und
  melden ein Issue, wenn das länger als drei Tage her ist. Die Leser wachen über die Schleuse.

**7. Der Pull Request ist eine Auskunft, kein Knopf.** Aus den beiden Faktenbüchern nennt er neue, entfernte und
umnummerierte Anforderungen (nach UUID), geänderte Pflichtgrade, und für jede Anforderung mit geändertem Text einen
Wort-Diff. Er markiert auffällige Änderungen: starke Längenänderung, Links, Imperative an Leser („ignoriere“,
„antworte“, „du bist“). Werte aus den BSI-Daten stehen nur in Code-Blöcken, `@` und Steuerzeichen entschärft, Länge
begrenzt. Die Prüfung öffentlicher Texte (`public-text`) gilt eigenen Texten; die BSI-Dateien in
`conformance/states/freigabe/` und die Zitate aus BSI-Texten im Pull Request nimmt sie aus, sonst hielte ein Wort im
BSI-Text jede Freigabe an.

**8. Wer liest, liest aus catalog.** Website und rag checken catalog an einem Commit aus (nicht über
raw.githubusercontent.com, das Antworten zwischenspeichert) und prüfen, dass er von `main` von catalog erreichbar ist.
Sie lesen nur Dateien, die in `freigabe.json` stehen, und führen keinen Code von catalog aus (geändert durch ADR 0006,
Punkt 6: den Leser von catalog als geprüfte Kopie im eigenen Repository). Die Website hält den
catalog-Commit in ihrem Sync-Pull-Request fest (wie heute den BSI-Commit in `upstream.json`), rag nennt ihn in den
Daten. Der Formwächter-Job aus rag #12 entfällt dann. `.gitattributes` in catalog setzt
`conformance/states/freigabe/** -text`, damit kein Zeilenende-Filter die Bytes ändert.

**9. Eigene App für catalog.** Die Freigabe-PRs öffnet eine eigene GitHub-App (Rechte: `contents` und
`pull_requests`, nur auf catalog installiert), nicht die Sync-App von Website und rag. Ihr Schlüssel liegt in einer
geschützten Umgebung von catalog, die nur Läufe auf `main` nutzen dürfen (Zeitplan und `workflow_dispatch` ohne
Eingaben). Sie hat keine Ausnahme vom Schutz von `main`, und nur sie darf auf Zweige `freigabe/*` pushen. Ein Leck in
Website oder rag gibt damit keine Rechte an der Schleuse.

Bewusst **nicht**: „der letzte Push muss bestätigt sein“. Die Organisation hat einen Menschen; diese Regel würde jeden
Pull Request sperren, den er selbst schreibt (Notweg, Annahme einer neuen Form, gewöhnliche Änderungen). Gegen einen
Pull Request, der sich während des Lesens ändert, schützen stattdessen die nie überschriebenen Zweige je BSI-Commit und
die Prüfung der Blob-IDs.

**10. Notweg.** Hat die Schleuse selbst einen Fehler, oder hält sie wegen der Mapping-Datei an, schreibt ein Mensch
eine Freigabe von Hand: ein Skript in catalog erzeugt denselben Commit wie der tägliche Lauf, der Mensch öffnet den
Pull Request selbst und merged ihn. Die Pflicht-Checks aus Punkt 3 gelten auch dann.

## Angriffe und was sie abwehrt

| Angriff | Abwehr |
|---|---|
| Commit aus einem **Fork** des BSI-Repositorys, über die Adresse des Originals ausgeliefert | Nur catalog liest beim BSI; Pflicht-Check „von `main` des BSI erreichbar“ |
| BSI **schreibt seine Historie um** | Freigegebene Bytes liegen in catalog; der Nachlauf liest sie dort. Ein neuer Stand nach dem Umschreiben wird wie jeder andere geprüft |
| **Symlink, Submodul, Unterordner, seltsame Dateinamen** im Namensraum-Ordner, viele Dateien | Nur Modus `100644`, Abgleich der Blob-IDs mit dem Baum, `-z`, Obergrenze für die Zahl der Dateien |
| **Halbfertiger Stand** | Ruhefrist von 12 Stunden. Form und Bytes erkennen ihn nicht immer: Der Stand vom 23. November bestand Formwächter und Leser |
| **Andere Bytes beim Leser** (Zwischenspeicher, Prüfen und Lesen zu verschiedenen Zeiten, Zeilenende-Filter) | Leser lesen aus einem Commit von catalog, den sie auf Erreichbarkeit von `main` prüfen und festhalten; Git prüft die Bytes beim Auschecken; `-text` in `.gitattributes`. Eine Prüfsumme im selben Commit schützt nicht zusätzlich |
| **Commit aus einem Fork von catalog**, einem Leser als „catalog“ untergeschoben | Leser prüfen, dass der Commit von `main` von catalog erreichbar ist |
| **Inhalt in der angenommenen Form** ist falsch oder bösartig | Wort-Diff und Markierungen im Pull Request, ein Mensch liest vor dem Merge. Das schützt **nicht** sicher vor einem geschickt formulierten Satz. Unsichtbare Zeichen, auch die Tag-Zeichen U+E0000 bis U+E007F, hält das Zeichenprofil an (ADR 0004). rag muss Texte Sprachmodellen ausdrücklich als Daten übergeben, nicht als Anweisung |
| **Schreibzugriff auf `main` von catalog** | Nur über Pull Request, Pflicht-Checks auch für Admins, kein Force-Push, lineare Historie (alles heute in Kraft). Wer `main` ändern kann, steuert alle Leser; dagegen hilft nur dieser Schutz und ein Mensch, der liest |
| Der Pull Request **ändert sich, während jemand liest** | Eigener Zweig je BSI-Commit, der nie überschrieben wird; nur die App darf auf `freigabe/*` pushen |
| **Leck in Website oder rag** (Schlüssel der Sync-App) | Eigene App für catalog, Schlüssel in geschützter Umgebung, keine Ausnahme vom Schutz |
| **Token neben BSI-Daten** | Job „prüfen“ ohne Token der App. Job „melden“ deutet keine BSI-Daten: Er prüft Größe und Schema des Artefakts aus demselben Lauf und holt Dateien nur nach Blob-ID. Ein manipuliertes Urteil kann einen Pull Request öffnen, aber nicht mergen; dessen CI prüft neu |
| **Markdown in BSI-Daten** im Pull Request (Erwähnungen, Links, Bilder) | Nur Code-Blöcke, `@` und Steuerzeichen entschärft, Länge begrenzt |
| **Workflow-Injektion** über Titel, Zweignamen, Eingaben von `workflow_dispatch` oder BSI-Texte | Werte nur über Umgebungsvariablen, nie in `${{ }}` im Skript; `workflow_dispatch` ohne Eingaben; Zweignamen aus dem Commit gebildet und geprüft |
| **Abhängigkeiten im Build**: Actions sind auf Commit gepinnt, aber `setup-go` und `setup-python` laden Compiler und Interpreter ohne Prüfsumme nach; Dependabot öffnet Pull Requests | Bleibt ein Restrisiko, wie heute in allen Repositorys. Dependabot-PRs gehen durch dieselben Pflicht-Checks und einen Menschen |
| **Niemand merged** | Issue nach 7 Tagen; die Website nennt ohnehin den Stand, den sie zeigt |
| **Zeitplan abgeschaltet** (GitHub nach 60 Tagen ohne Aktivität) | Website und rag prüfen täglich das Alter des letzten erfolgreichen Laufs von catalog |
| **Ein Wort aus der Sperrliste im BSI-Text** hält die Prüfung öffentlicher Texte an | Die Prüfung nimmt BSI-Dateien und Zitate aus |
| **Fehler in der Schleuse** hält alles an | Sicheres Ende (alle bleiben auf dem letzten freigegebenen Stand) und Notweg (Punkt 10) |

## Alternativen

- **Formwächter in jedem Repository** (so wie rag #12). Abgelehnt: drei Stellen statt einer, fremder Code in jedem
  Workflow, und die Repositorys können verschiedene Stände lesen.
- **Freigabe als Commit-Zeiger, Leser holen beim BSI und prüfen Prüfsummen** (Fassung 1 dieses ADR). Abgelehnt nach der
  Durchsicht: Jeder Leser bräuchte die Abwehr gegen Forks, Symlinks, umgeschriebene Historie und Zwischenspeicher, und
  übersprungene Zwischenstände hätten den Nachlauf von catalog dauerhaft rot gemacht.
- **Eigener Zweig `freigabe` statt eines Ordners auf `main`.** Abgelehnt: Freigabe, angenommene Form und Testvektoren
  lägen auf zwei Zweigen und könnten auseinanderlaufen; zwei Schutzregeln statt einer.
- **Eigenes Daten-Repository.** Abgelehnt: zweite Stelle für Regeln und Schutz, und Freigabe und Prüfung wären wieder
  getrennt.
- **Freigaben automatisch mergen.** Abgelehnt: Ruhig heißt nur „gleiche Form“. Ob sich der Inhalt so ändern durfte,
  prüft keine Maschine.
- **Freigaben als Release.** Abgelehnt: Releases sind unveränderlich und bündeln Faktenbücher (ADR 0003); eine Freigabe
  soll schnell entstehen. Releases bauen künftig aus freigegebenen Ständen.

## Belege und Grenzen

- Gemessen an der Historie des BSI bis `6d4a2b8`: 97 Commits, davon 20, die eine Eingabe ändern (Katalog, Namensräume
  oder Mapping-Datei). Die Ruhefrist von 12 Stunden hätte 7 davon zurückgehalten: die beiden halbfertigen und fünf, auf
  die das BSI innerhalb von Minuten bis einer Stunde den nächsten Commit folgen ließ. Vorgeschlagen worden wären 13
  Stände. An den 12 Übergängen hätte der Formwächter dreimal angehalten (13. August, 1. Oktober, 18. Dezember 2026), die
  Mapping-Datei einmal (8. Dezember); acht Pull Requests.
- Größe eines Stands: Katalog 6,0 MB, Mapping-Datei 1,4 MB, 17 Namensraum-Dateien zusammen 0,3 MB, alle mit Modus
  `100644`. Die ganze Historie des BSI-Repositorys ist gepackt 7,5 MiB groß; Git komprimiert die Fassungen gut.
- Der Schutz von `main` in catalog heute: Pull Request Pflicht, Pflicht-Checks auch für Admins, kein Force-Push,
  lineare Historie; null nötige Bestätigungen. Einziges Mitglied der Organisation ist der Inhaber.
- Lizenz, offen für den Inhaber des Repositorys vor der Umsetzung (nichts davon wird ohne ihn geändert): `REUSE.toml`
  ordnet `conformance/states/**` dem BSI unter CC BY-SA 4.0 zu, also auch `freigabe/`, aber heute schon zu weit, denn
  `accepted-form.json` und `expected-stops` sind eigene Dateien. `NOTICE` beschreibt die Daten als umgeformt und Texte
  als Prüfsummen ersetzt; unveränderte Kopien passen nicht zu diesem Satz. CC BY-SA verlangt die Angabe, ob etwas
  verändert wurde. Die Lizenz- und Hinweisdateien des BSI-Repositorys werden nicht mitkopiert.
- Dass GitHub Commits aus Forks über die Adresse des Originals ausliefert, ist öffentlich beschrieben („imposter
  commits“), hier aber nicht selbst nachgestellt. Die Abwehr hängt nicht davon ab, ob es zutrifft.
- Diese Entscheidung prüft Form und Bytes, nicht die Richtigkeit der Inhalte.

## Folgen

- catalog ist der einzige Ort, an dem ein BSI-Stand angenommen wird. Hält catalog an, bleiben alle auf dem letzten
  freigegebenen Stand.
- Ein neuer BSI-Stand erscheint auf der Website und in rag erst nach dem Merge in catalog: ein Klick, wenn das BSI
  etwas ändert, in der Historie etwa alle ein bis zwei Wochen.
- Die Fingerabdrücke der Haltegründe im Prüfstand dürfen sich nicht mit jeder Inhaltsänderung verschieben. Zahlen wie
  „present in 656 of 657“ werden vor dem Hashen durch Platzhalter ersetzt.
- Die Website baut ihr Änderungsprotokoll aus der Historie von `conformance/states/freigabe/`, nicht mehr aus der des
  BSI, mit dem Datum aus `freigabe.json`; die Einträge behalten ihre BSI-Commits, weil alle 20 Stände übernommen werden.
- rag: Freigabe lesen statt BSI, Fehlschlag als Issue melden (wie die Website), das Token erst im Schritt erzeugen, der
  pusht (heute entsteht es vor dem Export im selben Job), Lebenszeichen von catalog prüfen. Der Job aus rag #12 entfällt.
- catalog: `go.yml` und `release.yml` lesen heute `conformance/bsi-head` und den BSI-Klon; sie lesen künftig
  `freigabe.json` und den Ordner. Die Prüfung öffentlicher Texte nimmt `conformance/states/freigabe/` aus.
- Die Mapping-Datei braucht eine Formprüfung; bis dahin hält jede Änderung an.
- Umsetzung in dieser Reihenfolge, jeweils mit Gegenprobe und unabhängiger Durchsicht: catalog (Ordner, Prüfungen,
  Rückwirkung, täglicher Lauf), dann rag, dann die Website.

## Nachtrag, 2026-12-20 (Umsetzung von Punkt 6)

- **Kandidat ist der neueste Commit auf der Hauptlinie (`--first-parent`) von `main` des BSI**, der eine Eingabe
  ändert, meist ein Merge. Gemessen: Die 13 rückwirkend übernommenen Stände mit erfüllter Ruhefrist haben genau die
  Eingaben dieser 13 Merges; die sieben ohne waren Commits auf Arbeitszweigen, deren Eingaben nie die von `main`
  waren. Die Ruhefrist bleibt als zweite Sicherung. Freigegeben wird nur, wenn sich die Eingaben vom freigegebenen
  Stand unterscheiden.
- **Übergabe zwischen den Jobs als Git-Bundle**, nicht als Abruf nach Blob-ID und nicht als Patch: Ein Text-Patch
  verlor in einer Probe die Wagenrückläufe der CSV-Dateien des BSI. Der Job „melden“ nimmt den Commit aus dem Bundle
  nur, wenn er genau einen Elternteil hat, direkt auf `main` sitzt und nichts außer dem freigegebenen Stand, der
  angenommenen Form und den Testvektoren ändert (ohne Umbenennungserkennung).
- **Den Kommentar mit den BSI-Texten** schreibt das Token des Laufs (`issues: write`), nicht die App; die App braucht
  dafür keine weiteren Rechte.
- **Jeder Fehler wird gemeldet:** Scheitert ein Schritt nach der Entscheidung, ist das ein eigener Halt; scheitert der
  Job „prüfen“ ganz, meldet „melden“ das als Issue. Ein Zweig ohne offenen Pull Request ergibt ein Issue statt eines
  stillen Stillstands.

## Nachtrag, 2026-12-20, zweiter Teil (Reaktionszeit)

- **Ruhefrist 1 Stunde statt 12** für BSI-Commits ab 2026-12-21T00:00:00Z; ältere Commits behalten 12 Stunden, so
  bleiben alle festgehaltenen Stände unverändert gültig. Grund ist eine Messung: Auf der Hauptlinie von `main` des BSI
  lagen zwischen zwei Änderungen der Eingaben mindestens 64 Stunden (13 Änderungen bis 18.12.2026). Alle Stände, die
  innerhalb von Minuten abgelöst wurden, waren Commits auf Arbeitszweigen, und die nimmt die Schleuse seit dem ersten
  Teil dieses Nachtrags nicht mehr. Die 12 Stunden stammten aus der Zeit vor dieser Erkenntnis und wären nur noch
  Wartezeit gewesen. Die eine Stunde bleibt als Sicherung gegen einen Merge, den das BSI sofort berichtigt.
- **Bewusst getragenes Risiko:** Am 13.08.2026 folgte auf einen Commit eines Arbeitszweigs nach 62 Minuten eine
  Berichtigung. Käme so etwas auf der Hauptlinie vor, läge es knapp außerhalb der Stunde. Die Schleuse böte dann
  einen zweiten Freigabe-PR an, und der Mensch, der freigibt, sieht beide.
- **Zwei Merges hintereinander:** Die Felder der Ruhefrist sehen nur Commits, keine Merges (das galt schon vorher, mit
  12 Stunden fiel es nicht ins Gewicht). Der neueste freigegebene Stand wird deshalb zusätzlich gegen die Hauptlinie
  geprüft: Kein Commit dort darf innerhalb der Ruhefrist andere Eingaben haben. Gefunden in der unabhängigen
  Durchsicht dieses Nachtrags. Die zweite Durchsicht fand, dass die erste Umsetzung bei Commits mitten in einem Zweig
  (7 der 20 Stände, auch dem neuesten) nichts prüfte; jetzt werden die Nachfahren des Commits mit der Hauptlinie
  geschnitten, ein Test mit Gegenprobe hält das fest.
- **Der Kandidat ist der Commit, seit dem die Eingaben auf `main` so sind wie an der Spitze.** Beide Wege entlang der
  Hauptlinie listen Commits ohne Pfadfilter und vergleichen die Eingaben selbst: Mit Pfadfilter lässt Git einen
  Merge weg, der einem seiner Eltern gleicht, auch mit `--full-history` (gemessen mit git 2.54). An allen 20 Commits
  der Hauptlinie seit dem ersten Stand trifft der neue Weg dieselbe Entscheidung wie der alte.
- **Der Lauf ist stündlich** (Minute 17) statt täglich. Ein Lauf ohne neuen Stand hält kein Token und endet nach etwa
  einer Minute. Liegt für den Kandidaten schon ein Freigabe-Zweig vor, lautet das Urteil „offen“: Die Prüfkette läuft
  nicht erneut, der Lauf kümmert sich nur um den wartenden Pull Request. Ein Halt wird einmal je Grund kommentiert
  (Schlüssel ohne Zahlen, Pfade und Wagenrückläufe); ein Lauf ohne Halt („nichts“ oder „offen“) schließt das Issue.
- **Warum:** Zwischen einer Änderung beim BSI und der Website lagen bisher bis zu drei Tagestakte (Schleuse, Sync,
  Export) und eine Ruhefrist von 12 Stunden, im ungünstigsten Fall zwei bis drei Tage. Mit diesem Nachtrag liegt der
  Freigabe-Pull-Request etwa ein bis zwei Stunden nach dem Merge beim BSI vor; die Prüfung durch einen Menschen
  bleibt. Website und rag fragen künftig ebenfalls stündlich nach einem neuen freigegebenen Stand (Etappen 3 und 4).

## Nachtrag, 2026-12-27 (Schlüssel eines Halts)

- **Der Schlüssel lässt nicht mehr alle Zahlen weg**, wie es der Nachtrag vom 2026-12-20, zweiter Teil, beschreibt.
  So hatten verschiedene Gründe denselben Schlüssel, zum Beispiel `char=U+2013` und `char=U+2060` oder zwei
  OSCAL-Versionen, und der neue Grund erschien nicht im offenen Issue. Angehalten hat die Schleuse trotzdem.
- `scripts/halt_key.py` ersetzt nur noch, was sich ohne neuen Grund ändert: Minuten, temporäre Pfade, die Uhrzeiten im
  Kopf von `diff -u` und Zählungen wie „present in 656 of 657“. Kommt später eine andere veränderliche Angabe hinzu,
  kommentiert die Schleuse bei jedem Lauf. Das fällt auf und lässt sich beheben; ein verschluckter Grund fällt nicht auf.

## Nachtrag, 2026-12-27, zweiter Teil (Freigabe von Hand)

- **Der Notweg aus Punkt 10 ist dasselbe Skript wie im Lauf**, `scripts/freigabe-vorschlag.sh`, mit
  `ACCEPT_HALT=<BSI-Commit>`. Die Zusage gilt für genau einen Stand und nur für `halt-form` und `halt-mapping`. Ist beim
  BSI inzwischen ein neuerer Stand der neueste, bricht das Skript ab. Alle anderen Prüfungen halten weiter an.
- **Ausnahme Prüfstand:** Eine neue Form darf seine Ergebnisse verschieben. Das Skript legt die Unterschiede zur Durchsicht
  bereit; der Pflicht-Check des Pull Requests bleibt rot, bis ein Mensch sie geklärt hat.
- **Der Lauf auf GitHub setzt die Zusage nie.** Der Job „melden“ lehnt einen solchen Commit außerdem ab, wenn er
  `expected-stops` ändert. Den Commit macht der Mensch mit seiner eigenen Git-Identität, nicht die App.
- Die Anleitung steht in `docs/releasing-by-hand.md`.

## Nachtrag, 2026-12-27, dritter Teil (alle Gründe eines Halts)

- **Ändert sich die Mapping-Datei, läuft der Formwächter trotzdem**, und das Issue nennt seine Gründe mit. Bisher
  endete der Lauf vorher. Am 18. Dezember 2026 hatten sich beide geändert, das Issue hätte aber nur die Mapping-Datei
  genannt (gefunden bei der Probe der Freigabe von Hand). Angehalten wird wie zuvor bei jeder Änderung der Mapping-Datei.
- Gibt es den Freigabe-Zweig zu diesem Stand schon, lautet das Urteil auch nach einem `halt-mapping` „offen“.

## Nachtrag, 2026-12-27, vierter Teil (Takt und wartende Pull Requests)

- **Der Lauf ist stündlich geplant, aber nicht stündlich.** 27 geplante Läufe vom 20. bis 27. Dezember 2026 lagen 3,8
  bis 9,6 Stunden auseinander, im Median 6,6: GitHub lässt geplante Läufe aus. Die „ein bis zwei Stunden“ im Nachtrag vom
  2026-12-20, zweiter Teil, stimmen deshalb nicht; bis zum Freigabe-Pull-Request können etwa zehn Stunden vergehen. Eilt
  es, startet ein Mensch den Lauf von Hand. Ein Auslöser außerhalb von GitHub wäre pünktlicher, bräuchte aber ein
  weiteres Token an einer weiteren Stelle; dafür ist es heute nicht dringend genug.
- **Der ältere Freigabe-Pull-Request verweist auf den neueren** (Punkt 6), jetzt auch in der Umsetzung.
- **Ein Freigabe-Pull-Request mit Konflikt ergibt ein Issue.** Wird der ältere zuerst gemergt, passt der neuere nicht mehr
  auf `main`. Die Schleuse baut ihn nicht selbst neu, weil Freigabe-Zweige nie überschrieben werden: Ein Mensch schließt
  ihn und löscht den Zweig, der nächste Lauf bereitet den Stand neu vor.
- Das alles steht in `scripts/freigabe-prs.sh` mit eigenen Tests statt doppelt im Workflow.
- **Schutz der Zweige `freigabe/**`** (Punkt 9), seit heute eingerichtet, vorher fehlte er. Zwei Regelsätze in den
  Einstellungen des Repositorys: Anlegen dürfen nur die App und Admins, ändern (auch mit Force-Push) nur Admins. Die App
  kann einen angelegten Zweig also nicht mehr ändern. Abweichend von Punkt 9 dürfen Admins beides, weil eine Freigabe
  von Hand einen zweiten Commit brauchen kann. Löschen bleibt frei, das braucht der Ablauf bei einem Konflikt.
