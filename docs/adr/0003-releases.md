# 0003: Releases

Status: angenommen, 2026-12-19

## Kontext

Nach [ADR 0001](0001-zweck-und-grenzen.md) liefert dieses Repository eine geprüfte, versionierte Datengrundlage. Nach
[ADR 0002](0002-faktenbuch-v1.md) gibt es dafür ein Faktenbuch je BSI-Stand, und zwei unabhängige Leser erzeugen es
Byte für Byte gleich. Bisher entsteht es aber nur in der CI und wird danach verworfen. Wer es nutzen will, muss es
selbst erzeugen.

Ein Release soll das ändern. Weil andere Anwendungen sich darauf verlassen, muss festgelegt sein, was ein Release
enthält, wie es heißt, wann es entsteht, wer es auslöst und wie man prüft, dass es echt ist. Ein Release, das sich
nicht prüfen lässt, ist schlechter als keines.

Gemessen an den 20 BSI-Ständen bis `6d4a2b8`: Alle Faktenbücher zusammen sind 25 MB groß, komprimiert 7,2 MB, eines
allein komprimiert 0,4 MB. Mehrere aufeinanderfolgende Stände haben byte-gleiche Faktenbücher, weil das BSI dort nur
Dinge geändert hat, die kein Fakt sind.

## Entscheidung

**1. Erst öffentlich, dann Releases.** Artifact Attestations (Punkt 8) gibt es für private Repositorys nur mit GitHub
Enterprise Cloud. Releases entstehen deshalb erst, wenn dieses Repository öffentlich ist; vorher gibt es kein Release,
auch kein Probe-Release. Der Workflow lässt sich vorher in einem Modus erproben, der nur rechnet und prüft, aber nichts
veröffentlicht.

**2. Inhalt.** Ein Release enthält:
- je BSI-Stand das Faktenbuch, komprimiert: `faktenbuch-<commit>.jsonl.gz`, `<commit>` sind die ersten 12 Zeichen des
  BSI-Commits. Stände mit byte-gleichem Faktenbuch bekommen trotzdem je eine eigene Datei;
- `MANIFEST.json`: Version des Releases, Version der Spezifikation, Commit dieses Repositorys, und je Stand der volle
  BSI-Commit, sein Datum, `fb1`, Dateiname, und SHA-256 und Größe der entpackten und der komprimierten Datei;
- `NOTICE` und `LICENSES/CC-BY-SA-4.0.txt`: Herkunft (BSI), Lizenz mit URI, und was hier verändert wurde.

Sichten wie die Katalogdatei oder die RAG-Datei gehören nicht in die ersten Releases. Sie kommen erst, wenn eine
Anwendung sie liest (ADR 0001, „keine Sicht ohne Nutzer“).

**3. Maßgeblich ist die entpackte Datei.** gzip ist nicht über Implementierungen hinweg reproduzierbar (Kopf, Kompressionsgrad,
Implementierung). Verbindlich sind die SHA-256 der entpackten Datei und `fb1`; die Prüfsumme der `.gz`-Datei sichert nur
die Übertragung. Komprimiert wird ohne Dateinamen und Zeitstempel im Kopf.

**4. Versionen nach SemVer, Tag ohne Build-Metadaten.**
- Ab 1.0.0: MAJOR bei einem Bruch, MINOR bei einem neuen BSI-Stand oder einer neuen Datei, PATCH bei einer Korrektur,
  die kein Faktenbuch und kein Feld berührt (etwa ein Tippfehler in `NOTICE`).
- **Ein Bruch** ist: eine neue Fassung der Spezifikation; jede Änderung an einem schon veröffentlichten Faktenbuch, auch
  als Korrektur eines Leserfehlers; ein Stand, der wegfällt (etwa weil das BSI seine Historie umschreibt); ein Feld,
  das aus dem Manifest entfällt oder seine Bedeutung ändert.
- **Vor 1.0.0** erhöht ein Bruch die MINOR-Stelle, alles andere die PATCH-Stelle. Der Aufbau eines Releases darf sich bis
  1.0.0 noch ändern; die Faktenbücher folgen von Anfang an der verbindlichen Spezifikation.
- Der Tag heißt `vX.Y.Z`, ohne `+`. Datum und Commit des neuesten BSI-Stands (`bsi.20261218.6f7bfa3b7ff1`, der Commit,
  der zuletzt eine Eingabe geändert hat, nicht der Kopf des BSI-Repositorys) stehen im Titel und im Manifest.
- Der Workflow bricht ab, wenn es den Tag schon gibt oder die Version nicht größer ist als die letzte.
- Gilt im Übergang zu einer neuen Spezifikation `fb1` neben `fb2` (ADR 0002, Punkt 11), enthält das Release beide
  Faktenbücher je Stand und beide Fingerabdrücke.

