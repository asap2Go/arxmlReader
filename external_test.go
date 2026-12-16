package arxmlReader

import (
	"os"
	"strings"
	"testing"
)

// askAll asks a database for everything its views know. It returns how
// many values of signals could be read from a message of zeros.
func askAll(db *Database) (signals, decoded int) {
	for _, c := range db.Clusters() {
		c.Path()
		c.Baudrate()
		c.FDBaudrate()
		for _, ch := range c.Channels() {
			for _, t := range ch.FrameTriggerings() {
				t.Identifier()
				t.Extended()
				t.FD()
				t.Frame()
				t.Senders()
				t.Receivers()
			}
		}
	}
	for _, f := range db.Frames() {
		f.Path()
		f.Length()
		f.Triggerings()
		for _, m := range f.PDUs() {
			m.Bytes(make([]byte, 64))
		}
	}
	for _, p := range db.PDUs() {
		p.Path()
		p.CycleTime()
		p.Frames()
		p.Parts()
		p.Selector()
		size := p.Length()
		if size < 1 || size > 4096 {
			size = 64
		}
		message := make([]byte, size)
		for _, m := range p.Signals() {
			if m.Signal == nil {
				continue
			}
			signals++
			m.Signal.Path()
			m.Signal.InitValue()
			m.Signal.PDUs()
			if v, err := m.Decode(message); err == nil {
				decoded++
				_ = v.String()
				m.Encode(message, v.Physical.Value)
				m.EncodeText(message, v.Physical.Text)
			}
			m.SetRaw(message, 0)
		}
	}
	for _, s := range db.Signals() {
		s.Props().InvalidValue()
	}
	for _, e := range db.ECUs() {
		e.Path()
	}
	for _, m := range db.CompuMethods() {
		m.Category()
		for _, x := range []float64{0, 1, -1, 255, 1e9} {
			if p, err := m.ToPhysical(x); err == nil {
				m.ToInternal(p.Value)
				m.TextToInternal(p.Text)
			}
		}
		m.Texts()
		m.Unit()
	}
	for _, u := range db.Units() {
		u.Factor()
	}
	db.BaseTypes()
	for _, c := range db.DataConstrs() {
		c.Internal.Lower()
		c.Physical.Upper()
	}
	for _, d := range db.DataTypes() {
		d.Path()
		d.Props()
		d.Implementation()
		d.Elements()
	}
	for _, c := range db.Components() {
		c.Path()
		c.Ports()
		c.Runnables()
		c.Events()
		c.Prototypes()
		c.Connectors()
	}
	for _, i := range db.Interfaces() {
		i.Path()
		i.DataElements()
		i.Operations()
		for _, e := range i.Errors() {
			e.Code()
		}
		i.Users()
	}
	for _, d := range db.DTCs() {
		d.Path()
		d.TroubleCode()
		d.Events()
	}
	for _, d := range db.DIDs() {
		d.Path()
		d.ID()
		d.DataElements()
		d.Length()
	}
	for _, r := range db.Routines() {
		r.ID()
	}
	for _, s := range db.DiagSessions() {
		s.ID()
	}
	db.SecurityLevels()
	for _, s := range db.DiagServices() {
		s.Path()
		s.DID()
		s.Routine()
		s.Session()
		s.SecurityLevel()
		if a := s.Access(); a != nil {
			a.Sessions()
			a.SecurityLevels()
		}
	}
	return signals, decoded
}

// TestExternalFiles reads files that are not in the repository and
// reports what they hold: ARXML_FILES names files and folders, sets of
// them that belong together separated by semicolons and the members of
// a set by commas.
func TestExternalFiles(t *testing.T) {
	sets := os.Getenv("ARXML_FILES")
	if sets == "" {
		t.Skip("ARXML_FILES is not set")
	}
	for _, set := range strings.Split(sets, ";") {
		db, err := ReadFiles(strings.Split(set, ",")...)
		if err != nil {
			t.Errorf("%s: %v", set, err)
			continue
		}
		elements, refs, dead := 0, 0, 0
		schemas := map[string]int{}
		for _, f := range db.Files {
			schemas[f.Schema]++
			f.Root.walk(func(e *Element) {
				elements++
				if IsRef(e) {
					refs++
					if db.Target(e) == nil {
						dead++
					}
				}
			})
		}
		signals, decoded := askAll(db)
		t.Logf("%s: %d files %v, %d elements, %d kinds with a SHORT-NAME, %d references (%d lead nowhere), %d warnings", set, len(db.Files), schemas, elements, len(db.Kinds()), refs, dead, len(db.Warnings()))
		t.Logf("  %d clusters, %d frames, %d PDUs, %d signals in PDUs (%d read from a message of zeros), %d COMPU-METHODs, %d data types, %d components, %d interfaces, %d trouble codes, %d data identifiers, %d services",
			len(db.Clusters()), len(db.Frames()), len(db.PDUs()), signals, decoded, len(db.CompuMethods()), len(db.DataTypes()), len(db.Components()), len(db.Interfaces()), len(db.DTCs()), len(db.DIDs()), len(db.DiagServices()))
		for i, w := range db.Warnings() {
			if i == 20 {
				t.Logf("  ...")
				break
			}
			t.Logf("  warning: %s", w)
		}
	}
}

// What the views give for the test files they give without a stop for
// files that hold nothing of what they look for.
func TestViewsOfNothing(t *testing.T) {
	if signals, decoded := askAll(demo(t)); signals != 16 || decoded != 16 {
		t.Errorf("%d signals of the test files, %d read from zeros", signals, decoded)
	}
	// every kind of the views, each with nothing inside
	var text strings.Builder
	for _, kind := range []string{"CAN-CLUSTER", "CAN-FRAME", "I-SIGNAL-I-PDU", "MULTIPLEXED-I-PDU", "I-SIGNAL", "ECU-INSTANCE", "COMPU-METHOD", "UNIT", "SW-BASE-TYPE", "DATA-CONSTR",
		"APPLICATION-PRIMITIVE-DATA-TYPE", "APPLICATION-RECORD-DATA-TYPE", "APPLICATION-ARRAY-DATA-TYPE", "IMPLEMENTATION-DATA-TYPE", "APPLICATION-SW-COMPONENT-TYPE", "COMPOSITION-SW-COMPONENT-TYPE",
		"SENDER-RECEIVER-INTERFACE", "CLIENT-SERVER-INTERFACE", "DIAGNOSTIC-TROUBLE-CODE-UDS", "DIAGNOSTIC-DATA-IDENTIFIER", "DIAGNOSTIC-ROUTINE", "DIAGNOSTIC-SESSION", "DIAGNOSTIC-SECURITY-LEVEL",
		"DIAGNOSTIC-READ-DATA-BY-IDENTIFIER", "DIAGNOSTIC-EVENT"} {
		text.WriteString("<" + kind + "><SHORT-NAME>" + kind + "</SHORT-NAME></" + kind + ">")
	}
	db := snippet(t, text.String())
	if signals, _ := askAll(db); signals != 0 || len(db.Clusters()) != 1 || len(db.DataTypes()) != 4 || len(db.DiagServices()) != 1 || len(db.Warnings()) != 0 {
		t.Errorf("the views of empty elements: %d signals", signals)
	}
}
