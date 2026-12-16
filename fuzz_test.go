package arxmlReader

import (
	"bytes"
	"math"
	"math/bits"
	"os"
	"strconv"
	"testing"
)

// FuzzRead reads any text as an ARXML file: it is refused or gives a
// database whose views can be asked for everything, whose elements all
// have a path that leads back to them, and reading the same text again
// gives the same warnings.
func FuzzRead(f *testing.F) {
	for _, name := range testFiles {
		data, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add([]byte(`<AUTOSAR><AR-PACKAGES><AR-PACKAGE><SHORT-NAME>P</SHORT-NAME><REFERENCE-BASES><REFERENCE-BASE><SHORT-LABEL>b</SHORT-LABEL><IS-DEFAULT>true</IS-DEFAULT><BASE-IS-THIS-PACKAGE>true</BASE-IS-THIS-PACKAGE>` +
		`</REFERENCE-BASE></REFERENCE-BASES><ELEMENTS><I-SIGNAL><SHORT-NAME>S</SHORT-NAME><LENGTH>70</LENGTH><SYSTEM-SIGNAL-REF DEST="SYSTEM-SIGNAL" BASE="b">S</SYSTEM-SIGNAL-REF></I-SIGNAL>` +
		`<I-SIGNAL-I-PDU><SHORT-NAME>S</SHORT-NAME><LENGTH>-1</LENGTH><I-SIGNAL-TO-PDU-MAPPINGS><I-SIGNAL-TO-I-PDU-MAPPING><I-SIGNAL-REF DEST="I-SIGNAL">/P/S</I-SIGNAL-REF><START-POSITION>4000000000</START-POSITION>` +
		`</I-SIGNAL-TO-I-PDU-MAPPING></I-SIGNAL-TO-PDU-MAPPINGS></I-SIGNAL-I-PDU></ELEMENTS></AR-PACKAGE></AR-PACKAGES></AUTOSAR>`))
	f.Add([]byte(`<AUTOSAR><IMPLEMENTATION-DATA-TYPE><SHORT-NAME>A</SHORT-NAME><SW-DATA-DEF-PROPS><SW-DATA-DEF-PROPS-VARIANTS><SW-DATA-DEF-PROPS-CONDITIONAL>` +
		`<IMPLEMENTATION-DATA-TYPE-REF DEST="IMPLEMENTATION-DATA-TYPE">/A</IMPLEMENTATION-DATA-TYPE-REF></SW-DATA-DEF-PROPS-CONDITIONAL></SW-DATA-DEF-PROPS-VARIANTS></SW-DATA-DEF-PROPS>` +
		`<SUB-ELEMENTS><IMPLEMENTATION-DATA-TYPE-ELEMENT><SHORT-NAME>A</SHORT-NAME><ARRAY-SIZE>0x7FFFFFFF</ARRAY-SIZE></IMPLEMENTATION-DATA-TYPE-ELEMENT></SUB-ELEMENTS></IMPLEMENTATION-DATA-TYPE></AUTOSAR>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		db, err := ReadDocuments(Document{Name: "a.arxml", Data: data})
		if err != nil {
			return
		}
		askAll(db)
		db.Files[0].Root.walk(func(e *Element) {
			db.Target(e)
			db.Referrers(e)
			db.FileOf(e)
			e.PlainText()
			if name := e.ShortName(); name != "" {
				path := db.Path(e)
				found := false
				for _, part := range db.FindAll(path) {
					found = found || part == e
				}
				if !found || db.Find(path) == nil {
					t.Fatalf("the %s %s has the path %s and is not found by it", e.Name, name, path)
				}
			}
		})
		for _, kind := range db.Kinds() {
			if len(db.Elements(kind)) == 0 {
				t.Fatalf("the kind %s has no elements", kind)
			}
		}
		again, err := ReadDocuments(Document{Name: "a.arxml", Data: data})
		if err != nil {
			t.Fatalf("read once and refused the second time: %v", err)
		}
		first, second := db.Warnings(), again.Warnings()
		if len(first) != len(second) || db.SkippedWarnings() != again.SkippedWarnings() {
			t.Fatalf("%d warnings, then %d", len(first), len(second))
		}
		for i := range first {
			// the same text about the element at the same place
			if first[i].String() != second[i].String() || db.Path(first[i].Element) != again.Path(second[i].Element) {
				t.Fatalf("warning %d: %q, then %q", i, first[i], second[i])
			}
		}
	})
}

// FuzzSignal writes the bits of a signal of any length at any place of
// a message, in either byte order: it is refused, or the bits are read
// again, and no bit beside the signal has changed.
func FuzzSignal(f *testing.F) {
	f.Add(uint16(0), uint8(16), false, uint64(10000), uint8(0x00))
	f.Add(uint16(39), uint8(16), true, uint64(0xFFFD), uint8(0xFF))
	f.Add(uint16(60), uint8(64), false, uint64(math.MaxUint64), uint8(0xAA))
	f.Add(uint16(7), uint8(1), true, uint64(1), uint8(0x55))
	f.Fuzz(func(t *testing.T, start uint16, length uint8, big bool, raw uint64, fill uint8) {
		signal := &Signal{View: View{ShortName: "S", Element: &Element{Name: "I-SIGNAL", Children: []*Element{{Name: "LENGTH", Text: strconv.Itoa(int(length))}}}}}
		m := &SignalMapping{StartPosition: int(start), Signal: signal}
		if big {
			m.ByteOrder = BigEndian
		}
		if length >= 1 && length < 64 {
			raw &= 1<<length - 1
		}
		message := bytes.Repeat([]byte{fill}, 24)
		if err := m.SetRaw(message, raw); err != nil {
			if !bytes.Equal(message, bytes.Repeat([]byte{fill}, 24)) {
				t.Fatalf("refused (%v) and the message is %X", err, message)
			}
			return
		}
		if got, err := m.Raw(message); err != nil || got != raw {
			t.Fatalf("%d bits at %d, big endian %v: %X written and %X read (%v)", length, start, big, raw, got, err)
		}
		// the bits that differ from the message before are bits of the
		// signal: at most as many as the signal has
		changed := 0
		for _, b := range message {
			changed += bits.OnesCount8(b ^ fill)
		}
		if changed > int(length) {
			t.Fatalf("%d bits at %d: %d bits of the message changed", length, start, changed)
		}
		// and the same signal in a message of the other bits reads the same
		other := bytes.Repeat([]byte{^fill}, 24)
		m.SetRaw(other, raw)
		if got, _ := m.Raw(other); got != raw {
			t.Fatalf("%d bits at %d: %X read from a message of other bits", length, start, got)
		}
	})
}

// FuzzCompuMethod reads any text as the content of a COMPU-METHOD and
// converts numbers and texts with it: a conversion has a result or an
// error, and a result is a number.
func FuzzCompuMethod(f *testing.F) {
	db, err := ReadFiles(testFiles[0])
	if err != nil {
		f.Fatal(err)
	}
	for _, m := range db.CompuMethods() {
		var b bytes.Buffer
		for _, c := range m.Element.Children {
			write(&b, c)
		}
		f.Add(b.String(), 5.0, "running")
		f.Add(b.String(), -1e300, "on")
	}
	f.Fuzz(func(t *testing.T, body string, x float64, text string) {
		db, err := ReadDocuments(Document{Name: "m.arxml", Data: []byte("<AUTOSAR><COMPU-METHOD>" + body + "</COMPU-METHOD></AUTOSAR>")})
		if err != nil || len(db.CompuMethods()) != 1 {
			return
		}
		m := db.CompuMethods()[0]
		m.Texts()
		m.Unit()
		if p, err := m.ToPhysical(x); err == nil {
			if !p.IsText && math.IsNaN(p.Value) && !math.IsNaN(x) {
				t.Fatalf("%v becomes no number", x)
			}
			_ = p.String()
			m.ToInternal(p.Value)
			m.TextToInternal(p.Text)
		}
		if i, err := m.ToInternal(x); err == nil && math.IsNaN(i) && !math.IsNaN(x) {
			t.Fatalf("%v is sent as no number", x)
		}
		m.TextToInternal(text)
	})
}

// write writes an element as XML, for the seeds of the fuzz targets.
func write(b *bytes.Buffer, e *Element) {
	b.WriteString("<" + e.Name)
	for _, a := range e.Attrs {
		b.WriteString(" " + a.Name + `="` + a.Value + `"`)
	}
	b.WriteString(">" + e.Text)
	for _, c := range e.Children {
		write(b, c)
	}
	b.WriteString("</" + e.Name + ">")
}

// FuzzNumber reads any text as a number: a whole number is the same
// number as a float, and no text is read as something that is no
// number.
func FuzzNumber(f *testing.F) {
	for _, text := range []string{"42", "-7", "0x1F", "0b101", "017", "1.5", "1E-1", "true", "INF", "-INF", "NaN", "1e999", "0x", "9223372036854775808", "-9223372036854775808", " 1 ", "1_0", "0x1p4"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		x, ok := parseNumber(text)
		if ok && math.IsNaN(x) {
			t.Fatalf("%q is read as no number", text)
		}
		if n, isInt := parseInt(text); isInt && (!ok || x != float64(n)) {
			t.Fatalf("%q is the whole number %d and the number %v (%v)", text, n, x, ok)
		}
		if l := readLimit(&Element{Text: text}); between(l, l, x) != ok {
			t.Fatalf("%q as a limit: its own number is in it: %v", text, between(l, l, x))
		}
	})
}