**5. Ein Release entsteht nur, wenn alles übereinstimmt.** Der Rechen-Job prüft vor dem Veröffentlichen: Der
Formwächter hält bei keinem Stand an, den ein Mensch nicht angenommen hat; beide Leser schreiben für jeden Stand Byte
für Byte dasselbe Faktenbuch; `fb1` und Prüfsummen stimmen mit `conformance/states/factbook-vectors` überein; der
Differenztest besteht.

**6. Ein Mensch löst aus, nur auf `main`.** Ein Release wird von Hand gestartet, nicht durch einen Merge. Der Workflow
bricht ab, wenn er nicht auf `refs/heads/main` läuft. Weil jemand mit Schreibrecht eine geänderte Kopie des Workflows
von einem anderen Zweig starten könnte, läuft der Veröffentlichungs-Job im Environment `release`, das nur `main`
erlaubt und die Freigabe durch einen Menschen verlangt. Tag und Release zeigen auf genau den Commit, an dem gerechnet
wurde, nicht auf den dann aktuellen Kopf von `main`; nach dem Veröffentlichen prüft der Workflow das. Ein neuer BSI-Stand kommt vorher über einen eigenen, geprüften
Pull Request ins Repository (neuer `conformance/bsi-head`, neue Testvektoren; seit dem Nachtrag vom 2026-12-20 über
die Schleuse aus ADR 0005).

**7. Rechnen, Prüfen und Veröffentlichen sind getrennt.**
- Der Rechen-Job hat nur Leserechte und erzeugt die Dateien samt Manifest.
- Der Veröffentlichungs-Job übernimmt nur diese Dateien, prüft sie aber selbst noch einmal: SHA-256 jeder Datei gegen
  das Manifest, `fb1` gegen die Testvektoren am gerechneten Commit. Nur er hat Schreibrechte (`contents: write`,
  `id-token: write`, `attestations: write`).
- Gibt es zu der Version schon ein Release, einen Entwurf oder einen Tag, bricht er vor jeder Änderung ab.
- Er legt zuerst ein Release als **Entwurf** an, lädt alle Dateien hoch, prüft sie dort gegen das Manifest und
  veröffentlicht erst dann. Ein Entwurf ist noch kein Release; scheitert ein Schritt, löscht der Workflow seinen Entwurf
  selbst, und ein neuer Lauf mit derselben Version ist möglich. Erst das Veröffentlichen ist endgültig.
- Attestiert wird vor dem Entwurf. Scheitert der Lauf danach, gibt es Attestations für Dateien, die nie veröffentlicht
  wurden; das ist unschädlich, weil dieselben Bytes bei einem neuen Lauf wieder entstehen.
- Lieferkette: nur GitHub-gehostete Runner, Actions auf Commit festgelegt, `persist-credentials: false`, kein Cache.

**8. Herkunft prüfbar.** Jede Datei bekommt eine GitHub Artifact Attestation. Wer ein Release nutzt, kann auf drei Wegen
prüfen:
1. `manifest verify -dir <release>` (aus diesem Repository): prüft das Manifest und seine Angaben, jede Datei, jede
   Prüfsumme und rechnet `fb1` aus jedem Faktenbuch mit eigenem Code nach, ohne das BSI-Repository;
2. `gh attestation verify <datei> --repo grundschutz-docs/catalog --signer-workflow
   grundschutz-docs/catalog/.github/workflows/release.yml --source-ref refs/heads/main`: Die Datei stammt aus dem
   Release-Workflow dieses Repositorys, gebaut auf `main`;
3. selbst nachrechnen: aus dem BSI-Repository mit einem der beiden Leser (Go 1.27 oder Python 3.15, beide mit Unicode
   17.0.0), Stände wie in `scripts/replay-states.sh`; es entstehen dieselbe entpackte Datei und derselbe `fb1`.

**9. Unverrückbar.** Ein veröffentlichter Tag wird nie verschoben oder gelöscht, ein veröffentlichtes Release nie
verändert. Ein Fehler wird mit einer neuen Version behoben und im `CHANGELOG.md` beim fehlerhaften Release vermerkt.
Technisch abgesichert durch ein Ruleset für Tags und, soweit verfügbar, „immutable releases“.

**10. Lizenz.** Die Faktenbücher sind aus dem Katalog des BSI abgeleitet und stehen unter CC BY-SA 4.0. Der Code bleibt
Apache-2.0.

## Alternativen

- **Faktenbücher im Repository einchecken.** Heute 25 MB für 20 Stände, mit jedem neuen BSI-Stand mehr, und jede
  Änderung bliebe dauerhaft in der Historie. Die Testvektoren reichen, um jedes Faktenbuch nachzuprüfen.
- **Nur das Faktenbuch des neuesten Stands.** Verläufe über mehrere Stände brauchen alle Faktenbücher (ADR 0002,
  Punkt 13), und 7,2 MB komprimiert sind wenig.
