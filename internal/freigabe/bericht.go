package freigabe

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Report is what a release pull request tells a person about a new BSI state
// (ADR 0005, point 7). Body holds only this repository's own words and the
// BSI's identifiers; Comment holds the BSI's changed texts as word diffs, kept
// out of the body so that the check of public text does not read the BSI's
// wording as ours.
type Report struct {
	Body    string
	Comment string
}

// Entry is one entry of a fact book, as read from JSON lines.
type Entry map[string]any

// maxComment keeps a comment below GitHub's limit of 65536 characters.
const maxComment = 60000

// maxListed bounds each list in the body, so that the body stays below
// GitHub's limit even when every requirement changes (measured: 67,677
// characters without a bound when all of them are renumbered).
const maxListed = 150

// maxDiffWords bounds the word diff of one text; longer texts are only named.
const maxDiffWords = 3000

// suspicious are words that, appearing new in a requirement text, are worth a
// person's second look: instructions to a reader or a language model.
var suspicious = regexp.MustCompile(`(?i)\b(ignoriere\w*|ignore|anweisung\w*|instruction\w*|system ?prompt|du bist|you are|antworte\w*|answer|assistent\w*|assistant)\b`)

var urlRE = regexp.MustCompile(`(?i)https?://`)

// BuildReport compares the fact books of the released state and of the new
// state. oldTexts and newTexts map a requirement's UUID to its texts by name
// (titel, anforderung, erlaeuterung, ...), read from the two catalogs.
//
// mapping is the section about the mapping file (MappingSection).
//
// halt names the halts a person accepted by hand (docs/releasing-by-hand.md);
// it is empty for a state the gate let through. The body never claims a quiet
// form guard for a state it stopped at.
func BuildReport(oldBook, newBook []Entry, oldTexts, newTexts map[string]map[string]string, oldF, newF *Freigabe, mapping, halt string) Report {
	req := func(book []Entry) map[string]Entry {
		m := map[string]Entry{}
		for _, e := range book {
			if e["art"] == "anforderung" {
				if u, ok := e["uuid"].(string); ok {
					m[u] = e
				}
			}
		}
		return m
	}
	o, n := req(oldBook), req(newBook)
	str := func(e Entry, k string) string { s, _ := e[k].(string); return s }

	var added, removed, renumbered, modal []string
	type textChange struct {
		kennung string
		uuid    string
		fields  []string
	}
	var texts []textChange
	for u, e := range n {
		old, ok := o[u]
		if !ok {
			added = append(added, str(e, "kennung"))
			continue
		}
		if str(old, "kennung") != str(e, "kennung") {
			renumbered = append(renumbered, str(old, "kennung")+" → "+str(e, "kennung"))
		}
		if str(old, "pflichtgrad") != str(e, "pflichtgrad") {
			modal = append(modal, fmt.Sprintf("%s: %s → %s", str(e, "kennung"), str(old, "pflichtgrad"), str(e, "pflichtgrad")))
		}
		ot, _ := old["texte"].(map[string]any)
		nt, _ := e["texte"].(map[string]any)
		var fields []string
		for k := range union(ot, nt) {
			if fmt.Sprint(ot[k]) != fmt.Sprint(nt[k]) {
				fields = append(fields, k)
			}
		}
		if len(fields) > 0 {
			sort.Strings(fields)
			texts = append(texts, textChange{str(e, "kennung"), u, fields})
		}
	}
	for u, e := range o {
		if _, ok := n[u]; !ok {
			removed = append(removed, str(e, "kennung"))
		}
	}
	for _, l := range [][]string{added, removed, renumbered, modal} {
		sort.Strings(l)
	}
	sort.Slice(texts, func(i, j int) bool { return texts[i].kennung < texts[j].kennung })

	var files []string
	ob := map[string]string{}
	for _, d := range oldF.Dateien {
		ob[d.Pfad] = d.Blob
	}
	nb := map[string]string{}
	for _, d := range newF.Dateien {
		nb[d.Pfad] = d.Blob
		switch b, ok := ob[d.Pfad]; {
		case !ok:
			files = append(files, d.Pfad+" (new)")
		case b != d.Blob:
			files = append(files, d.Pfad)
		}
	}
	for p := range ob {
		if _, ok := nb[p]; !ok {
			files = append(files, p+" (removed)")
		}
	}
	sort.Strings(files)

	var b strings.Builder
	fmt.Fprintf(&b, "Releases the BSI state `%s` of %s (ADR 0005). The released state before it is `%s`.\n\n", newF.BSICommit, newF.BSIDatum, oldF.BSICommit)
	if halt == "" {
		b.WriteString("The form guard accepted the form of the catalog and of the mapping file, both readers wrote the same fact book, and the mutations harness kept its expected outcomes; the checks of this pull request compare every file with the BSI repository again.\n\n")
	} else {
		fmt.Fprintf(&b, "**The gate stopped at this state (`%s`), and a person accepted it by hand** (docs/releasing-by-hand.md). Both readers wrote the same fact book; the checks of this pull request compare every file with the BSI repository again.\n\n**What the BSI changed, and why it is accepted:** TODO\n\n", halt)
	}
	b.WriteString("| | |\n|---|---|\n")
	fmt.Fprintf(&b, "| Requirements before / after | %d / %d |\n", len(o), len(n))
	fmt.Fprintf(&b, "| New | %d |\n| Removed | %d |\n| Renumbered (same UUID) | %d |\n| Obligation level changed | %d |\n| With changed texts | %d |\n| Changed files | %d |\n\n",
		len(added), len(removed), len(renumbered), len(modal), len(texts), len(files))
	list := func(title string, items []string) { writeList(&b, title, items, maxListed) }
	list("New", added)
	list("Removed", removed)
	list("Renumbered", renumbered)
	list("Obligation level changed", modal)
	tk := make([]string, 0, len(texts))
	for _, t := range texts {
		tk = append(tk, t.kennung)
	}
	list("Changed texts", tk)
	list("Changed files", files)
	b.WriteString(mapping)
	b.WriteString("The changed texts are in a comment below, as word diffs, with what deserves a second look marked. Read them before merging: the checks show that the bytes are the BSI's, not that the content is right.\n")

	var c strings.Builder
	c.WriteString("Changed requirement texts, as word diffs (`[-removed-]` `{+added+}`). Quoted from the BSI's catalog; nothing here is this repository's wording.\n\n")
	for i, t := range texts {
		var marks []string
		var diffs strings.Builder
		for _, f := range t.fields {
			before, after := oldTexts[t.uuid][f], newTexts[t.uuid][f]
			marks = append(marks, flags(f, before, after)...)
			fmt.Fprintf(&diffs, "`%s`\n\n~~~text\n%s\n~~~\n\n", f, sanitize(wordDiff(before, after)))
		}
		block := fmt.Sprintf("### %s\n\n", sanitize(t.kennung))
		if len(marks) > 0 {
			block += "**Look again:** " + strings.Join(marks, "; ") + "\n\n"
		}
		block += diffs.String()
		if c.Len()+len(block) > maxComment {
			fmt.Fprintf(&c, "\n_%d more requirements with changed texts are left out: the comment would be longer than GitHub allows. Compare them in the files of this pull request._\n", len(texts)-i)
			break
		}
		c.WriteString(block)
	}
	if len(texts) == 0 {
		c.WriteString("No requirement text changed.\n")
	}
	return Report{Body: b.String(), Comment: c.String()}
}

