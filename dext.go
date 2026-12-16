package arxmlReader

import (
	"math"
	"sort"
	"strings"
)

// DTC is a diagnostic trouble code of the diagnostic extract
// (DIAGNOSTIC-TROUBLE-CODE-UDS, -OBD, -J-1939).
type DTC struct {
	Element   *Element
	ShortName string
	// Kind is the name of the element.
	Kind string
	// Value is the number of the code (UDS-DTC-VALUE, or the value of the
	// other kinds); HasValue says whether the file gives one.
	Value    uint32
	HasValue bool
	// Severity is SEVERITY, "" if the file gives none.
	Severity string

	db *Database
}

// DID is a DIAGNOSTIC-DATA-IDENTIFIER: data that a tester reads or
// writes under a number.
type DID struct {
	Element   *Element
	ShortName string
	// ID is the number (ID); HasID says whether the file gives one.
	ID    int
	HasID bool

	db *Database
}

// DIDElement is one piece of the data of a data identifier.
type DIDElement struct {
	Element   *Element
	ShortName string
	// BitOffset is the bit of the data at which the piece starts.
	BitOffset int
	// BitLength is the number of bits of one value: the size of its base
	// type, 0 if it is not known.
	BitLength int
	// ArraySize is the number of values of a piece that is an array
	// (MAX-NUMBER-OF-ELEMENTS), 0 for a single value.
	ArraySize int
	// Props say how the value is stored and converted.
	Props *DataProps
}

// Routine is a DIAGNOSTIC-ROUTINE.
type Routine struct {
	Element   *Element
	ShortName string
	ID        int
	HasID     bool
	// Start, Stop and Result say which of the three sub-functions the
	// routine has.
	Start, Stop, Result bool
}

// DiagSession is a DIAGNOSTIC-SESSION.
type DiagSession struct {
	Element   *Element
	ShortName string
	ID        int
	HasID     bool
	// P2 and P2Star are the times in seconds within which the control
	// unit answers (P-2-SERVER-MAX, P-2-STAR-SERVER-MAX), 0 if not given.
	P2, P2Star float64
}

// SecurityLevel is a DIAGNOSTIC-SECURITY-LEVEL.
type SecurityLevel struct {
	Element   *Element
	ShortName string
	// SeedSize and KeySize are numbers of bytes, 0 if not given.
	SeedSize, KeySize int
}

// DiagService is a service of the diagnostic extract: one use of a
// service of UDS, for example reading one data identifier.
type DiagService struct {
	Element   *Element
	ShortName string
	// Kind is the name of the element without DIAGNOSTIC-, for example
	// READ-DATA-BY-IDENTIFIER or ROUTINE-CONTROL.
	Kind string
	// SID is the service identifier of UDS for the kind, 0 if the kind
	// has none that is fixed.
	SID int

	db *Database
}

