package arxmlReader

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The test data is a made-up control unit in four files (see the
// comments at their tops): data types, the buses, the software
// components, and the diagnostic extract.
var testFiles = []string{"testdata/Demo_Types.arxml", "testdata/Demo_System.arxml", "testdata/Demo_Components.arxml", "testdata/Demo_Diagnostics.arxml"}

func demo(t testing.TB) *Database {
	t.Helper()
	db, err := ReadFiles(testFiles...)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// texts returns the warnings as lines.
func texts(warnings []Warning) []string {
	out := []string{}
	for _, w := range warnings {
		out = append(out, w.String())
	}
	return out
}

// names returns the SHORT-NAMEs of views, "-" for nil.
func names[T any](views []T) []string {
	out := []string{}
	for _, v := range views {
		out = append(out, nameOf(v))
	}
	return out
}

// nameOf returns the SHORT-NAME of a view, "" for nil.
func nameOf(view any) string {
	v := reflect.ValueOf(view)
	if v.IsNil() {
		return ""
	}
	return v.Elem().FieldByName("ShortName").String()
}

// near reports whether two numbers are the same but for the last digits
// of a float.
func near(a, b float64) bool { return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b)) }

func TestFilesAndPaths(t *testing.T) {
	db := demo(t)
	var files []string
	for _, f := range db.Files {
		files = append(files, f.Name+" "+f.Schema+" "+f.Root.Name)
	}
	if want := []string{"Demo_Types.arxml AUTOSAR_00051.xsd AUTOSAR", "Demo_System.arxml AUTOSAR_00051.xsd AUTOSAR", "Demo_Components.arxml AUTOSAR_00051.xsd AUTOSAR",
		"Demo_Diagnostics.arxml AUTOSAR_00051.xsd AUTOSAR"}; !reflect.DeepEqual(files, want) {
		t.Errorf("files %q", files)
	}
	// the test files name three elements that are in none of them
	if want := []string{
		"Demo_Components.arxml: /Demo/Components/Engine/ghost: the TYPE-TREF names /Demo/Components/Missing, which is in none of the files",
		"Demo_Components.arxml: /Demo/Components/EngineControl/Lost: the REQUIRED-INTERFACE-TREF names /Demo/Interfaces/Missing_I, which is in none of the files",
		"Demo_System.arxml: /Demo/Frames/ChassisFrame/Missing_Mapping: the PDU-REF names /Demo/Pdus/Missing, which is in none of the files",
	}; !reflect.DeepEqual(texts(db.Warnings()), want) {
		t.Errorf("warnings:\n%s", strings.Join(texts(db.Warnings()), "\n"))
	}
	// a warning names its file and the reference it is about
	if w := db.Warnings()[0]; w.File != "Demo_Components.arxml" || w.Element == nil || w.Element.Name != "TYPE-TREF" || db.Path(w.Element) != "/Demo/Components/Engine/ghost" ||
		w.Message != "/Demo/Components/Engine/ghost: the TYPE-TREF names /Demo/Components/Missing, which is in none of the files" || db.SkippedWarnings() != 0 {
		t.Errorf("the first warning: %+v", w)
	}

	speed := db.Find("/Demo/Signals/EngineSpeed")
	if speed == nil || speed.Name != "I-SIGNAL" || db.Path(speed) != "/Demo/Signals/EngineSpeed" || db.Path(speed.Child("LENGTH")) != "/Demo/Signals/EngineSpeed" ||
		db.FileOf(speed.Child("LENGTH")).Name != "Demo_System.arxml" || db.Find("/Demo/Signals/Nothing") != nil || db.Find("Demo/Signals/EngineSpeed") != nil {
		t.Errorf("the signal by its path: %+v", speed)
	}
	if db.Path(nil) != "" || db.Path(db.Files[0].Root) != "" || db.FileOf(nil) != nil || db.FileOf(&Element{}) != nil {
		t.Error("elements without a path or a file have one")
	}
	// a package that is in two files is one element in each
	if parts := db.FindAll("/Demo/Signals"); len(parts) != 2 || db.FileOf(parts[0]).Name != "Demo_System.arxml" || db.FileOf(parts[1]).Name != "Demo_Components.arxml" || db.Find("/Demo/Signals") != parts[0] {
		t.Errorf("the parts of a package: %v", parts)
	}
	if n := len(db.FindAll("/Demo")); n != 4 {
		t.Errorf("the package of all files has %d parts", n)
	}
	// what is split is listed once
	if n := len(db.Elements("AR-PACKAGE")); n != 14 {
		t.Errorf("%d packages", n)
	}
	if n := len(db.Elements("I-SIGNAL")); n != 18 || len(db.Elements("NOTHING")) != 0 {
		t.Errorf("%d signals", n)
	}
	kinds := db.Kinds()
	if len(kinds) < 60 || kinds[0] != "APPLICATION-ARRAY-DATA-TYPE" || !strings.Contains(strings.Join(kinds, " "), " I-SIGNAL ") {
		t.Errorf("kinds %q", kinds)
	}

	// references: by a full path, and by one that starts at a package
	ref := speed.Child("SYSTEM-SIGNAL-REF")
	if target := db.Target(ref); !IsRef(ref) || target == nil || target.Name != "SYSTEM-SIGNAL" || target.ShortName() != "EngineSpeed_Sys" {
		t.Errorf("the system signal: %+v", target)
	}
	if IsRef(speed) || IsRef(nil) || db.Target(nil) != nil || db.Target(speed) != nil || db.Target(&Element{Name: "X-REF", Attrs: []Attr{{"DEST", "X"}}}) != nil {
		t.Error("what is no reference leads somewhere")
	}
	extra := db.Find("/Demo/Signals/Extra")
	base := conditional(extra.Child("NETWORK-REPRESENTATION-PROPS")).Child("BASE-TYPE-REF")
	if target := db.Target(base); base.Text != "uint8" || target == nil || db.Path(target) != "/Demo/BaseTypes/uint8" {
		t.Errorf("a path from the default base: %+v", target)
	}
	if target := db.Target(extra.Child("SYSTEM-SIGNAL-REF")); target == nil || db.Path(target) != "/Demo/Signals/CoolantTemp_Sys" {
		t.Errorf("a path from a named base: %+v", target)
	}
	// where an element is used
	var users []string
	for _, r := range db.Referrers(db.Find("/Demo/BaseTypes/sint16")) {
		users = append(users, db.Path(r))
	}
	if want := []string{"/Demo/DataTypes/sint16", "/Demo/Signals/Torque", "/Demo/Diagnostics/Temperatures/Torque"}; !reflect.DeepEqual(users, want) {
		t.Errorf("the users of sint16: %q", users)
	}
	if n := len(db.Referrers(db.Find("/Demo/BaseTypes/uint8"))); n != 16 || db.Referrers(speed.Child("LENGTH")) != nil {
		t.Errorf("%d users of uint8", n)
	}
}

func TestReading(t *testing.T) {
	// a folder: all files in it and below it
	db, err := ReadFiles("testdata")
	if err != nil || len(db.Files) != 4 || db.Files[0].Name != "Demo_Components.arxml" {
		t.Errorf("the folder: %v, %v", db, err)
	}
	if db, err := ReadFile(testFiles[0]); err != nil || len(db.Files) != 1 || len(db.CompuMethods()) != 14 {
		t.Errorf("one file: %v", err)
	}
	for _, name := range []string{"testdata/Nothing.arxml", "Nowhere"} {
		if _, err := ReadFiles(name); err == nil {
			t.Errorf("%s is read", name)
		}
	}
	if _, err := ReadFiles(); err == nil {
		t.Error("no file is read")
	}
	for name, text := range map[string]string{
		"no XML":         "AUTOSAR",
		"another root":   "<ODX/>",
		"two roots":      "<AUTOSAR/><AUTOSAR/>",
		"an open end":    "<AUTOSAR><AR-PACKAGES>",
		"an odd coding":  `<?xml version="1.0" encoding="EBCDIC"?><AUTOSAR/>`,
		"too deep":       strings.Repeat("<A>", 300) + strings.Repeat("</A>", 300),
		"nothing at all": "",
	} {
		if db, err := ReadDocuments(Document{Name: "x.arxml", Data: []byte(text)}); err == nil || !strings.HasPrefix(err.Error(), "x.arxml: ") {
			t.Errorf("%s: %v, %v", name, db, err)
		}
	}
	// the codings a file may have
	for name, data := range map[string][]byte{
		"UTF-8 with a mark": append([]byte{0xEF, 0xBB, 0xBF}, "<AUTOSAR><UNIT><SHORT-NAME>°C</SHORT-NAME></UNIT></AUTOSAR>"...),
		"ISO 8859-1":        []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><AUTOSAR><UNIT><SHORT-NAME>\xB0C</SHORT-NAME></UNIT></AUTOSAR>"),
		"Windows-1252":      []byte("<?xml version=\"1.0\" encoding=\"windows-1252\"?><AUTOSAR><UNIT><SHORT-NAME>\xB0C</SHORT-NAME></UNIT></AUTOSAR>"),
	} {
		db, err := ReadDocuments(Document{Name: "x.arxml", Data: data})
		if err != nil || db.Find("/°C") == nil || db.Files[0].Schema != "" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What is wrong with the data without keeping it from being read.
func TestWarnings(t *testing.T) {
	db, err := ReadDocuments(Document{Name: "a.arxml", Data: []byte(`<AUTOSAR><AR-PACKAGES><AR-PACKAGE><SHORT-NAME>P</SHORT-NAME><ELEMENTS>
		<UNIT><SHORT-NAME>Twice</SHORT-NAME></UNIT><COMPU-METHOD><SHORT-NAME>Twice</SHORT-NAME><UNIT-REF DEST="UNIT">Twice</UNIT-REF></COMPU-METHOD>
		<I-SIGNAL><SHORT-NAME>S</SHORT-NAME><SYSTEM-SIGNAL-REF DEST="SYSTEM-SIGNAL" BASE="nowhere">X</SYSTEM-SIGNAL-REF></I-SIGNAL>
		</ELEMENTS></AR-PACKAGE></AR-PACKAGES></AUTOSAR>`)})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{
		"a.arxml: /P/Twice: the UNIT-REF names Twice, and no package above it says where such a path starts (REFERENCE-BASE)",
		"a.arxml: /P/S: the SYSTEM-SIGNAL-REF names X, and no package above it says where such a path starts (REFERENCE-BASE)",
		"/P/Twice is the path of a UNIT and of a COMPU-METHOD",
	}; !reflect.DeepEqual(texts(db.Warnings()), want) {
		t.Errorf("warnings:\n%s", strings.Join(texts(db.Warnings()), "\n"))
	}
	// a path that two elements share names no file, and the element of the other kind
	if w := db.Warnings()[2]; w.File != "" || w.Element != db.FindAll("/P/Twice")[1] || w.String() != w.Message || db.Warnings()[1].Element != db.Find("/P/S").Child("SYSTEM-SIGNAL-REF") {
		t.Errorf("the warning of a shared path: %+v", w)
	}
	if ref := db.Find("/P/S").Child("SYSTEM-SIGNAL-REF"); db.Target(ref) != nil {
		t.Error("a reference whose path starts nowhere has a target")
	}
	// the element of the kind a reference names is the one it leads to
	both := snippet(t, `<AR-PACKAGE><SHORT-NAME>P</SHORT-NAME><ELEMENTS><UNIT><SHORT-NAME>Twice</SHORT-NAME></UNIT><COMPU-METHOD><SHORT-NAME>Twice</SHORT-NAME></COMPU-METHOD>
		<I-SIGNAL><SHORT-NAME>S</SHORT-NAME><A-REF DEST="COMPU-METHOD">/P/Twice</A-REF><B-REF DEST="UNIT">/P/Twice</B-REF><C-REF DEST="OTHER">/P/Twice</C-REF></I-SIGNAL></ELEMENTS></AR-PACKAGE>`)
	s := both.Find("/P/S")
	if a, b, c := both.Target(s.Child("A-REF")), both.Target(s.Child("B-REF")), both.Target(s.Child("C-REF")); a.Name != "COMPU-METHOD" || b.Name != "UNIT" || c.Name != "UNIT" {
		t.Errorf("targets %s, %s, %s", a.Name, b.Name, c.Name)
	}
	// many references that lead nowhere: the list of warnings has an end
	var many strings.Builder
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&many, `<X-REF DEST="X">/Nowhere/%03d</X-REF>`, i)
	}
	if db := snippet(t, many.String()); len(db.Warnings()) != maxWarnings || db.SkippedWarnings() != 100 || db.Warnings()[0].Element.Text != "/Nowhere/000" {
		t.Errorf("%d warnings, %d skipped", len(db.Warnings()), db.SkippedWarnings())
	}
}