// writeList writes one list of the body with at most limit items.
func writeList(b *strings.Builder, title string, items []string, limit int) {
	if len(items) == 0 {
		return
	}
	shown := items
	if len(shown) > limit {
		shown = shown[:limit]
	}
	fmt.Fprintf(b, "**%s:** %s", title, strings.Join(codeAll(shown), ", "))
	if len(items) > len(shown) {
		fmt.Fprintf(b, " and %d more", len(items)-len(shown))
	}
	b.WriteString("\n\n")
}

func union(a, b map[string]any) map[string]bool {
	m := map[string]bool{}
	for k := range a {
		m[k] = true
	}
	for k := range b {
		m[k] = true
	}
	return m
}

func codeAll(items []string) []string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = "`" + strings.ReplaceAll(sanitize(s), "`", "'") + "`"
	}
	return out
}

// sanitize makes BSI text safe to show in a pull request: no mention of a
// GitHub account, no closing of the code fence, no control characters.
func sanitize(s string) string {
	s = strings.ReplaceAll(s, "@", "(at)")
	s = strings.ReplaceAll(s, "~~~", "~ ~ ~")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// flags names what is worth a second look in a changed text.
func flags(field, before, after string) []string {
	var out []string
	lb, la := len([]rune(before)), len([]rune(after))
	if lb > 0 && (la > lb*3/2 || la < lb*2/3) {
		out = append(out, fmt.Sprintf("`%s` changed in length from %d to %d characters", field, lb, la))
	}
	if strings.Count(strings.ToLower(after), "http") > strings.Count(strings.ToLower(before), "http") && urlRE.MatchString(after) {
		out = append(out, fmt.Sprintf("`%s` has a new link", field))
	}
	old := map[string]bool{}
	for _, w := range suspicious.FindAllString(strings.ToLower(before), -1) {
		old[w] = true
	}
	for _, w := range suspicious.FindAllString(strings.ToLower(after), -1) {
		if !old[w] {
			out = append(out, fmt.Sprintf("`%s` has the new word %q", field, w))
			old[w] = true
		}
	}
	return out
}

// wordDiff shows the difference of two texts word by word, as
// [-removed-] and {+added+}.
func wordDiff(a, b string) string {
	x, y := strings.Fields(a), strings.Fields(b)
	if len(x) > maxDiffWords || len(y) > maxDiffWords {
		return fmt.Sprintf("(%d words before, %d after: too long for a word diff)", len(x), len(y))
	}
	// Longest common subsequence of words, then walk it.
	l := make([][]int, len(x)+1)
	for i := range l {
		l[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				l[i][j] = l[i+1][j+1] + 1
			} else if l[i+1][j] >= l[i][j+1] {
				l[i][j] = l[i+1][j]
			} else {
				l[i][j] = l[i][j+1]
			}
		}
	}
	var out []string
	var del, ins []string
	flush := func() {
		if len(del) > 0 {
			out = append(out, "[-"+strings.Join(del, " ")+"-]")
			del = nil
		}
		if len(ins) > 0 {
			out = append(out, "{+"+strings.Join(ins, " ")+"+}")
			ins = nil
		}
	}
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			flush()
			out = append(out, x[i])
			i++
			j++
		case j < len(y) && (i == len(x) || l[i][j+1] >= l[i+1][j]):
			ins = append(ins, y[j])
			j++
		default:
			del = append(del, x[i])
			i++
		}
	}
	flush()
	return strings.Join(out, " ")
}

