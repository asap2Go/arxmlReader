package arxmlReader

import (
	"math"
	"strings"
	"time"
)

// Severity is the SEVERITY of a trouble code.
type Severity string

// The values of SEVERITY.
const (
	SeverityNone            Severity = "NO-SEVERITY"
	SeverityMaintenanceOnly Severity = "MAINTENANCE-ONLY"
	SeverityCheckAtNextHalt Severity = "CHECK-AT-NEXT-HALT"
	SeverityImmediately     Severity = "IMMEDIATELY"
)

// DTC is a diagnostic trouble code of the diagnostic extract
// (DIAGNOSTIC-TROUBLE-CODE-UDS, -OBD, -J-1939).
type DTC struct {
	View
	// Kind is the name of the element.
	Kind string
	// Severity is the SEVERITY, "" if the file gives none.
	Severity Severity
}

// DiagEvent is a DIAGNOSTIC-EVENT: what the software reports to set a
// trouble code.
type DiagEvent struct {
	View
}

// DID is a DIAGNOSTIC-DATA-IDENTIFIER: data that a tester reads or
// writes under a number.
type DID struct {
	View
}

// DIDElement is one piece of the data of a data identifier.
type DIDElement struct {
	View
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
	View
	// Start, Stop and Result say which of the three sub-functions the
	// routine has.
	Start, Stop, Result bool
}

// ID returns the number of the routine (ID); ok is false if the file
// gives none.
func (r *Routine) ID() (int, bool) { return integer(r.Element.Child("ID")) }

// DiagSession is a DIAGNOSTIC-SESSION.
type DiagSession struct {
	View
	// P2 and P2Star are the times within which the control unit answers
	// (P-2-SERVER-MAX, P-2-STAR-SERVER-MAX), 0 if not given.
	P2, P2Star time.Duration
}

// ID returns the number of the session (ID); ok is false if the file
// gives none.
func (s *DiagSession) ID() (int, bool) { return integer(s.Element.Child("ID")) }

// SecurityLevel is a DIAGNOSTIC-SECURITY-LEVEL.
type SecurityLevel struct {
	View
	// SeedSize and KeySize are numbers of bytes, 0 if not given.
	SeedSize, KeySize int
}

// DiagService is a service of the diagnostic extract: one use of a
// service of UDS, for example reading one data identifier.
type DiagService struct {
	View
	// Kind is the name of the element without DIAGNOSTIC-, for example
	// READ-DATA-BY-IDENTIFIER or ROUTINE-CONTROL.
	Kind string
	// SID is the service identifier of UDS for the kind, 0 if the kind
	// has none that is fixed.
	SID int
}

// AccessPermission is a DIAGNOSTIC-ACCESS-PERMISSION: in which sessions
// and at which security levels the services that name it are allowed.
type AccessPermission struct {
	View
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
			out = append(out, &DTC{View: db.view(e), Kind: kind, Severity: Severity(e.Value("SEVERITY"))})
		}
	}
	return out
}

// TroubleCode returns the number of the code: UDS-DTC-VALUE, or the
// value of the other kinds. ok is false if the file gives none.
func (d *DTC) TroubleCode() (uint32, bool) {
	for _, name := range []string{"UDS-DTC-VALUE", "OBD-DTC-VALUE", "J-1939-DTC-VALUE"} {
		if n, ok := parseInt(d.Element.Value(name)); ok && n >= 0 && n <= math.MaxUint32 {
			return uint32(n), true
		}
	}
	return 0, false
}

// Events returns the diagnostic events that are mapped to the trouble
// code, in the order of the files: what the software reports to set it.
// An event that is in none of the files is left out.
func (d *DTC) Events() []*DiagEvent {
	var out []*DiagEvent
	for _, ref := range d.db.usersOf(d.db.paths[d.Element]) {
		if ref.parent != nil && strings.HasPrefix(ref.parent.Name, "DIAGNOSTIC-EVENT-TO-TROUBLE-CODE-") {
			if event := d.db.Target(ref.parent.Child("DIAGNOSTIC-EVENT-REF")); event != nil && event.Name == "DIAGNOSTIC-EVENT" {
				out = append(out, &DiagEvent{View: d.db.view(event)})
			}
		}
	}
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
	return &DID{View: db.view(e)}
}

// ID returns the number of the data identifier (ID); ok is false if the
// file gives none.
func (d *DID) ID() (int, bool) { return integer(d.Element.Child("ID")) }

// DataElements returns the pieces of the data in the order of the file.
func (d *DID) DataElements() []*DIDElement {
	var out []*DIDElement
	for _, p := range d.Element.Child("DATA-ELEMENTS").All("DIAGNOSTIC-PARAMETER") {
		e := p.Child("DATA-ELEMENTS").Child("DIAGNOSTIC-DATA-ELEMENT")
		if e == nil {
			continue
		}
		el := &DIDElement{View: d.db.view(e), Props: d.db.props(e.Child("SW-DATA-DEF-PROPS"))}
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
	return &Routine{View: db.view(e), Start: e.Child("START") != nil, Stop: e.Child("STOP") != nil, Result: e.Child("REQUEST-RESULT") != nil}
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
	s := &DiagSession{View: db.view(e)}
	s.P2, _ = duration(e.Child("P-2-SERVER-MAX"))
	s.P2Star, _ = duration(e.Child("P-2-STAR-SERVER-MAX"))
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
	l := &SecurityLevel{View: db.view(e)}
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
				s := &DiagService{View: db.view(e), Kind: strings.TrimPrefix(kind, "DIAGNOSTIC-")}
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
			s := &DiagService{View: db.view(e), Kind: short, SID: sid}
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

// Access returns the permission the service names: in which sessions
// and at which security levels it is allowed. It is nil if the service
// names none or one that is in none of the files.
func (s *DiagService) Access() *AccessPermission {
	permission := s.db.Target(s.Element.Child("ACCESS-PERMISSION-REF"))
	if permission == nil || permission.Name != "DIAGNOSTIC-ACCESS-PERMISSION" {
		return nil
	}
	return &AccessPermission{View: s.db.view(permission)}
}

// Sessions returns the sessions in which the services are allowed, in
// the order of the file. None says that the permission does not limit
// the sessions; a session that is in none of the files is left out.
func (a *AccessPermission) Sessions() []*DiagSession {
	var out []*DiagSession
	for _, ref := range a.Element.Child("DIAGNOSTIC-SESSION-REFS").All("DIAGNOSTIC-SESSION-REF") {
		if s := a.db.diagSession(a.db.Target(ref)); s != nil {
			out = append(out, s)
		}
	}
	return out
}

// SecurityLevels returns the security levels at which the services are
// allowed, in the order of the file. None says that the permission does
// not limit the levels; a level that is in none of the files is left
// out.
func (a *AccessPermission) SecurityLevels() []*SecurityLevel {
	var out []*SecurityLevel
	for _, ref := range a.Element.Child("SECURITY-LEVEL-REFS").All("SECURITY-LEVEL-REF") {
		if l := a.db.securityLevel(a.db.Target(ref)); l != nil {
			out = append(out, l)
		}
	}
	return out
}