// serviceIDs are the service identifiers by the kind of element: those
// of UDS, and the modes of OBD for the kinds that stand for one mode.
// The four kinds of 0x29 are the parts of the authentication service.
var serviceIDs = map[string]int{
	"SESSION-CONTROL": 0x10, "ECU-RESET": 0x11, "CLEAR-DIAGNOSTIC-INFORMATION": 0x14, "READ-DTC-INFORMATION": 0x19, "READ-DATA-BY-IDENTIFIER": 0x22,
	"READ-MEMORY-BY-ADDRESS": 0x23, "READ-SCALING-DATA-BY-IDENTIFIER": 0x24, "SECURITY-ACCESS": 0x27, "COM-CONTROL": 0x28,
	"DE-AUTHENTICATION": 0x29, "VERIFY-CERTIFICATE-UNIDIRECTIONAL": 0x29, "VERIFY-CERTIFICATE-BIDIRECTIONAL": 0x29, "PROOF-OF-OWNERSHIP": 0x29,
	"READ-DATA-BY-PERIODIC-ID": 0x2A, "DYNAMICALLY-DEFINE-DATA-IDENTIFIER": 0x2C, "WRITE-DATA-BY-IDENTIFIER": 0x2E, "IO-CONTROL": 0x2F, "ROUTINE-CONTROL": 0x31,
	"REQUEST-DOWNLOAD": 0x34, "REQUEST-UPLOAD": 0x35, "DATA-TRANSFER": 0x36, "TRANSFER-EXIT": 0x37, "REQUEST-FILE-TRANSFER": 0x38, "WRITE-MEMORY-BY-ADDRESS": 0x3D,
	"CONTROL-DTC-SETTING": 0x85, "RESPONSE-ON-EVENT": 0x86,
	"REQUEST-CURRENT-POWERTRAIN-DATA": 0x01, "REQUEST-POWERTRAIN-FREEZE-FRAME-DATA": 0x02, "CLEAR-RESET-EMISSION-RELATED-INFO": 0x04,
	"REQUEST-ON-BOARD-MONITORING-TEST-RESULTS": 0x06, "REQUEST-CONTROL-OF-ON-BOARD-DEVICE": 0x08, "REQUEST-VEHICLE-INFO": 0x09,
	"REQUEST-EMISSION-RELATED-DTC-PERMANENT-STATUS": 0x0A,
}

// DTCs returns the trouble codes of all files.
func (db *Database) DTCs() []*DTC {
	var out []*DTC
	for _, kind := range db.Kinds() {
		if !strings.HasPrefix(kind, "DIAGNOSTIC-TROUBLE-CODE-") || kind == "DIAGNOSTIC-TROUBLE-CODE-PROPS" || kind == "DIAGNOSTIC-TROUBLE-CODE-GROUP" {
			continue
		}
		for _, e := range db.byKind[kind] {
			d := &DTC{Element: e, ShortName: e.ShortName(), Kind: kind, Severity: e.Value("SEVERITY"), db: db}
			for _, name := range []string{"UDS-DTC-VALUE", "OBD-DTC-VALUE", "J-1939-DTC-VALUE"} {
				if n, ok := parseInt(e.Value(name)); ok && n >= 0 && n <= math.MaxUint32 && !d.HasValue {
					d.Value, d.HasValue = uint32(n), true
				}
			}
			out = append(out, d)
		}
	}
	return out
}

// Path returns the path of the trouble code.
func (d *DTC) Path() string { return d.db.paths[d.Element] }

// Events returns the SHORT-NAMEs of the diagnostic events that are
// mapped to the trouble code: what the software reports to set it.
func (d *DTC) Events() []string {
	var out []string
	for _, ref := range d.db.usersOf(d.db.paths[d.Element]) {
		if ref.parent != nil && strings.HasPrefix(ref.parent.Name, "DIAGNOSTIC-EVENT-TO-TROUBLE-CODE-") {
			if event := ref.parent.Child("DIAGNOSTIC-EVENT-REF"); event != nil {
				out = append(out, last(event))
			}
		}
	}
	sort.Strings(out)
	return out
}

// DIDs returns the data identifiers of all files.
func (db *Database) DIDs() []*DID {
	list := db.byKind["DIAGNOSTIC-DATA-IDENTIFIER"]
	out := make([]*DID, len(list))
	for i, e := range list {
		out[i] = db.did(e)
	}
	return out
}

func (db *Database) did(e *Element) *DID {
	if e == nil || e.Name != "DIAGNOSTIC-DATA-IDENTIFIER" {
		return nil
	}
	d := &DID{Element: e, ShortName: e.ShortName(), db: db}
	d.ID, d.HasID = integer(e.Child("ID"))
	return d
}

// Path returns the path of the data identifier.
func (d *DID) Path() string { return d.db.paths[d.Element] }