// CatalogTexts reads the texts of every requirement of a catalog, keyed by
// its UUID (the prop alt-identifier) and then by the names of the fact
// book's texte. It is for showing a person what changed, not a reading of the
// specification: the statement is its prose followed by the prose of its
// items.
func CatalogTexts(catalog []byte) (map[string]map[string]string, error) {
	var doc map[string]any
	if err := json.Unmarshal(catalog, &doc); err != nil {
		return nil, err
	}
	out := map[string]map[string]string{}
	var walk func(n map[string]any, inControl bool)
	walk = func(n map[string]any, inControl bool) {
		if inControl {
			uuid := ""
			for _, p := range list(n["props"]) {
				if p["name"] == "alt-identifier" {
					uuid, _ = p["value"].(string)
				}
			}
			if uuid != "" {
				t := map[string]string{}
				if s, ok := n["title"].(string); ok {
					t["titel"] = s
				}
				for _, part := range list(n["parts"]) {
					switch part["name"] {
					case "statement":
						var s []string
						if p, ok := part["prose"].(string); ok {
							s = append(s, p)
						}
						for _, item := range list(part["parts"]) {
							if p, ok := item["prose"].(string); ok {
								s = append(s, p)
							}
						}
						t["anforderung"] = strings.Join(s, "\n")
						for _, p := range list(part["props"]) {
							switch p["name"] {
							case "result":
								t["ergebnis"], _ = p["value"].(string)
							case "result_specification":
								t["ergebnis_zusatz"], _ = p["value"].(string)
							}
						}
					case "guidance":
						t["erlaeuterung"], _ = part["prose"].(string)
					}
				}
				out[uuid] = t
			}
		}
		for _, g := range list(n["groups"]) {
			walk(g, false)
		}
		for _, c := range list(n["controls"]) {
			walk(c, true)
		}
	}
	cat, _ := doc["catalog"].(map[string]any)
	if cat == nil {
		return nil, fmt.Errorf("no catalog object")
	}
	walk(cat, false)
	return out, nil
}

func list(v any) []map[string]any {
	a, _ := v.([]any)
	out := make([]map[string]any, 0, len(a))
	for _, x := range a {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}