- **Ein Release bei jedem Merge.** Ein BSI-Stand ist Inhalt, kein Code; die Freigabe bleibt bewusst bei einem Menschen.
- **Releases schon im privaten Repository.** Ohne Attestation wäre nur Weg 1 und 3 aus Punkt 8 möglich; ein Release, das
  später mehr verspricht als frühere, wäre verwirrend.
- **Build-Metadaten im Tag** (`v0.1.0+bsi.…`). SemVer ordnet nach ihnen nicht, zwei solche Tags wären verschieden und
  gleichrangig, und `+` stört in URLs und manchen Programmen.
- **Version als Datum** (`2026.12.18`). Lesbarer, aber zwei Releases zum selben BSI-Stand wären nicht zu unterscheiden,
  und `standards` legt SemVer fest.
- **Prüfsumme der `.gz`-Datei als maßgeblich.** Nicht über Implementierungen reproduzierbar (Punkt 3).
- **Paket-Registry statt Release-Dateien** (npm, PyPI, OCI). Bindet Nutzer an ein Ökosystem; eine Datei mit Prüfsumme
  liest jede Sprache.
- **Signatur mit eigenem Schlüssel.** Ein Schlüssel muss sicher verwahrt, rotiert und bekannt gemacht werden. Die
  Attestation bindet die Datei an den Workflow, ohne eigenen Schlüssel.

## Belege und Grenzen

- Gemessen: Größen oben (`du`, `gzip` über die Faktenbücher aller 20 Stände); byte-gleiche Faktenbücher über
  aufeinanderfolgende Stände.
- Gelesen (GitHub-Dokumentation): Rechte `id-token: write`, `attestations: write` (`actions/attest`); öffentliche
  Repositorys nutzen die Sigstore Public Good Instance mit Transparenz-Log; Attestations in privaten Repositorys nur mit
  GitHub Enterprise Cloud (Übersicht der Sicherheitsfunktionen); „immutable releases“ seit 2025 allgemein verfügbar;
  Environments mit Reviewer-Pflicht und Rulesets in privaten Repositorys nicht im kostenlosen Tarif.
- Eine unabhängige Sicherheitsprüfung des Workflows (2026-12-19) hat Punkt 6 und 7 ergänzt: Environment `release`,
  Abbruch bei vorhandenem Release, Entwurf oder Tag, Prüfung des Tags nach dem Veröffentlichen, Löschen des eigenen
  Entwurfs nach einem Fehler.
- Eine unabhängige Prüfung dieses Entwurfs hat die Punkte 1, 3, 4 und 6 bis 8 geschärft (Attestation erst öffentlich,
  Lauf nur auf `main`, Entwurf vor Veröffentlichung, zweite Prüfung im Veröffentlichungs-Job, gzip, Prüfbefehl,
  SemVer vor 1.0, Tag ohne `+`).
- **Nicht geprüft:** ob „immutable releases“ für dieses Repository nach dem Öffentlichschalten wie beschrieben greift.

## Folgen

- Anwendungen können ein festes Release laden und prüfen, statt das BSI-Format selbst zu lesen. Die CI der Website kann
  vor jedem Merge gegen ein Release vergleichen.
- Jeder neue BSI-Stand braucht einen Pull Request und danach einen ausgelösten Release-Lauf. Das ist langsamer als
  automatisch, und das ist gewollt.
- Mit dem ersten Release werden `CHANGELOG.md` und `NOTICE` Pflicht.

## Nachtrag, 2026-12-20 (neuer BSI-Stand über die Schleuse)

- **`conformance/bsi-head` gibt es nicht mehr** (e048788, ADR 0005). Ein neuer BSI-Stand kommt über die Schleuse: catalog
  schlägt ihn nach der Ruhefrist als Pull Request vor, ein Mensch merged, und seine Dateien liegen unverändert in
  `conformance/states/freigabe/`.
- `release.yml` liest den neuesten Stand seitdem aus `conformance/states/freigabe/freigabe.json` (`bsi_commit`).
  `-bsi-head` ist nur noch der Name des Schalters von `manifest`, kein Pfad.
- Unverändert: Ein Release wird danach von Hand ausgelöst, nur auf `main`, im Environment `release` (Punkt 6).
- **Wann ein Release entsteht, richtet sich nach seinem Inhalt** (Punkt 4), nicht nach der Arbeit am Repository.
  Änderungen, die kein Faktenbuch und keine Datei des Releases berühren, etwa Schleuse, Leser für andere Repositorys
  und Formwächter am 2026-12-20, lösen kein Release aus: Es lieferte dieselben Dateien unter neuer Nummer und
  verspräche neue Daten, die es nicht gibt. Sie stehen im Changelog unter „Unreleased“ und kommen mit dem nächsten
  Release, in der Regel dem nächsten BSI-Stand (MINOR).

---

Autor: giordano137