// DataElements returns the pieces of the data in the order of the file.
func (d *DID) DataElements() []*DIDElement {
	var out []*DIDElement
	for _, p := range d.Element.Child("DATA-ELEMENTS").All("DIAGNOSTIC-PARAMETER") {
		e := p.Child("DATA-ELEMENTS").Child("DIAGNOSTIC-DATA-ELEMENT")
		if e == nil {
			continue
		}
		el := &DIDElement{Element: e, ShortName: e.ShortName(), Props: d.db.props(e.Child("SW-DATA-DEF-PROPS"))}
		el.BitOffset, _ = integer(p.Child("BIT-OFFSET"))
		el.ArraySize, _ = integer(e.Child("MAX-NUMBER-OF-ELEMENTS"))
		if el.Props.BaseType != nil {
			el.BitLength = el.Props.BaseType.Size
		}
		out = append(out, el)
	}
	return out
}

// Length returns the number of bytes of the data: up to the end of the
// piece that reaches furthest. It is 0 if no piece has a known size.
func (d *DID) Length() int {
	bits := 0
	for _, e := range d.DataElements() {
		count := e.ArraySize
		if count < 1 {
			count = 1
		}
		if end := int64(e.BitOffset) + int64(e.BitLength)*int64(count); e.BitLength > 0 && end > int64(bits) && end < math.MaxInt32 {
			bits = int(end)
		}
	}
	return (bits + 7) / 8
}

// Routines returns the diagnostic routines of all files.
func (db *Database) Routines() []*Routine {
	list := db.byKind["DIAGNOSTIC-ROUTINE"]
	out := make([]*Routine, len(list))
	for i, e := range list {
		out[i] = db.routine(e)
	}
	return out
}

func (db *Database) routine(e *Element) *Routine {
	if e == nil || e.Name != "DIAGNOSTIC-ROUTINE" {
		return nil
	}
	r := &Routine{Element: e, ShortName: e.ShortName(), Start: e.Child("START") != nil, Stop: e.Child("STOP") != nil, Result: e.Child("REQUEST-RESULT") != nil}
	r.ID, r.HasID = integer(e.Child("ID"))
	return r
}

// DiagSessions returns the diagnostic sessions of all files.
func (db *Database) DiagSessions() []*DiagSession {
	list := db.byKind["DIAGNOSTIC-SESSION"]
	out := make([]*DiagSession, len(list))
	for i, e := range list {
		out[i] = db.diagSession(e)
	}
	return out
}

func (db *Database) diagSession(e *Element) *DiagSession {
	if e == nil || e.Name != "DIAGNOSTIC-SESSION" {
		return nil
	}
	s := &DiagSession{Element: e, ShortName: e.ShortName()}
	s.ID, s.HasID = integer(e.Child("ID"))
	s.P2, _ = number(e.Child("P-2-SERVER-MAX"))
	s.P2Star, _ = number(e.Child("P-2-STAR-SERVER-MAX"))
	return s
}

// SecurityLevels returns the security levels of all files.
func (db *Database) SecurityLevels() []*SecurityLevel {
	list := db.byKind["DIAGNOSTIC-SECURITY-LEVEL"]
	out := make([]*SecurityLevel, len(list))
	for i, e := range list {
		out[i] = db.securityLevel(e)
	}
	return out
}

func (db *Database) securityLevel(e *Element) *SecurityLevel {
	if e == nil || e.Name != "DIAGNOSTIC-SECURITY-LEVEL" {
		return nil
	}
	l := &SecurityLevel{Element: e, ShortName: e.ShortName()}
	l.SeedSize, _ = integer(e.Child("SEED-SIZE"))
	l.KeySize, _ = integer(e.Child("KEY-SIZE"))
	return l
}

// customClass is the kind of element that gives a service of the
// manufacturer its identifier.
const customClass = "DIAGNOSTIC-CUSTOM-SERVICE-CLASS"

