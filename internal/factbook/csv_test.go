package factbook

import (
	"reflect"
	"strings"
	"testing"
)

func TestCSVRecords(t *testing.T) {
	cases := []struct {
		in   string
		want [][]string
	}{
		{"a,b\n1,2\n", [][]string{{"a", "b"}, {"1", "2"}}},
		{"a,b\r\n1,2\r\n", [][]string{{"a", "b"}, {"1", "2"}}},
		{"a,b\n1,2", [][]string{{"a", "b"}, {"1", "2"}}},
		{"a,b\n,\n", [][]string{{"a", "b"}, {"", ""}}},
		{"a,b\n1,", [][]string{{"a", "b"}, {"1", ""}}},
		{`a,b` + "\n" + `"x, y","say ""hi"""` + "\n", [][]string{{"a", "b"}, {"x, y", `say "hi"`}}},
		// A line break inside quotes is kept byte for byte, CRLF included.
		{"a,b\n\"1\r\n2\",\"3\n4\"\n", [][]string{{"a", "b"}, {"1\r\n2", "3\n4"}}},
		// An empty line is a record with one empty field.
		{"a\n\nb\n", [][]string{{"a"}, {""}, {"b"}}},
		{"\"\"\n", [][]string{{""}}},
	}
	for _, c := range cases {
		got, err := csvRecords(c.in)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCSVRecordErrors(t *testing.T) {
	for in, want := range map[string]string{
		"a,b\n\"open,2\n": "not closed",
		"a,b\n\"x\"y,2\n": "after the closing quote",
		"a,b\n\"x\"\ry\n": "after the closing quote",
		"a,b\nx\"y,2\n":   "quote inside an unquoted field",
		"a,b\nx\ry,2\n":   "carriage return",
	} {
		_, err := csvRecords(in)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", in, err, want)
		}
	}
}

func TestCSVHeaderAndRows(t *testing.T) {
	if _, err := parseCSV("f.csv", []byte("b,a\n1,2\n"), []string{"a", "b"}); err != nil {
		t.Errorf("columns by name: %v", err)
	}
	tb, _ := parseCSV("f.csv", []byte("b,a\n1,2\n"), []string{"a"})
	if tb.cell(0, "a") != "2" {
		t.Error("cell found by position, not by name")
	}
	for in, want := range map[string]string{
		"a,b\n1,2\n":     "missing column",
		"a,a,c\n1,2,3\n": "duplicate header",
		"a,c\n1\n":       "fields",
		"a,c\n1,2,3\n":   "fields",
		"a,c\n\n":        "fields",
		"":               "no header",
		"a,c\n\xff,1\n":  "UTF-8",
	} {
		_, err := parseCSV("f.csv", []byte(in), []string{"a", "c"})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", in, err, want)
		}
	}
}

func TestNamespaceErrors(t *testing.T) {
	cases := []struct {
		file, content, want string
	}{
		{"tags.csv", "Schlagwort,Bedeutung\n", "missing column"},
		{"practices.csv", "Kürzel,Schwerpunkt,Nummerierung,Schwerpunkt\n", "duplicate header"},
		{"practices.csv", "Kürzel,Schwerpunkt,Nummerierung\nPA,M,1\nPA,T,2\n", "same norm"},
		{"practices.csv", "Kürzel,Schwerpunkt,Nummerierung\nPA,M,01\n", "Nummerierung"},
		{"practices.csv", "Kürzel,Schwerpunkt,Nummerierung\nPA,M,1a\n", "Nummerierung"},
		{"target_object_categories.csv", "Zielobjekt,Typ,Kategorie,ChildOfUUID,UUID\nA,,,,e0000000-0000-4000-8000-000000000009\nB,,,,e0000000-0000-4000-8000-000000000009\n", "two rows with the UUID"},
		{"basethreats.csv", "ID,uuid\nG 0.1,x\n\xc3\n", "UTF-8"},
	}
	for _, c := range cases {
		ns := namespaces()
		ns[c.file] = c.content
		buildErr(t, fixture(), ns, c.want)
	}
	ns := namespaces()
	delete(ns, "tags.csv")
	buildErr(t, fixture(), ns, "tags.csv is missing")
}