// snippet reads elements inside the root of a file.
func snippet(t testing.TB, text string) *Database {
	t.Helper()
	db, err := ReadDocuments(Document{Name: "snippet.arxml", Data: []byte("<AUTOSAR><AR-PACKAGES>" + text + "</AR-PACKAGES></AUTOSAR>")})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestNumbers(t *testing.T) {
	for text, want := range map[string]float64{"42": 42, " 42 ": 42, "-7": -7, "+7": 7, "0x1F": 31, "0X1f": 31, "0b101": 5, "017": 15, "0": 0, "1.5": 1.5, "1E-1": 0.1, "-2.5e3": -2500,
		"true": 1, "false": 0, "0.5": 0.5, "08.5": 8.5, "09": 9, "INF": math.Inf(1), "-INF": math.Inf(-1), "1e999": math.Inf(1), "-0x10": -16, "9223372036854775807": math.MaxInt64,
		"-9223372036854775808": math.MinInt64, "18446744073709551615": 18446744073709551615} {
		if got, ok := parseNumber(text); !ok || got != want {
			t.Errorf("%q is %v (%v), want %v", text, got, ok, want)
		}
	}
	for _, text := range []string{"", " ", "x", "0x", "0b2", "1_000", "NaN", "Inf", "infinity", "0x1p4", "--1", "+-1", "1 2", "TRUE"} {
		if got, ok := parseNumber(text); ok {
			t.Errorf("%q is read as %v", text, got)
		}
	}
	if n, ok := parseInt("18446744073709551615"); ok {
		t.Errorf("a number too large for a whole number is %d", n)
	}
	if n, ok := integer(&Element{Text: "4000000000"}); ok {
		t.Errorf("a number too large for a size is %d", n)
	}
	if _, ok := integer(nil); ok {
		t.Error("no element is a number")
	}
	if _, ok := number(nil); ok {
		t.Error("no element is a number")
	}
	// seconds as durations
	for text, want := range map[string]time.Duration{"0.01": 10 * time.Millisecond, "5": 5 * time.Second, "-0.5": -500 * time.Millisecond, "1e-10": 0, "9223372036": 9223372036 * time.Second} {
		if got, ok := duration(&Element{Text: text}); !ok || got != want {
			t.Errorf("%s seconds are %v (%v), want %v", text, got, ok, want)
		}
	}
	for _, text := range []string{"1e300", "-1e300", "INF", "x", "9223372036.9"} {
		if got, ok := duration(&Element{Text: text}); ok {
			t.Errorf("%s seconds are %v", text, got)
		}
	}
	if _, ok := duration(nil); ok {
		t.Error("no element is a duration")
	}
	for x, want := range map[float64]string{1: "1", -2.5: "-2.5", 1e20: "1e+20", 0.1: "0.1"} {
		if got := formatNumber(x); got != want {
			t.Errorf("%v is written as %s", x, got)
		}
	}
}

func TestCompuMethods(t *testing.T) {
	db := demo(t)
	methods := map[string]*CompuMethod{}
	var names []string
	for _, m := range db.CompuMethods() {
		methods[m.ShortName] = m
		names = append(names, m.ShortName+" "+string(m.Category()))
	}
	if want := []string{"CM_Identical IDENTICAL", "CM_Temp LINEAR", "CM_Speed LINEAR", "CM_Voltage LINEAR", "CM_Torque LINEAR", "CM_State TEXTTABLE", "CM_Gear SCALE_LINEAR_AND_TEXTTABLE",
		"CM_Flags BITFIELD_TEXTTABLE", "CM_Level TAB_NOINTP", "CM_Pedal SCALE_LINEAR", "CM_Square RAT_FUNC", "CM_Scaled RAT_FUNC", "CM_Switch TEXTTABLE", "CM_Percent LINEAR"}; !reflect.DeepEqual(names, want) {
		t.Errorf("the methods: %q", names)
	}
	// a pair is a value and what it becomes; "!" says that it becomes
	// nothing, and a text in quotes is a text
	type pairs [][2]string
	for _, c := range []struct {
		name       string
		toPhysical pairs
		toInternal pairs
	}{
		{"CM_Identical", pairs{{"7", "7"}, {"-1.5", "-1.5"}}, pairs{{"7", "7"}}},
		{"CM_Temp", pairs{{"140", "30"}, {"0", "-40"}, {"255", "87.5"}}, pairs{{"30", "140"}, {"-40", "0"}}},
		{"CM_Speed", pairs{{"10000", "2500"}, {"10001", "2500.25"}}, pairs{{"2500", "10000"}}},
		{"CM_Voltage", pairs{{"125", "12.5"}, {"200", "20"}, {"201", "!"}}, pairs{{"12.5", "125"}, {"20.1", "!"}}},
		{"CM_State", pairs{{"0", `"off"`}, {"3", `"starting"`}, {"5", `"running"`}, {"6", `"unknown"`}, {"0.5", `"unknown"`}}, pairs{{"5", "!"}, {`"off"`, "0"}, {`"starting"`, "2"}, {`"running"`, "5"}, {`"unknown"`, "!"}}},
		{"CM_Gear", pairs{{"0", `"neutral"`}, {"7", "7"}, {"13", "13"}, {"14", `"reverse"`}, {"15", `"invalid"`}, {"16", "!"}}, pairs{{"7", "7"}, {"20", "!"}, {`"reverse"`, "14"}, {`"invalid"`, "15"}, {`"neutral"`, "0"}}},
		{"CM_Flags", pairs{{"133", `"lamp, hot, limp home"`}, {"0", `""`}, {"2", `"warm"`}, {"6", `""`}, {"-1", "!"}, {"1.5", "!"}}, pairs{{`"lamp"`, "!"}, {"1", "!"}}},
		{"CM_Level", pairs{{"0", "10"}, {"1", "25"}, {"3", "70"}, {"4", "!"}}, pairs{{"10", "0"}, {"25", "1"}, {"70", "!"}, {"11", "!"}}},
		{"CM_Pedal", pairs{{"50", "50"}, {"100", "100"}, {"150", "200"}, {"201", "!"}}, pairs{{"50", "50"}, {"100", "100"}, {"200", "150"}, {"301", "!"}}},
		{"CM_Square", pairs{{"12", "144"}, {"-3", "9"}}, pairs{{"144", "!"}}},
		{"CM_Scaled", pairs{{"12", "23"}}, pairs{{"23", "12"}}},
		{"CM_Switch", pairs{{"1", `"on"`}, {"0", `"off"`}, {"5", "!"}}, pairs{{`"on"`, "1"}, {`"off"`, "0"}, {`"auto"`, "!"}, {"1", "!"}}},
		{"CM_Percent", pairs{{"51", "20"}, {"0", "0"}}, pairs{{"20", "51"}, {"100", "255"}}},
	} {
		m := methods[c.name]
		for _, p := range c.toPhysical {
			x, _ := parseNumber(p[0])
			got, err := m.ToPhysical(x)
			text := got.String()
			if got.IsText {
				text = `"` + got.Text + `"`
			}
			if want, isNumber := parseNumber(p[1]); (err != nil) != (p[1] == "!") || (err == nil && text != p[1] && !(isNumber && !got.IsText && near(got.Value, want))) {
				t.Errorf("%s: %s becomes %s (%v), want %s", c.name, p[0], text, err, p[1])
			}
		}
		for _, p := range c.toInternal {
			var got float64
			var err error
			if strings.HasPrefix(p[0], `"`) {
				got, err = m.TextToInternal(strings.Trim(p[0], `"`))
			} else {
				x, _ := parseNumber(p[0])
				got, err = m.ToInternal(x)
			}
			if want, _ := parseNumber(p[1]); (err != nil) != (p[1] == "!") || (err == nil && !near(got, want)) {
				t.Errorf("%s: %s is sent as %v (%v), want %s", c.name, p[0], got, err, p[1])
			}
		}
	}
	if u := methods["CM_Temp"].Unit(); u == nil || u.DisplayName != "°C" || methods["CM_State"].Unit() != nil {
		t.Errorf("the unit of CM_Temp: %+v", u)
	}
	if got, want := methods["CM_State"].Texts(), []TextEntry{{0, 0, "off", 0}, {1, 4, "starting", 0}, {5, 5, "running", 0}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the texts of CM_State: %+v", got)
	}
	if got := methods["CM_Flags"].Texts(); len(got) != 4 || got[1] != (TextEntry{2, 2, "warm", 6}) || got[3] != (TextEntry{128, 128, "limp home", 128}) || len(methods["CM_Temp"].Texts()) != 0 {
		t.Errorf("the texts of CM_Flags: %+v", got)
	}
	if got := methods["CM_Gear"].Texts(); len(got) != 3 || got[2] != (TextEntry{15, 15, "invalid", 0}) {
		t.Errorf("the texts of CM_Gear: %+v", got)
	}
	if (SignalValue{Physical: Physical{Value: 2}, Unit: "V"}).String() != "2 V" || (SignalValue{Physical: Physical{Text: "on", IsText: true}, Unit: "V"}).String() != "on" || (SignalValue{}).String() != "0" {
		t.Error("the values of signals as texts")
	}
	if (Physical{Value: 1.5}).String() != "1.5" || (Physical{Value: 3, Text: "three", IsText: true}).String() != "three" {
		t.Error("physical values as texts")
	}
}

// COMPU-METHODs that say too little or something odd.
func TestOddCompuMethods(t *testing.T) {
	method := func(body string) *CompuMethod {
		db := snippet(t, "<AR-PACKAGE><SHORT-NAME>P</SHORT-NAME><ELEMENTS><COMPU-METHOD><SHORT-NAME>M</SHORT-NAME>"+body+"</COMPU-METHOD></ELEMENTS></AR-PACKAGE>")
		return db.CompuMethods()[0]
	}
	scales := func(direction, scales string) string {
		return "<" + direction + "><COMPU-SCALES>" + scales + "</COMPU-SCALES></" + direction + ">"
	}
	// no category and no scales: the value itself
	plain := method("")
	if p, err := plain.ToPhysical(5); err != nil || p.Value != 5 || plain.Category() != CompuIdentical || plain.Path() != "/P/M" {
		t.Errorf("no category: %v, %v", p, err)
	}
	// a category that calculates, without anything to calculate with
	bare := method("<CATEGORY>LINEAR</CATEGORY>")
	if _, err := bare.ToPhysical(5); err != errNoDirection {
		t.Errorf("no scales: %v", err)
	}
	if _, err := bare.ToInternal(5); err != errNoDirection {
		t.Errorf("no scales, back: %v", err)
	}
	if _, err := bare.TextToInternal("x"); err == nil {
		t.Error("no scales: a text is found")
	}
	// a category of a vendor: no scales, so the value itself
	if p, err := method("<CATEGORY>VENDOR_SPECIAL</CATEGORY>").ToPhysical(5); err != nil || p.Value != 5 {
		t.Errorf("an unknown category: %v, %v", p, err)
	}
	if x, err := method("<CATEGORY>VENDOR_SPECIAL</CATEGORY>").ToInternal(5); err != nil || x != 5 {
		t.Errorf("an unknown category, back: %v, %v", x, err)
	}
	for name, c := range map[string]struct {
		body     string
		internal float64
		want     string // the physical value, "!" for none
	}{
		"a scale that says nothing":       {scales("COMPU-INTERNAL-TO-PHYS", "<COMPU-SCALE><LOWER-LIMIT>0</LOWER-LIMIT><UPPER-LIMIT>9</UPPER-LIMIT></COMPU-SCALE>"), 5, "!"},
		"a coefficient that is no number": {scales("COMPU-INTERNAL-TO-PHYS", "<COMPU-SCALE><COMPU-RATIONAL-COEFFS><COMPU-NUMERATOR><V>0</V><V>x</V></COMPU-NUMERATOR></COMPU-RATIONAL-COEFFS></COMPU-SCALE>"), 5, "!"},
		"a division by nothing":           {scales("COMPU-INTERNAL-TO-PHYS", "<COMPU-SCALE><COMPU-RATIONAL-COEFFS><COMPU-NUMERATOR><V>1</V></COMPU-NUMERATOR><COMPU-DENOMINATOR><V>-5</V><V>1</V></COMPU-DENOMINATOR></COMPU-RATIONAL-COEFFS></COMPU-SCALE>"), 5, "!"},
		"a limit that is no number":       {scales("COMPU-INTERNAL-TO-PHYS", "<COMPU-SCALE><LOWER-LIMIT>low</LOWER-LIMIT><COMPU-CONST><VT>t</VT></COMPU-CONST></COMPU-SCALE>"), 5, "!"},
		"limits without ends":             {scales("COMPU-INTERNAL-TO-PHYS", `<COMPU-SCALE><LOWER-LIMIT INTERVAL-TYPE="INFINITE"/><UPPER-LIMIT INTERVAL-TYPE="OPEN">9</UPPER-LIMIT><COMPU-CONST><VT>t</VT></COMPU-CONST></COMPU-SCALE>`), -1e9, "t"},
		"an open limit":                   {scales("COMPU-INTERNAL-TO-PHYS", `<COMPU-SCALE><LOWER-LIMIT INTERVAL-TYPE="INFINITE"/><UPPER-LIMIT INTERVAL-TYPE="OPEN">9</UPPER-LIMIT><COMPU-CONST><VT>t</VT></COMPU-CONST></COMPU-SCALE>`), 9, "!"},
		"a default that is a number": {"<COMPU-INTERNAL-TO-PHYS><COMPU-SCALES><COMPU-SCALE><LOWER-LIMIT>1</LOWER-LIMIT><COMPU-CONST><VT>t</VT></COMPU-CONST></COMPU-SCALE></COMPU-SCALES>" +
			"<COMPU-DEFAULT-VALUE><V>-1</V></COMPU-DEFAULT-VALUE></COMPU-INTERNAL-TO-PHYS>", 2, "-1"},
		"a constant given the other way": {scales("COMPU-PHYS-TO-INTERNAL", "<COMPU-SCALE><LOWER-LIMIT>7</LOWER-LIMIT><UPPER-LIMIT>7</UPPER-LIMIT><COMPU-RATIONAL-COEFFS><COMPU-NUMERATOR><V>3</V></COMPU-NUMERATOR></COMPU-RATIONAL-COEFFS></COMPU-SCALE>"), 3, "7"},
		"a constant with its way back": {scales("COMPU-PHYS-TO-INTERNAL", "<COMPU-SCALE><COMPU-INVERSE-VALUE><V>8</V></COMPU-INVERSE-VALUE><COMPU-RATIONAL-COEFFS><COMPU-NUMERATOR><V>6</V><V>0</V></COMPU-NUMERATOR>"+
			"<COMPU-DENOMINATOR><V>2</V></COMPU-DENOMINATOR></COMPU-RATIONAL-COEFFS></COMPU-SCALE>"), 3, "8"},
		"a curve given the other way": {scales("COMPU-PHYS-TO-INTERNAL", "<COMPU-SCALE><COMPU-RATIONAL-COEFFS><COMPU-NUMERATOR><V>0</V><V>0</V><V>1</V></COMPU-NUMERATOR></COMPU-RATIONAL-COEFFS></COMPU-SCALE>"), 9, "!"},
		"a line with a divisor given the other way": {scales("COMPU-PHYS-TO-INTERNAL", "<COMPU-SCALE><COMPU-RATIONAL-COEFFS><COMPU-NUMERATOR><V>10</V><V>4</V></COMPU-NUMERATOR><COMPU-DENOMINATOR><V>2</V></COMPU-DENOMINATOR>"+
			"</COMPU-RATIONAL-COEFFS></COMPU-SCALE>"), 11, "3"},
	} {
		got, err := method("<CATEGORY>SCALE_LINEAR_AND_TEXTTABLE</CATEGORY>" + c.body).ToPhysical(c.internal)
		if text := got.String(); (err != nil) != (c.want == "!") || (err == nil && text != c.want) {
			t.Errorf("%s: %v becomes %s (%v), want %s", name, c.internal, text, err, c.want)
		}
	}
	// a way back that is a text
	back := method("<CATEGORY>TEXTTABLE</CATEGORY>" + scales("COMPU-PHYS-TO-INTERNAL", "<COMPU-SCALE><LOWER-LIMIT>1</LOWER-LIMIT><COMPU-CONST><VT>t</VT></COMPU-CONST></COMPU-SCALE>"))
	if x, err := back.ToInternal(1); err == nil {
		t.Errorf("a way back that is a text gives %v", x)
	}
	// a bit field larger than any number
	if _, err := demo(t).CompuMethods()[7].ToPhysical(math.Ldexp(1, 64)); err == nil {
		t.Error("2^64 has bits")
	}
}

func TestDataTypes(t *testing.T) {
	db := demo(t)
	var units []string
	for _, u := range db.Units() {
		factor, hasFactor := u.Factor()
		units = append(units, fmt.Sprintf("%s %s %v %v %v", u.ShortName, u.DisplayName, factor, u.Offset, hasFactor))
	}
	if want := []string{"DegreeCelsius °C 1 -273.15 true", "RevolutionsPerMinute 1/min 60 0 true", "Volt V 0 0 false", "NewtonMeter Nm 0 0 false", "Percent Percent 0 0 false"}; !reflect.DeepEqual(units, want) {
		t.Errorf("units %q", units)
	}
	var bases []string
	for _, b := range db.BaseTypes() {
		bases = append(bases, fmt.Sprintf("%s %d %s %v %v %s", b.ShortName, b.Size, b.Encoding, b.Signed(), b.Float(), b.NativeDeclaration))
	}
	if want := []string{"uint8 8 NONE false false unsigned char", "uint16 16 NONE false false unsigned short", "sint16 16 2C true false short", "float32 32 IEEE754 false true float",
		"boolean 1 BOOLEAN false false unsigned char"}; !reflect.DeepEqual(bases, want) {
		t.Errorf("base types %q", bases)
	}
	constrs := db.DataConstrs()
	ends := func(l *Limits) string {
		lower, hasLower := l.Lower()
		upper, hasUpper := l.Upper()
		return fmt.Sprintf("%v %v %v %v %v %v", lower, hasLower, l.LowerOpen, upper, hasUpper, l.UpperOpen)
	}
	if len(constrs) != 2 || ends(constrs[0].Internal) != "0 true false 250 true false" || ends(constrs[0].Physical) != "-40 true false 85 true true" || constrs[1].Internal != nil ||
		ends(constrs[1].Physical) != "0 false false 0 false false" {
		t.Errorf("limits %s, %s", ends(constrs[0].Internal), ends(constrs[0].Physical))
	}
	for x, want := range map[float64]bool{-40: true, -40.1: false, 84.9: true, 85: false} {
		if constrs[0].Physical.Holds(x) != want {
			t.Errorf("%v allowed is not %v", x, want)
		}
	}
	var none *Limits
	if _, ok := none.Lower(); ok {
		t.Error("no limits have a lower end")
	}
	if _, ok := none.Upper(); ok {
		t.Error("no limits have an upper end")
	}
	if !constrs[1].Physical.Holds(1e300) || !constrs[1].Internal.Holds(1e300) || constrs[1].Path() != "/Demo/Constraints/"+constrs[1].ShortName {
		t.Error("limits without ends hold nothing")
	}

	var types []string
	for _, d := range db.DataTypes() {
		types = append(types, d.ShortName+" "+d.Category)
	}
	if want := []string{"Temperature VALUE", "EngineSpeed VALUE", "Voltage VALUE", "EngineStatus STRUCTURE", "TemperatureHistory ARRAY", "uint8 VALUE", "uint16 VALUE", "sint16 VALUE", "Temp_T TYPE_REFERENCE",
		"Status_T STRUCTURE", "Loop_T TYPE_REFERENCE"}; !reflect.DeepEqual(types, want) {
		t.Errorf("data types %q", types)
	}
	show := func(p *DataProps) string {
		name := func(present bool, f func() string) string {
			if !present {
				return "-"
			}
			return f()
		}
		return strings.Join([]string{name(p.BaseType != nil, func() string { return p.BaseType.ShortName }), name(p.CompuMethod != nil, func() string { return p.CompuMethod.ShortName }),
			name(p.Unit != nil, func() string { return p.Unit.ShortName }), name(p.Constr != nil, func() string { return p.Constr.ShortName }),
			name(p.ImplementationType != nil, func() string { return p.ImplementationType.ShortName })}, " ")
	}
	for path, want := range map[string]string{
		// an application type gets its base type from the implementation type it is mapped to
		"/Demo/DataTypes/Temperature": "uint8 CM_Temp DegreeCelsius DC_Temp uint8",
		"/Demo/DataTypes/EngineSpeed": "uint16 CM_Speed RevolutionsPerMinute - uint16",
		"/Demo/DataTypes/Voltage":     "- CM_Voltage Volt - -",
		"/Demo/DataTypes/uint8":       "uint8 - - - -",
		// an implementation type that names another one gets what that one says
		"/Demo/DataTypes/Temp_T":   "uint8 CM_Temp DegreeCelsius - uint8",
		"/Demo/DataTypes/Status_T": "- - - - -",
		// a type that names itself
		"/Demo/DataTypes/Loop_T": "- - - - Loop_T",
	} {
		d := db.DataType(path)
		if d == nil || d.Path() != path {
			t.Fatalf("no data type %s", path)
		}
		if got := show(d.Props()); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
	temperature := db.DataType("/Demo/DataTypes/Temperature")
	if p := temperature.Props(); p.CalibrationAccess != CalibrationReadOnly || temperature.Kind != "APPLICATION-PRIMITIVE-DATA-TYPE" {
		t.Errorf("the properties of Temperature: %+v", p)
	}
	if invalid, ok := temperature.Props().InvalidValue(); !ok || invalid != 255 {
		t.Errorf("the invalid value of Temperature: %v %v", invalid, ok)
	}
	if _, ok := db.DataType("/Demo/DataTypes/Voltage").Props().InvalidValue(); ok {
		t.Error("Voltage has a value that says no value")
	}
	if db.DataType("/Demo/DataTypes/Nothing") != nil || db.DataType("/Demo/Units/Volt") != nil {
		t.Error("what is no data type is one")
	}
	if impl := db.DataType("/Demo/DataTypes/EngineStatus").Implementation(); impl == nil || impl.ShortName != "Status_T" || db.DataType("/Demo/DataTypes/Voltage").Implementation() != nil ||
		db.DataType("/Demo/DataTypes/uint8").Implementation().ShortName != "uint8" {
		t.Errorf("the implementation of EngineStatus: %+v", impl)
	}
	elements := func(path string) []string {
		var out []string
		for _, e := range db.DataType(path).Elements() {
			name := "-"
			if e.Type != nil {
				name = e.Type.ShortName
			}
			out = append(out, fmt.Sprintf("%s %s %d %s", e.ShortName, name, e.ArraySize, show(e.Props)))
		}
		return out
	}
	if got, want := elements("/Demo/DataTypes/EngineStatus"), []string{"Temperature Temperature 0 uint8 CM_Temp DegreeCelsius DC_Temp uint8", "Speed EngineSpeed 0 uint16 CM_Speed RevolutionsPerMinute - uint16"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the elements of EngineStatus: %q", got)
	}
	if got, want := elements("/Demo/DataTypes/TemperatureHistory"), []string{"Sample Temperature 8 uint8 CM_Temp DegreeCelsius DC_Temp uint8"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the elements of TemperatureHistory: %q", got)
	}
	if got, want := elements("/Demo/DataTypes/Status_T"), []string{"Temperature Temp_T 0 uint8 CM_Temp DegreeCelsius - Temp_T", "Counter - 0 uint16 - - - -", "Samples sint16 4 sint16 - - - sint16"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the elements of Status_T: %q", got)
	}
	if got := elements("/Demo/DataTypes/uint8"); len(got) != 0 {
		t.Errorf("the elements of uint8: %q", got)
	}
}

func TestCommunication(t *testing.T) {
	db := demo(t)
	var clusters []string
	for _, c := range db.Clusters() {
		baud, _ := c.Baudrate()
		fd, hasFD := c.FDBaudrate()
		line := fmt.Sprintf("%s %s %s %v %v %v:", c.Kind, c.ShortName, c.Path(), baud, fd, hasFD)
		for _, ch := range c.Channels() {
			line += " " + ch.ShortName
			for _, ft := range ch.FrameTriggerings() {
				id, hasID := ft.Identifier()
				frame := "-"
				if f := ft.Frame(); f != nil {
					frame = f.ShortName
				}
				line += fmt.Sprintf(" [%s %s 0x%X %v %v %v %v>%v]", ft.ShortName, frame, id, hasID, ft.Extended(), ft.FD(), names(ft.Senders()), names(ft.Receivers()))
			}
		}
		clusters = append(clusters, line)
	}
	if want := []string{
		"CAN Powertrain /Demo/Clusters/Powertrain 500000 2e+06 true: Channel [EngineFrame_Triggering EngineFrame 0x123 true false false [Engine]>[Gateway Dashboard]]" +
			" [AuxFrame_Triggering AuxFrame 0x18FF1234 true true true [Engine]>[Gateway]] [MuxFrame_Triggering MuxFrame 0x200 true false false [Engine]>[]]" +
			" [DiagFrame_Triggering DiagFrame 0x7E0 true false false [Gateway]>[Engine]]",
		"ETHERNET Backbone /Demo/Clusters/Backbone 0 0 false:",
		"FLEXRAY Chassis /Demo/Clusters/Chassis 0 0 false: ChannelA [ChassisFrame_Triggering ChassisFrame 0x7 true false false []>[]] [Empty_Triggering - 0x0 false false false []>[]] ChannelB",
		"LIN Body /Demo/Clusters/Body 19200 0 false: Channel [DoorFrame_Triggering DoorFrame 0x21 true false false []>[]]",
	}; !reflect.DeepEqual(clusters, want) {
		t.Errorf("clusters:\n%s", strings.Join(clusters, "\n"))
	}
	var frames []string
	for _, f := range db.Frames() {
		line := fmt.Sprintf("%s %s %d %d:", f.Kind, f.ShortName, f.Length(), len(f.Triggerings()))
		for _, m := range f.PDUs() {
			pdu := "-"
			if m.PDU != nil {
				pdu = m.PDU.Kind + " " + m.PDU.ShortName
			}
			line += fmt.Sprintf(" [%s at %d %s]", pdu, m.StartPosition, m.ByteOrder)
		}
		frames = append(frames, line)
	}
	if want := []string{
		"CAN-FRAME EngineFrame 8 1: [I-SIGNAL-I-PDU EngineData at 0 little endian]",
		"CAN-FRAME AuxFrame 16 1: [I-SIGNAL-I-PDU EngineAux at 0 little endian] [I-SIGNAL-I-PDU WideData at 64 little endian]",
		"CAN-FRAME MuxFrame 8 1: [MULTIPLEXED-I-PDU MuxData at 0 little endian]",
		"CAN-FRAME DiagFrame 8 1: [DCM-I-PDU DiagRequest at 0 little endian]",
		"FLEXRAY-FRAME ChassisFrame 32 1: [NM-PDU NetworkManagement at 0 little endian] [- at 64 little endian]",
		"LIN-UNCONDITIONAL-FRAME DoorFrame 2 1:",
	}; !reflect.DeepEqual(frames, want) {
		t.Errorf("frames:\n%s", strings.Join(frames, "\n"))
	}
	aux := db.Frames()[1]
	if aux.Path() != "/Demo/Frames/AuxFrame" || aux.Triggerings()[0].ShortName != "AuxFrame_Triggering" || aux.Triggerings()[0].Path() != "/Demo/Clusters/Powertrain/Channel/AuxFrame_Triggering" ||
		aux.Triggerings()[0].Senders()[0].Path() != "/Demo/Ecus/Engine" {
		t.Errorf("the frame %+v", aux)
	}
	whole := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	if got := aux.PDUs()[1].Bytes(whole); !bytes.Equal(got, whole[8:]) || aux.PDUs()[1].Bytes(whole[:15]) != nil || aux.PDUs()[1].Bytes(whole[:3]) != nil {
		t.Errorf("the bytes of the second PDU: %X", got)
	}
	if got := (&PDUMapping{StartPosition: 16}).Bytes(whole); !bytes.Equal(got, whole[2:]) || (&PDUMapping{StartPosition: -8}).Bytes(whole) != nil {
		t.Errorf("the bytes of a PDU without a length: %X", got)
	}

	var pdus []string
	for _, p := range db.PDUs() {
		cycle, _ := p.CycleTime()
		var in []string
		for _, f := range p.Frames() {
			in = append(in, f.ShortName)
		}
		pdus = append(pdus, fmt.Sprintf("%s %s %d %v %d %v", p.Kind, p.ShortName, p.Length(), cycle, len(p.Signals()), in))
	}
	if want := []string{"DCM-I-PDU DiagRequest 8 0s 0 [DiagFrame]", "I-SIGNAL-I-PDU EngineData 8 10ms 8 [EngineFrame]", "I-SIGNAL-I-PDU EngineAux 8 100ms 5 [AuxFrame]", "I-SIGNAL-I-PDU WideData 8 0s 1 [AuxFrame]",
		"I-SIGNAL-I-PDU MuxStatic 8 0s 1 []", "I-SIGNAL-I-PDU MuxA 8 0s 1 []", "I-SIGNAL-I-PDU MuxB 8 0s 1 []", "MULTIPLEXED-I-PDU MuxData 8 0s 0 [MuxFrame]", "NM-PDU NetworkManagement 8 0s 0 [ChassisFrame]"}; !reflect.DeepEqual(pdus, want) {
		t.Errorf("PDUs:\n%s", strings.Join(pdus, "\n"))
	}
	// a PDU whose parts take turns
	mux := db.pdu(db.Find("/Demo/Pdus/MuxData"))
	var parts []string
	for _, p := range mux.Parts() {
		parts = append(parts, fmt.Sprintf("%s %v %d", p.PDU.ShortName, p.Static, p.Selector))
	}
	selector, ok := mux.Selector()
	if want := []string{"MuxStatic true 0", "MuxA false 1", "MuxB false 2"}; !reflect.DeepEqual(parts, want) || selector != (Selector{StartPosition: 0, Length: 8, ByteOrder: LittleEndian}) || !ok || mux.Path() != "/Demo/Pdus/MuxData" {
		t.Errorf("the parts of MuxData: %q, the selector %+v, %v", parts, selector, ok)
	}
	// a part is a view of its place in the multiplexed PDU
	if part := mux.Parts()[1]; part.Element.Name != "DYNAMIC-PART-ALTERNATIVE" || part.ShortName != "" || part.Path() != "/Demo/Pdus/MuxData" {
		t.Errorf("the part MuxA: %s %s", part.Element.Name, part.Path())
	}
	if _, ok := db.PDUs()[1].Selector(); ok || len(db.PDUs()[1].Parts()) != 0 {
		t.Error("a PDU of signals has a selector")
	}

	var signals []string
	for _, s := range db.Signals()[:5] {
		init, hasInit := s.InitValue()
		p := s.Props()
		var in []string
		for _, pdu := range s.PDUs() {
			in = append(in, pdu.ShortName)
		}
		unit := "-"
		if p.Unit != nil {
			unit = p.Unit.DisplayName
		}
		signals = append(signals, fmt.Sprintf("%s %d %v %v %s %s %s %s %v", s.ShortName, s.Length(), init, hasInit, s.SystemSignal().ShortName(), p.BaseType.ShortName, p.CompuMethod.ShortName, unit, in))
	}
	if want := []string{"EngineSpeed 16 0 true EngineSpeed_Sys uint16 CM_Speed 1/min [EngineData]", "CoolantTemp 8 80 true CoolantTemp_Sys uint8 CM_Temp °C [EngineData]",
		"State 3 0 false State_Sys uint8 CM_State - [EngineData]", "Gear 4 0 false Gear_Sys uint8 CM_Gear - [EngineData]", "Torque 16 0 false Torque_Sys sint16 CM_Torque Nm [EngineData]"}; !reflect.DeepEqual(signals, want) {
		t.Errorf("signals:\n%s", strings.Join(signals, "\n"))
	}
	// what the signal says of its form on the bus comes before what its
	// system signal says
	if p := db.signal(db.Find("/Demo/Signals/Load")).Props(); p.CompuMethod.ShortName != "CM_Percent" || p.Unit.ShortName != "Percent" {
		t.Errorf("the conversion of Load: %s", p.CompuMethod.ShortName)
	}
	// a signal in a part of the package that names its types from there
	extra := db.signal(db.Find("/Demo/Signals/Extra"))
	if p := extra.Props(); extra.Path() != "/Demo/Signals/Extra" || p.BaseType == nil || p.BaseType.ShortName != "uint8" || p.CompuMethod == nil || p.CompuMethod.ShortName != "CM_Temp" || len(extra.PDUs()) != 0 {
		t.Errorf("the signal Extra: %+v", p)
	}
	var ecus []string
	for _, e := range db.ECUs() {
		ecus = append(ecus, e.ShortName+" "+e.Path())
	}
	if want := []string{"Engine /Demo/Ecus/Engine", "Gateway /Demo/Ecus/Gateway", "Dashboard /Demo/Ecus/Dashboard"}; !reflect.DeepEqual(ecus, want) {
		t.Errorf("control units %q", ecus)
	}
}

// The values of signals in a message, and a message from values.
func TestSignalValues(t *testing.T) {
	db := demo(t)
	engine := db.pdu(db.Find("/Demo/Pdus/EngineData"))
	message := []byte{0x10, 0x27, 0x8C, 0xE5, 0xFF, 0xFD, 0x85, 0x09}
	var got []string
	for _, m := range engine.Signals() {
		if m.Signal == nil {
			if _, err := m.Decode(message); err != errSignal || m.Group == nil || m.Group.ShortName() != "EngineGroup" {
				t.Errorf("the mapping of a group: %v", err)
			}
			continue
		}
		v, err := m.Decode(message)
		if err != nil {
			t.Errorf("%s: %v", m.Signal.ShortName, err)
		}
		got = append(got, fmt.Sprintf("%s at %d %s %d: %d %v %s %s", m.Signal.ShortName, m.StartPosition, m.ByteOrder, m.UpdateBit, v.Raw, v.Internal, v.Physical, v.Unit))
	}
	if want := []string{"EngineSpeed at 0 little endian -1: 10000 10000 2500 1/min", "CoolantTemp at 16 little endian -1: 140 140 30 °C", "State at 24 little endian -1: 5 5 running ",
		"Gear at 28 little endian -1: 14 14 reverse ", "Torque at 39 big endian -1: 65533 -3 -1.5 Nm", "Flags at 48 little endian -1: 133 133 lamp, hot, limp home ",
		"Counter at 56 little endian 60: 9 9 9 "}; !reflect.DeepEqual(got, want) {
		t.Errorf("the signals of EngineData:\n%s", strings.Join(got, "\n"))
	}
	if m := engine.Signal("Torque"); m == nil || m.ShortName != "Torque_Mapping" || m.TransferProperty != "PENDING" || engine.Signal("Nothing") != nil {
		t.Errorf("a signal by its name: %+v", m)
	}
	// the message again from the values
	again := make([]byte, 8)
	for name, value := range map[string]any{"EngineSpeed": 2500.0, "CoolantTemp": 30.0, "State": "running", "Gear": "reverse", "Torque": -1.5, "Counter": 9.0} {
		var err error
		if text, isText := value.(string); isText {
			err = engine.Signal(name).EncodeText(again, text)
		} else {
			err = engine.Signal(name).Encode(again, value.(float64))
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := engine.Signal("Flags").SetRaw(again, 0x85); err != nil || !bytes.Equal(again, message) {
		t.Errorf("the message again: %X (%v)", again, err)
	}
	// bits beside a signal stay
	full := bytes.Repeat([]byte{0xFF}, 8)
	if err := engine.Signal("Gear").Encode(full, 3); err != nil || !bytes.Equal(full, []byte{0xFF, 0xFF, 0xFF, 0x3F, 0xFF, 0xFF, 0xFF, 0xFF}) {
		t.Errorf("a signal written between others: %X (%v)", full, err)
	}
	if err := engine.Signal("Torque").Encode(full, 0.5); err != nil || !bytes.Equal(full, []byte{0xFF, 0xFF, 0xFF, 0x3F, 0x00, 0x01, 0xFF, 0xFF}) {
		t.Errorf("a big-endian signal written between others: %X (%v)", full, err)
	}

	aux := db.pdu(db.Find("/Demo/Pdus/EngineAux"))
	message = []byte{0x00, 0x00, 0x20, 0x41, 0x0C, 0x33, 0x96, 0x00}
	got = nil
	for _, m := range aux.Signals() {
		v, err := m.Decode(message)
		if err != nil {
			t.Errorf("%s: %v", m.Signal.ShortName, err)
		}
		got = append(got, fmt.Sprintf("%s: %d %v %.6g%s %s", m.Signal.ShortName, v.Raw, v.Internal, v.Physical.Value, v.Physical.Text, v.Unit))
	}
	if want := []string{"Ratio: 1092616192 10 10 ", "Level: 2 2 70 ", "Switch: 1 1 1on ", "Load: 51 51 20 Percent", "Pedal: 150 150 200 Percent"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the signals of EngineAux:\n%s", strings.Join(got, "\n"))
	}
	again = make([]byte, 8)
	for name, value := range map[string]float64{"Ratio": 10, "Level": 25, "Load": 20, "Pedal": 200} {
		if err := aux.Signal(name).Encode(again, value); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := aux.Signal("Switch").EncodeText(again, "on"); err != nil || !bytes.Equal(again, []byte{0x00, 0x00, 0x20, 0x41, 0x0A, 0x33, 0x96, 0x00}) {
		t.Errorf("the message again: %X (%v)", again, err) // the level 25 is the internal value 1
	}

	// a signal of 64 bits
	wide := db.pdu(db.Find("/Demo/Pdus/WideData")).Signal("Wide")
	buffer := make([]byte, 8)
	if err := wide.SetRaw(buffer, 0xFEDCBA9876543210); err != nil || !bytes.Equal(buffer, []byte{0x10, 0x32, 0x54, 0x76, 0x98, 0xBA, 0xDC, 0xFE}) {
		t.Errorf("64 bits: %X (%v)", buffer, err)
	}
	if raw, err := wide.Raw(buffer); err != nil || raw != 0xFEDCBA9876543210 {
		t.Errorf("64 bits read: %X (%v)", raw, err)
	}

	// what does not work
	counter := engine.Signal("Counter")
	for name, err := range map[string]error{
		"a message that is too short":       func() error { _, err := counter.Decode(message[:7]); return err }(),
		"a big-endian signal cut":           func() error { _, err := engine.Signal("Torque").Raw(message[:5]); return err }(),
		"a value too large":                 counter.Encode(buffer, 16),
		"a value below nothing":             counter.Encode(buffer, -1),
		"bits too many":                     counter.SetRaw(buffer, 16),
		"no number":                         counter.Encode(buffer, math.NaN()),
		"a text of a signal without texts":  counter.EncodeText(buffer, "nine"),
		"a text the signal does not have":   engine.Signal("State").EncodeText(buffer, "flying"),
		"a number where texts are":          engine.Signal("State").Encode(buffer, 5),
		"a value outside the conversion":    aux.Signal("Pedal").Encode(buffer, 500),
		"a value too large for its sign":    engine.Signal("Torque").Encode(buffer, 16384),
		"a value too small for its sign":    engine.Signal("Torque").Encode(buffer, -16384.5),
		"the mapping of a group":            engine.Signals()[7].Encode(buffer, 1),
		"the mapping of a group, as a text": engine.Signals()[7].EncodeText(buffer, "x"),
		"the mapping of a group, as bits":   engine.Signals()[7].SetRaw(buffer, 1),
		"a signal without bits":             (&SignalMapping{Signal: &Signal{View: View{Element: &Element{}, db: db}}}).SetRaw(buffer, 0),
		"a signal before the message":       (&SignalMapping{StartPosition: -1, Signal: counter.Signal}).SetRaw(buffer, 0),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	// a value that the conversion does not know: the bits are read all the same
	v, err := aux.Signal("Level").Decode([]byte{0, 0, 0, 0, 0xFF, 0, 0, 0})
	if err != nil || v.Raw != 3 {
		t.Errorf("level 3: %+v (%v)", v, err)
	}
	if v, err := aux.Signal("Pedal").Decode([]byte{0, 0, 0, 0, 0, 0, 0xFF, 0}); err == nil || v.Raw != 255 || v.Internal != 255 || !strings.HasPrefix(err.Error(), "the signal Pedal: ") {
		t.Errorf("a pedal beyond its conversion: %+v (%v)", v, err)
	}
}

// The numbers bits are by a base type, and back.
func TestInternalValues(t *testing.T) {
	signed := func(encoding string) *BaseType { return &BaseType{Encoding: encoding} }
	for _, c := range []struct {
		raw    uint64
		length int
		base   *BaseType
		want   float64
	}{
		{0xFF, 8, nil, 255}, {0xFF, 8, signed("NONE"), 255}, {0xFF, 8, signed("2C"), -1}, {0x7F, 8, signed("2C"), 127}, {0x80, 8, signed("2C"), -128},
		{0x85, 8, signed("SM"), -5}, {0x05, 8, signed("SM"), 5}, {0xFA, 8, signed("1C"), -5}, {0x7, 3, signed("2C"), -1}, {0x3, 3, signed("2C"), 3},
		{0xFFFFFFFFFFFFFFFE, 64, signed("2C"), -2}, {0x4000000000000000, 63, signed("2C"), -4611686018427387904}, {0x41200000, 32, signed("IEEE754"), 10},
		{0x400921FB54442D18, 64, signed("IEEE754"), math.Pi}, {0x3C00, 16, signed("IEEE754"), 15360}, // a float of 16 bits is none: the bits as a number
	} {
		if got := internalOf(c.raw, c.length, c.base); got != c.want {
			t.Errorf("%X in %d bits (%+v) is %v, want %v", c.raw, c.length, c.base, got, c.want)
		}
		if c.length == 16 && c.base.Float() {
			continue
		}
		if raw, err := rawOf(c.want, c.length, c.base); err != nil || raw != c.raw {
			t.Errorf("%v in %d bits (%+v) is written as %X (%v), want %X", c.want, c.length, c.base, raw, err, c.raw)
		}
	}
	for _, c := range []struct {
		internal float64
		length   int
		base     *BaseType
	}{{256, 8, nil}, {-1, 8, nil}, {128, 8, signed("2C")}, {-129, 8, signed("2C")}, {-128, 8, signed("SM")}, {-128, 8, signed("1C")}, {math.Ldexp(1, 64), 64, nil}, {math.Ldexp(1, 63), 64, signed("2C")},
		{math.Inf(1), 8, nil}, {math.NaN(), 8, nil}} {
		if raw, err := rawOf(c.internal, c.length, c.base); err == nil {
			t.Errorf("%v in %d bits (%+v) is written as %X", c.internal, c.length, c.base, raw)
		}
	}
	if raw, err := rawOf(2.5, 8, nil); err != nil || raw != 3 {
		t.Errorf("2.5 is written as %d (%v)", raw, err)
	}
	if raw, err := rawOf(-math.Ldexp(1, 63), 64, signed("2C")); err != nil || raw != 1<<63 {
		t.Errorf("the least number of 64 bits is written as %X (%v)", raw, err)
	}
}

func TestComponents(t *testing.T) {
	db := demo(t)
	var components []string
	for _, c := range db.Components() {
		line := string(c.Kind) + " " + c.ShortName + ":"
		for _, p := range c.Ports() {
			name := "-"
			if p.Interface != nil {
				name = p.Interface.ShortName
			}
			line += fmt.Sprintf(" %s %s %s,", p.ShortName, p.Direction, name)
		}
		components = append(components, line)
	}
	if want := []string{
		"APPLICATION EngineControl: Status P EngineStatus_I, Coolant R Temperature_I, Memory R Memory_I, Calibration R Calibration_I, Stored PR Stored_I, Lost R -, Late P Temperature_I,",
		"COMPOSITION Engine: Status P EngineStatus_I, Calibration R Calibration_I, In R Temperature_I, Through P Temperature_I,",
		"SENSOR-ACTUATOR TempSensor: Out P Temperature_I,",
		"SERVICE NvM: Blocks P Memory_I,",
	}; !reflect.DeepEqual(components, want) {
		t.Errorf("components:\n%s", strings.Join(components, "\n"))
	}
	control := db.Component("/Demo/Components/EngineControl")
	if control == nil || control.Path() != "/Demo/Components/EngineControl" || db.Component("/Demo/Components/Nothing") != nil || db.Component("/Demo/Interfaces/Memory_I") != nil {
		t.Fatalf("the component by its path: %+v", control)
	}
	// the runnables of both parts of the component
	var runnables, events []string
	for _, r := range control.Runnables() {
		runnables = append(runnables, fmt.Sprintf("%s %s %v %v %s", r.ShortName, r.Symbol, r.MinStartInterval, r.Concurrent, r.Path()))
	}
	for _, e := range control.Events() {
		events = append(events, fmt.Sprintf("%s %s %s %v %s", e.ShortName, e.Kind, nameOf(e.Runnable), e.Period, e.Runnable.Path()))
	}
	if want := []string{"Step EngineControl_Step 5ms false /Demo/Components/EngineControl/Behavior/Step", "Init EngineControl_Init 0s true /Demo/Components/EngineControl/Behavior/Init",
		"Shutdown EngineControl_Shutdown 0s false /Demo/Components/EngineControl/Behavior/Shutdown"}; !reflect.DeepEqual(runnables, want) {
		t.Errorf("runnables %q", runnables)
	}
	if want := []string{"Every10ms TIMING-EVENT Step 10ms /Demo/Components/EngineControl/Behavior/Step", "AtStart INIT-EVENT Init 0s /Demo/Components/EngineControl/Behavior/Init"}; !reflect.DeepEqual(events, want) {
		t.Errorf("events %q", events)
	}
	// a composition
	engine := db.Component("/Demo/Components/Engine")
	var inside, connectors []string
	for _, p := range engine.Prototypes() {
		name := "-"
		if p.Type != nil {
			name = string(p.Type.Kind) + " " + p.Type.ShortName
		}
		inside = append(inside, p.ShortName+" "+name)
	}
	for _, k := range engine.Connectors() {
		connectors = append(connectors, fmt.Sprintf("%s %s %s.%s>%s.%s %s", k.ShortName, k.Kind, nameOf(k.ProviderComponent), nameOf(k.ProviderPort), nameOf(k.RequesterComponent), nameOf(k.RequesterPort), nameOf(k.OuterPort)))
	}
	if want := []string{"control APPLICATION EngineControl", "sensor SENSOR-ACTUATOR TempSensor", "ghost -"}; !reflect.DeepEqual(inside, want) {
		t.Errorf("the components inside: %q", inside)
	}
	if want := []string{"SensorToControl ASSEMBLY sensor.Out>control.Coolant ", "StatusOut DELEGATION control.Status>. Status", "CalibrationIn DELEGATION .>control.Calibration Calibration",
		"Straight PASS-THROUGH .Through>.In "}; !reflect.DeepEqual(connectors, want) {
		t.Errorf("connectors %q", connectors)
	}
	if len(control.Prototypes()) != 0 || len(control.Connectors()) != 0 || len(engine.Runnables()) != 0 || len(engine.Events()) != 0 {
		t.Error("a component has what only another kind has")
	}
	// the ends of a connector are the prototypes inside and the ports of their types
	assembly := engine.Connectors()[0]
	if assembly.ProviderComponent.Path() != "/Demo/Components/Engine/sensor" || assembly.ProviderComponent.Type.ShortName != "TempSensor" ||
		assembly.ProviderPort.Path() != "/Demo/Components/TempSensor/Out" || assembly.ProviderPort.Direction != PortProvided || assembly.ProviderPort.Interface.ShortName != "Temperature_I" ||
		assembly.RequesterPort.Direction != PortRequired || assembly.Kind != ConnectorAssembly || engine.Connectors()[1].OuterPort.Path() != "/Demo/Components/Engine/Status" {
		t.Errorf("the ends of %s", assembly.ShortName)
	}

	var interfaces []string
	for _, i := range db.Interfaces() {
		line := fmt.Sprintf("%s %s %v:", i.Kind, i.ShortName, i.IsService)
		if i.Path() != "/Demo/Interfaces/"+i.ShortName {
			t.Errorf("the path of %s: %s", i.ShortName, i.Path())
		}
		for _, d := range i.DataElements() {
			line += " " + d.ShortName + " " + d.Type.ShortName + ","
		}
		for _, op := range i.Operations() {
			line += " " + op.ShortName + "("
			for _, a := range op.Arguments {
				line += string(a.Direction) + " " + a.ShortName + " " + a.Type.ShortName + ","
			}
			line += fmt.Sprintf(") %v", names(op.PossibleErrors))
		}
		interfaces = append(interfaces, line)
	}
	if want := []string{
		"CLIENT-SERVER Memory_I true: Read(IN Block uint16,OUT Data Status_T,) [E_NOT_OK E_BUSY] Erase() []",
		"MODE-SWITCH Mode_I false:",
		"NV-DATA Stored_I false: Counter uint16,",
		"PARAMETER Calibration_I false: Limit Temperature,",
		"SENDER-RECEIVER EngineStatus_I false: Status EngineStatus, History TemperatureHistory,",
		"SENDER-RECEIVER Temperature_I false: Value Temperature,",
		"TRIGGER Trigger_I false:",
	}; !reflect.DeepEqual(interfaces, want) {
		t.Errorf("interfaces:\n%s", strings.Join(interfaces, "\n"))
	}
	memory := db.Interface("/Demo/Interfaces/Memory_I")
	var errs []string
	for _, e := range memory.Errors() {
		code, ok := e.Code()
		errs = append(errs, fmt.Sprintf("%s %d %v %s", e.ShortName, code, ok, e.Path()))
	}
	if want := []string{"E_NOT_OK 1 true /Demo/Interfaces/Memory_I/E_NOT_OK", "E_BUSY 2 true /Demo/Interfaces/Memory_I/E_BUSY"}; memory.Path() != "/Demo/Interfaces/Memory_I" || !reflect.DeepEqual(errs, want) ||
		db.Interface("/Demo/Interfaces/Temperature_I").Errors() != nil || db.Interface("/Demo/Interfaces/Nothing") != nil || db.Interface("/Demo/Components/Engine") != nil || memory.Kind != InterfaceClientServer {
		t.Errorf("the errors of Memory_I: %q", errs)
	}
	if op := memory.Operations()[0]; op.Path() != "/Demo/Interfaces/Memory_I/Read" || op.Arguments[0].Direction != ArgumentIn || op.PossibleErrors[1].Path() != "/Demo/Interfaces/Memory_I/E_BUSY" {
		t.Errorf("the operation %s", op.ShortName)
	}
	// who has an interface
	var users []string
	for _, u := range db.Interface("/Demo/Interfaces/Temperature_I").Users() {
		users = append(users, u.Component.ShortName+"."+u.Port.ShortName+" "+string(u.Port.Direction))
	}
	if want := []string{"EngineControl.Coolant R", "TempSensor.Out P", "Engine.In R", "Engine.Through P", "EngineControl.Late P"}; !reflect.DeepEqual(users, want) {
		t.Errorf("the users of Temperature_I: %q", users)
	}
	// what is among the ports and is none (no schema has it there) is passed over
	odd := snippet(t, "<APPLICATION-SW-COMPONENT-TYPE><SHORT-NAME>C</SHORT-NAME><PORTS><PORT-GROUP><SHORT-NAME>G</SHORT-NAME></PORT-GROUP><P-PORT-PROTOTYPE><SHORT-NAME>P</SHORT-NAME></P-PORT-PROTOTYPE></PORTS></APPLICATION-SW-COMPONENT-TYPE>")
	if ports := odd.Component("/C").Ports(); len(ports) != 1 || ports[0].ShortName != "P" || ports[0].Interface != nil {
		t.Errorf("the ports beside something else: %+v", ports)
	}
}

func TestDiagnostics(t *testing.T) {
	db := demo(t)
	var codes []string
	for _, d := range db.DTCs() {
		code, ok := d.TroubleCode()
		codes = append(codes, fmt.Sprintf("%s %s 0x%06X %v %s %v", d.Kind, d.ShortName, code, ok, d.Severity, names(d.Events())))
	}
	if want := []string{"DIAGNOSTIC-TROUBLE-CODE-J-1939 SPN110 0x00006E true  []", "DIAGNOSTIC-TROUBLE-CODE-OBD P0562 0x000562 true  []", "DIAGNOSTIC-TROUBLE-CODE-UDS P0115 0x011500 true CHECK-AT-NEXT-HALT [CoolantSensorShort CoolantSensorOpen]",
		"DIAGNOSTIC-TROUBLE-CODE-UDS U0100 0xC10000 true  [BusOff]", "DIAGNOSTIC-TROUBLE-CODE-UDS Unnumbered 0x000000 false  []"}; !reflect.DeepEqual(codes, want) || db.DTCs()[2].Path() != "/Demo/Diagnostics/P0115" {
		t.Errorf("trouble codes:\n%s", strings.Join(codes, "\n"))
	}
	if d := db.DTCs()[2]; d.Severity != SeverityCheckAtNextHalt || d.Events()[0].Path() != "/Demo/Diagnostics/CoolantSensorShort" {
		t.Errorf("the trouble code %s", d.ShortName)
	}
	var dids []string
	for _, d := range db.DIDs() {
		id, ok := d.ID()
		line := fmt.Sprintf("%s 0x%04X %v %d:", d.ShortName, id, ok, d.Length())
		for _, e := range d.DataElements() {
			method := "-"
			if e.Props.CompuMethod != nil {
				method = e.Props.CompuMethod.ShortName
			}
			line += fmt.Sprintf(" %s %d+%d*%d %s,", e.ShortName, e.BitOffset, e.BitLength, e.ArraySize, method)
		}
		dids = append(dids, line)
	}
	if want := []string{"VIN 0xF190 true 17: Characters 0+8*17 -,", "Temperatures 0x1001 true 4: Coolant 0+8*0 CM_Temp, Oil 8+8*0 CM_Temp, Torque 16+16*0 CM_Torque, Unknown 32+0*0 -,", "Empty 0x0000 false 0:"}; !reflect.DeepEqual(dids, want) ||
		db.DIDs()[0].Path() != "/Demo/Diagnostics/VIN" {
		t.Errorf("data identifiers:\n%s", strings.Join(dids, "\n"))
	}
	var rest []string
	for _, r := range db.Routines() {
		id, ok := r.ID()
		rest = append(rest, fmt.Sprintf("routine %s 0x%04X %v %v %v %v", r.ShortName, id, ok, r.Start, r.Stop, r.Result))
	}
	for _, s := range db.DiagSessions() {
		id, ok := s.ID()
		rest = append(rest, fmt.Sprintf("session %s %d %v %v %v", s.ShortName, id, ok, s.P2, s.P2Star))
	}
	for _, l := range db.SecurityLevels() {
		rest = append(rest, fmt.Sprintf("level %s %d %d", l.ShortName, l.SeedSize, l.KeySize))
	}
	if want := []string{"routine SelfTest 0x0203 true true false true", "routine Erase 0xFF00 true true true false", "session Default 1 true 50ms 5s", "session Extended 3 true 50ms 5s", "level Unlocked 4 4"}; !reflect.DeepEqual(rest, want) {
		t.Errorf("routines, sessions and levels:\n%s", strings.Join(rest, "\n"))
	}
	var services []string
	for _, s := range db.DiagServices() {
		line := fmt.Sprintf("%s %s 0x%02X", s.Kind, s.ShortName, s.SID)
		if d := s.DID(); d != nil {
			line += " did " + d.ShortName
		}
		if r := s.Routine(); r != nil {
			line += " routine " + r.ShortName
		}
		if x := s.Session(); x != nil {
			line += " session " + x.ShortName
		}
		if l := s.SecurityLevel(); l != nil {
			line += " level " + l.ShortName
		}
		sessions, levels := []string{}, []string{}
		access := s.Access()
		if access != nil {
			sessions, levels = names(access.Sessions()), names(access.SecurityLevels())
		}
		services = append(services, line+fmt.Sprintf(" %v %v %v", sessions, levels, access == nil))
	}
	if want := []string{
		"CUSTOM-SERVICE-CLASS OlderCustom 0xBB [Extended] [Unlocked] false", // the class is the service, as older releases write it
		"CUSTOM-SERVICE-INSTANCE Special 0xBA [] [] true",
		"DE-AUTHENTICATION Leave 0x29 [] [] false",
		"READ-DATA-BY-IDENTIFIER Read_VIN 0x22 did VIN [] [] false",
		"READ-DATA-BY-IDENTIFIER Read_Temperatures 0x22 did Temperatures [] [] true",
		"ROUTINE-CONTROL Run_SelfTest 0x31 routine SelfTest [Extended] [Unlocked] false",
		"SECURITY-ACCESS Unlock 0x27 level Unlocked [] [] false",
		"SESSION-CONTROL Enter_Extended 0x10 session Extended [] [] false",
		"WRITE-DATA-BY-IDENTIFIER Write_VIN 0x2E did VIN [Extended] [Unlocked] false",
	}; !reflect.DeepEqual(services, want) || db.DiagServices()[3].Path() != "/Demo/Diagnostics/Read_VIN" {
		t.Errorf("services:\n%s", strings.Join(services, "\n"))
	}
	if access := db.DiagServices()[0].Access(); access.Path() != "/Demo/Diagnostics/Extended_Unlocked" || access.Sessions()[0].Path() != "/Demo/Diagnostics/Extended" ||
		access.SecurityLevels()[0].Path() != "/Demo/Diagnostics/Unlocked" {
		t.Errorf("the permission of %s", db.DiagServices()[0].ShortName)
	}
}

// A database is read by many at once.
func TestAtOnce(t *testing.T) {
	db := demo(t)
	done := make(chan bool)
	for i := 0; i < 8; i++ {
		go func() {
			for _, m := range db.CompuMethods() {
				m.ToPhysical(1)
			}
			for _, p := range db.PDUs() {
				for _, s := range p.Signals() {
					s.Decode(make([]byte, 8))
				}
			}
			for _, d := range db.DataTypes() {
				d.Props()
			}
			done <- true
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}

// The tree of elements by itself, and the corners of the views that
// the test files do not reach.
func TestElementsAndCorners(t *testing.T) {
	db := snippet(t, `<AR-PACKAGE><SHORT-NAME>P</SHORT-NAME><DESC><L-2 L="EN">first <B>bold</B> last</L-2></DESC><ELEMENTS>
		<I-SIGNAL-I-PDU><SHORT-NAME>Pdu</SHORT-NAME><I-SIGNAL-TO-PDU-MAPPINGS><I-SIGNAL-TO-I-PDU-MAPPING><SHORT-NAME>M</SHORT-NAME><PACKING-BYTE-ORDER>OPAQUE</PACKING-BYTE-ORDER></I-SIGNAL-TO-I-PDU-MAPPING></I-SIGNAL-TO-PDU-MAPPINGS></I-SIGNAL-I-PDU>
		<CAN-CLUSTER><SHORT-NAME>C</SHORT-NAME><PHYSICAL-CHANNELS><CAN-PHYSICAL-CHANNEL><SHORT-NAME>Ch</SHORT-NAME><FRAME-TRIGGERINGS>
			<CAN-FRAME-TRIGGERING><SHORT-NAME>Negative</SHORT-NAME><IDENTIFIER>-1</IDENTIFIER></CAN-FRAME-TRIGGERING><CAN-FRAME-TRIGGERING><SHORT-NAME>Text</SHORT-NAME><IDENTIFIER>x</IDENTIFIER></CAN-FRAME-TRIGGERING>
			<CAN-FRAME-TRIGGERING><SHORT-NAME>Large</SHORT-NAME><IDENTIFIER>0x1FFFFFFFF</IDENTIFIER><FRAME-PORT-REFS><FRAME-PORT-REF DEST="FRAME-PORT">/P/Loose</FRAME-PORT-REF></FRAME-PORT-REFS></CAN-FRAME-TRIGGERING>
		</FRAME-TRIGGERINGS></CAN-PHYSICAL-CHANNEL></PHYSICAL-CHANNELS></CAN-CLUSTER>
		<FRAME-PORT><SHORT-NAME>Loose</SHORT-NAME><COMMUNICATION-DIRECTION>OUT</COMMUNICATION-DIRECTION></FRAME-PORT>
		<DIAGNOSTIC-DATA-IDENTIFIER><SHORT-NAME>Did</SHORT-NAME><DATA-ELEMENTS><DIAGNOSTIC-PARAMETER><BIT-OFFSET>0</BIT-OFFSET></DIAGNOSTIC-PARAMETER></DATA-ELEMENTS></DIAGNOSTIC-DATA-IDENTIFIER>
		<SENDER-RECEIVER-INTERFACE><SHORT-NAME>I</SHORT-NAME></SENDER-RECEIVER-INTERFACE>
		<R-PORT-PROTOTYPE><SHORT-NAME>Stray</SHORT-NAME><REQUIRED-INTERFACE-TREF DEST="SENDER-RECEIVER-INTERFACE">/P/I</REQUIRED-INTERFACE-TREF></R-PORT-PROTOTYPE>
		<PORT-INTERFACE-MAPPING-SET><SHORT-NAME>Other</SHORT-NAME><X-REF DEST="SENDER-RECEIVER-INTERFACE">/P/I</X-REF></PORT-INTERFACE-MAPPING-SET>
		</ELEMENTS></AR-PACKAGE>`)
	desc := db.Find("/P").Child("DESC")
	if got := desc.PlainText(); got != "first last bold" || desc.Child("L-2").Parent() != desc || desc.Child("L-2").Attr("L") != "EN" || desc.Attr("L") != "" {
		t.Errorf("the text of the description: %q", got)
	}
	typed := &Element{Name: "X", Attrs: []Attr{{"xsi:type", "T"}}}
	if typed.Type() != "T" || desc.Type() != "" {
		t.Errorf("the type an element declares: %q", typed.Type())
	}
	var none *Element
	if none.Type() != "" || none.PlainText() != "" || none.Attr("x") != "" || none.Child("x") != nil || none.All("x") != nil || none.Value("x") != "" || none.ShortName() != "" || childrenOf(none) != nil || variant(none) != nil {
		t.Error("no element has something")
	}
	if m := db.PDUs()[0].Signals()[0]; m.ByteOrder != Opaque || m.ByteOrder.String() != "opaque" || BigEndian.String() != "big endian" || ByteOrder(7).String() != "ByteOrder(7)" {
		t.Errorf("the byte order %s", m.ByteOrder)
	}
	for _, ft := range db.Clusters()[0].Channels()[0].FrameTriggerings() {
		if id, ok := ft.Identifier(); ok {
			t.Errorf("the identifier of %s is %d", ft.ShortName, id)
		}
		// a port that belongs to no control unit names no sender
		if len(ft.Senders()) != 0 {
			t.Errorf("senders %v", ft.Senders())
		}
	}
	if d := db.DIDs()[0]; len(d.DataElements()) != 0 || d.Length() != 0 {
		t.Error("a parameter without a data element is one")
	}
	// a port outside a component and a reference that is no port are no users
	if users := db.Interfaces()[0].Users(); len(users) != 0 {
		t.Errorf("users %v", users)
	}
	if p := (&Signal{View: View{Element: &Element{}}}).Props(); p.BaseType != nil {
		t.Error("a signal without a database has properties")
	}
	if db.firstPart(&Element{Name: "X"}).Name != "X" || owner(nil, "X") != nil || db.fileName(&Element{}) != "" {
		t.Error("the first part of an element that is in no file")
	}
	// a signal without a database is read as bits without a conversion
	length := &Element{Name: "I-SIGNAL", Children: []*Element{{Name: "LENGTH", Text: "8"}}}
	if v, err := (&SignalMapping{Signal: &Signal{View: View{Element: length}}}).Decode([]byte{5}); err != nil || v.Raw != 5 || v.Physical.Value != 5 {
		t.Errorf("a signal without a database: %+v (%v)", v, err)
	}
}

// Every view has the common part; views are not compared, values are.
func TestViewsAndValues(t *testing.T) {
	var none *View
	if none.Path() != "" || (&Signal{}).Path() != "" || (&View{Element: &Element{Name: "X"}}).Path() != "" {
		t.Error("a view without a database has a path")
	}
	for _, v := range []any{Cluster{}, Channel{}, FrameTriggering{}, Frame{}, PDUMapping{}, PDU{}, SignalMapping{}, PDUPart{}, Signal{}, ECU{}, CompuMethod{}, Unit{}, BaseType{},
		Limits{}, DataConstr{}, DataProps{}, DataType{}, TypeElement{}, Component{}, Port{}, Interface{}, DataElement{}, Operation{}, ApplicationError{}, Runnable{}, Event{},
		Prototype{}, Connector{}, PortUse{}, DTC{}, DiagEvent{}, DID{}, DIDElement{}, Routine{}, DiagSession{}, SecurityLevel{}, DiagService{}, AccessPermission{}, View{},
		File{}, Element{}} {
		if reflect.TypeOf(v).Comparable() {
			t.Errorf("%T can be compared", v)
		}
	}
	for _, v := range []any{Attr{}, Physical{}, TextEntry{}, SignalValue{}, Selector{}, Warning{}, ByteOrder(0), BusKind(""), TransferProperty(""), CompuCategory(""),
		CalibrationAccess(""), ComponentKind(""), PortDirection(""), InterfaceKind(""), ArgumentDirection(""), ConnectorKind(""), Severity("")} {
		if !reflect.TypeOf(v).Comparable() {
			t.Errorf("%T cannot be compared", v)
		}
	}
	if (Warning{File: "a.arxml", Message: "m"}).String() != "a.arxml: m" || (Warning{Message: "m"}).String() != "m" {
		t.Error("warnings as text")
	}
	// what a view names and is in none of the files is left out or nil
	db := snippet(t, `<AR-PACKAGE><SHORT-NAME>P</SHORT-NAME><ELEMENTS>
		<CLIENT-SERVER-INTERFACE><SHORT-NAME>I</SHORT-NAME><OPERATIONS><CLIENT-SERVER-OPERATION><SHORT-NAME>Op</SHORT-NAME><POSSIBLE-ERROR-REFS>
			<POSSIBLE-ERROR-REF DEST="APPLICATION-ERROR">/P/Gone</POSSIBLE-ERROR-REF></POSSIBLE-ERROR-REFS></CLIENT-SERVER-OPERATION></OPERATIONS>
			<POSSIBLE-ERRORS><APPLICATION-ERROR><SHORT-NAME>E</SHORT-NAME></APPLICATION-ERROR></POSSIBLE-ERRORS></CLIENT-SERVER-INTERFACE>
		<APPLICATION-SW-COMPONENT-TYPE><SHORT-NAME>C</SHORT-NAME><INTERNAL-BEHAVIORS><SWC-INTERNAL-BEHAVIOR><SHORT-NAME>B</SHORT-NAME><EVENTS>
			<TIMING-EVENT><SHORT-NAME>T</SHORT-NAME><START-ON-EVENT-REF DEST="RUNNABLE-ENTITY">/P/I</START-ON-EVENT-REF><PERIOD>1e99</PERIOD></TIMING-EVENT></EVENTS>
		</SWC-INTERNAL-BEHAVIOR></INTERNAL-BEHAVIORS></APPLICATION-SW-COMPONENT-TYPE>
		<DIAGNOSTIC-READ-DATA-BY-IDENTIFIER><SHORT-NAME>S</SHORT-NAME><ACCESS-PERMISSION-REF DEST="DIAGNOSTIC-ACCESS-PERMISSION">/P/I</ACCESS-PERMISSION-REF></DIAGNOSTIC-READ-DATA-BY-IDENTIFIER>
		<UNIT><SHORT-NAME>U</SHORT-NAME></UNIT>
		</ELEMENTS></AR-PACKAGE>`)
	i := db.Interface("/P/I")
	if op := i.Operations()[0]; len(op.PossibleErrors) != 0 || i.Kind != InterfaceClientServer {
		t.Errorf("the errors of an operation: %d", len(op.PossibleErrors))
	}
	if _, ok := i.Errors()[0].Code(); ok {
		t.Error("an error without a code has one")
	}
	if e := db.Component("/P/C").Events()[0]; e.Runnable != nil || e.Period != 0 || e.Path() != "/P/C/B/T" {
		t.Errorf("an event that starts what is no runnable: %+v", e)
	}
	if s := db.DiagServices()[0]; s.Access() != nil {
		t.Error("a service names a permission that is none")
	}
	if _, ok := db.Units()[0].Factor(); ok || db.Units()[0].DisplayName != "U" {
		t.Error("a unit without a factor has one")
	}
}

// Files in UTF-16, as some tools write them.
func TestUTF16(t *testing.T) {
	text := `<?xml version="1.0" encoding="UTF-16"?><AUTOSAR><UNIT><SHORT-NAME>°C</SHORT-NAME></UNIT></AUTOSAR>`
	for name, big := range map[string]bool{"little endian": false, "big endian": true} {
		data := []byte{0xFF, 0xFE}
		if big {
			data = []byte{0xFE, 0xFF}
		}
		for _, r := range text {
			if big {
				data = append(data, byte(r>>8), byte(r))
			} else {
				data = append(data, byte(r), byte(r>>8))
			}
		}
		db, err := ReadDocuments(Document{Name: "x.arxml", Data: data})
		if err != nil || db.Find("/°C") == nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := ReadDocuments(Document{Name: "x.arxml", Data: data[:len(data)-1]}); err == nil {
			t.Errorf("%s: half a character is read", name)
		}
		// the decoder of the standard library reads it the same way
		converted, _ := toUTF8(data)
		if root, err := slowParse(converted); err != nil || root.Child("UNIT").ShortName() != "°C" {
			t.Errorf("%s by the decoder: %v", name, err)
		}
	}
	// a file in a single-byte coding with a character of the upper half of Windows-1252
	db, err := ReadDocuments(Document{Name: "x.arxml", Data: []byte("<?xml version=\"1.0\" encoding=\"windows-1252\"?><AUTOSAR><UNIT><SHORT-NAME>\x80</SHORT-NAME></UNIT></AUTOSAR>")})
	if err != nil || db.Find("/€") == nil {
		t.Errorf("Windows-1252: %v", err)
	}
}

// A folder with a file that cannot be read.
func TestUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(dir+"/nowhere", dir+"/broken.arxml"); err != nil {
		return // no links on this system
	}
	if _, err := ReadFiles(dir); err == nil {
		t.Error("a link that leads nowhere is read")
	}
	if _, err := ReadFiles(t.TempDir()); err == nil {
		t.Error("an empty folder is a database")
	}
}

// A panic while a file is read becomes an error of that file.
func TestGuarded(t *testing.T) {
	if err := guarded(func() error { return nil }); err != nil {
		t.Error(err)
	}
	var list []int
	if err := guarded(func() error { return fmt.Errorf("%d", list[3]) }); err == nil || !strings.Contains(err.Error(), "index out of range") {
		t.Errorf("a panic: %v", err)
	}
}