// DiagServices returns the services of the diagnostic extract of all
// files: the elements of the kinds that are services, and those that
// name a class of service. A service of the manufacturer is written as
// an element that names its class, or, in older releases of the
// schema, as the class alone: such a class is a service of the kind
// CUSTOM-SERVICE-CLASS as long as no element names it.
func (db *Database) DiagServices() []*DiagService {
	var out []*DiagService
	for _, kind := range db.Kinds() {
		if kind == customClass {
			for _, e := range db.byKind[kind] {
				if db.namedAsClass(e) {
					continue
				}
				s := &DiagService{Element: e, ShortName: e.ShortName(), Kind: strings.TrimPrefix(kind, "DIAGNOSTIC-"), db: db}
				s.SID, _ = integer(e.Child("CUSTOM-SERVICE-ID"))
				out = append(out, s)
			}
			continue
		}
		if !strings.HasPrefix(kind, "DIAGNOSTIC-") || strings.HasSuffix(kind, "-CLASS") {
			continue
		}
		short := strings.TrimPrefix(kind, "DIAGNOSTIC-")
		sid, known := serviceIDs[short]
		for _, e := range db.byKind[kind] {
			if !known && !isServiceInstance(e) {
				continue
			}
			s := &DiagService{Element: e, ShortName: e.ShortName(), Kind: short, SID: sid, db: db}
			if id, ok := integer(db.Target(e.Child("CUSTOM-SERVICE-CLASS-REF")).Child("CUSTOM-SERVICE-ID")); ok {
				s.SID = id
			}
			out = append(out, s)
		}
	}
	return out
}

// namedAsClass reports whether a service names the element as its
// class.
func (db *Database) namedAsClass(class *Element) bool {
	for _, ref := range db.usersOf(db.paths[class]) {
		if ref.Name == "CUSTOM-SERVICE-CLASS-REF" {
			return true
		}
	}
	return false
}

// isServiceInstance reports whether an element names a class of
// service, which is what makes it the use of a service.
func isServiceInstance(e *Element) bool {
	for _, c := range e.Children {
		if strings.HasSuffix(c.Name, "-CLASS-REF") && IsRef(c) {
			return true
		}
	}
	return false
}

// Path returns the path of the service.
func (s *DiagService) Path() string { return s.db.paths[s.Element] }

// DID returns the data identifier the service reads, writes or
// controls, nil if it names none.
func (s *DiagService) DID() *DID {
	return s.db.did(s.db.Target(s.Element.Child("DATA-IDENTIFIER-REF")))
}

// Routine returns the routine a ROUTINE-CONTROL is for, nil for other
// services.
func (s *DiagService) Routine() *Routine {
	return s.db.routine(s.db.Target(s.Element.Child("ROUTINE-REF")))
}

// Session returns the session a SESSION-CONTROL changes to, nil for
// other services.
func (s *DiagService) Session() *DiagSession {
	return s.db.diagSession(s.db.Target(s.Element.Child("DIAGNOSTIC-SESSION-REF")))
}

// SecurityLevel returns the level a SECURITY-ACCESS opens, nil for
// other services.
func (s *DiagService) SecurityLevel() *SecurityLevel {
	return s.db.securityLevel(s.db.Target(s.Element.Child("SECURITY-LEVEL-REF")))
}

// Access returns in which sessions and at which security levels the
// service is allowed, by their SHORT-NAMEs: what the permission says
// that the service names. Both are nil if it names none; an empty list
// of one kind says that the permission does not limit that kind.
func (s *DiagService) Access() (sessions, levels []string) {
	permission := s.db.Target(s.Element.Child("ACCESS-PERMISSION-REF"))
	if permission == nil {
		return nil, nil
	}
	sessions, levels = []string{}, []string{}
	for _, ref := range permission.Child("DIAGNOSTIC-SESSION-REFS").All("DIAGNOSTIC-SESSION-REF") {
		sessions = append(sessions, last(ref))
	}
	for _, ref := range permission.Child("SECURITY-LEVEL-REFS").All("SECURITY-LEVEL-REF") {
		levels = append(levels, last(ref))
	}
	return sessions, levels
}