func TestLookupColumnNormUnique(t *testing.T) {
	// Section 4.1: no two cells of a lookup column with the same norm,
	// whether a lookup hits them or not.
	for _, tc := range []struct{ file, content string }{
		{"tags.csv", "Tag,Bedeutung\nTag A,a\nTag  A,b\nTag B,b\n"},
		{"tags.csv", "Tag,Bedeutung\nTag C,a\nTag\u00a0C,b\nTag A,a\nTag B,b\n"},
		{"basethreats.csv", "ID,uuid\nG 0.1," + uT1 + "\nG 0.9," + uZ1 + "\n G 0.9 ," + uZ2 + "\n"},
		{"documentation_guidelines.csv", "Begriff\nKonzept\nLog\nLog\n"},
		{"target_object_categories.csv", namespaces()["target_object_categories.csv"] + "Drucker,,,,," + uP1 + "\nDrucker ,,,,," + uP2 + "\n"},
		{"action_words.csv", namespaces()["action_words.csv"] + "lesen," + uP1 + "\nlesen," + uP2 + "\n"},
	} {
		ns := namespaces()
		ns[tc.file] = tc.content
		buildErr(t, fixture(), ns, "have the same norm")
	}
	// Counter-check: equal cells in a column that is not looked up.
	ns := namespaces()
	ns["tags.csv"] = "Tag,Bedeutung\nTag A,a\nTag B,a\nTag C,a\n"
	build(t, fixture(), ns)
}

func TestNummerierungEveryRow(t *testing.T) {
	// Section 4.1: the Nummerierung rule applies to rows no practice hits.
	for _, n := range []string{"01", "1a", " 2"} {
		ns := namespaces()
		ns["practices.csv"] += "PZ,Praktik Z,Technisch," + n + "\n"
		buildErr(t, fixture(), ns, "Nummerierung")
	}
	ns := namespaces()
	ns["practices.csv"] += "PZ,Praktik Z,Technisch,\nPY,Praktik Y,Technisch,0\n"
	build(t, fixture(), ns)
}

func TestLookupColumnNoEmptyCell(t *testing.T) {
	// Section 4.1: no cell of a lookup column is empty after norm.
	for _, tc := range []struct{ file, add string }{
		{"action_words.csv", "," + uP1 + "\n"},
		{"action_words.csv", " \u00a0," + uP1 + "\n"},
		{"tags.csv", ",c\n"},
		{"basethreats.csv", " ,Leer," + uP1 + "\n"},
		{"documentation_guidelines.csv", "\"\",leer\n"},
		{"target_object_categories.csv", ",,,,," + uP1 + "\n"},
		{"practices.csv", ",Praktik leer,,\n"},
	} {
		ns := namespaces()
		ns[tc.file] += tc.add
		buildErr(t, fixture(), ns, "empty after norm")
	}
	// Counter-check: empty cells in columns that are not looked up.
	ns := namespaces()
	ns["tags.csv"] += "Tag C,\n"
	build(t, fixture(), ns)
}

func TestKuerzelNormUnique(t *testing.T) {
	// Section 4.1: Kürzel counts as a lookup column; "PA" and "PA " clash.
	for _, add := range []string{"PA ,Praktik,,\n", " PX,Praktik,,\n", "P X,Praktik,,\nP\u00a0X,Praktik,,\n"} {
		ns := namespaces()
		ns["practices.csv"] += add
		buildErr(t, fixture(), ns, "same norm")
	}
	// Counter-check: different Kürzel after norm.
	ns := namespaces()
	ns["practices.csv"] += "PY,Praktik Y,,\n"
	build(t, fixture(), ns)
}
