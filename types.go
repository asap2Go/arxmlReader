package arxmlReader

import (
	"math"
	"strconv"
)

// formatNumber writes a number without digits it does not have.
func formatNumber(x float64) string {
	if x == math.Trunc(x) && math.Abs(x) < 1e15 {
		return strconv.FormatInt(int64(x), 10)
	}
	return strconv.FormatFloat(x, 'g', -1, 64)
}

// Unit is a UNIT.
type Unit struct {
	View
	// DisplayName is the unit as it is shown to people; the SHORT-NAME if
	// the file gives no DISPLAY-NAME.
	DisplayName string
	// Offset leads, with Factor, from the unit of the SI system to this
	// one: value in this unit = value in SI * factor + Offset. It is 0 if
	// the file gives none.
	Offset float64
}

// Factor returns the factor that leads from the unit of the SI system to
// this one (FACTOR-SI-TO-UNIT); ok is false if the file gives none.
func (u *Unit) Factor() (float64, bool) { return number(u.Element.Child("FACTOR-SI-TO-UNIT")) }

// BaseType is a SW-BASE-TYPE: how a value lies in memory or on a bus.
type BaseType struct {
	View
	// Size is the number of bits (BASE-TYPE-SIZE), 0 if the file gives
	// none.
	Size int
	// Encoding is the BASE-TYPE-ENCODING: 2C, 1C and SM for numbers with
	// a sign, NONE for those without, IEEE754 for floats, BOOLEAN,
	// ISO-8859-1, UTF-8 and others for characters.
	Encoding string
	// NativeDeclaration is the type of the programming language.
	NativeDeclaration string
}

// Signed reports whether the values have a sign.
func (b *BaseType) Signed() bool {
	return b.Encoding == "2C" || b.Encoding == "1C" || b.Encoding == "SM"
}

// Float reports whether the values are floats.
func (b *BaseType) Float() bool { return b.Encoding == "IEEE754" }

// Limits are the two ends of a range. An end that is open is outside the
// range.
type Limits struct {
	_ [0]func() // handed out as a pointer: not compared

	LowerOpen, UpperOpen bool

	lower, upper       float64
	hasLower, hasUpper bool
}

// Lower returns the lower end of the range; ok is false for a range
// without one, and for nil.
func (l *Limits) Lower() (float64, bool) {
	if l == nil {
		return 0, false
	}
	return l.lower, l.hasLower
}

// Upper returns the upper end of the range; ok is false for a range
// without one, and for nil.
func (l *Limits) Upper() (float64, bool) {
	if l == nil {
		return 0, false
	}
	return l.upper, l.hasUpper
}

// Holds reports whether a value is in the range. Every value is in nil.
func (l *Limits) Holds(x float64) bool {
	if l == nil {
		return true
	}
	return between(limit{given: l.hasLower, open: l.LowerOpen, value: l.lower}, limit{given: l.hasUpper, open: l.UpperOpen, value: l.upper}, x)
}

// DataConstr is a DATA-CONSTR: the values that are allowed.
type DataConstr struct {
	View
	// Internal and Physical are the limits of the internal and of the
	// physical value, nil where the file gives none. Of several rules
	// they are the first of each kind.
	Internal, Physical *Limits
}

// CalibrationAccess says what a tool for calibration may do with a value:
// the SW-CALIBRATION-ACCESS.
type CalibrationAccess string

// The values of SW-CALIBRATION-ACCESS.
const (
	CalibrationNotAccessible CalibrationAccess = "NOT-ACCESSIBLE"
	CalibrationReadOnly      CalibrationAccess = "READ-ONLY"
	CalibrationReadWrite     CalibrationAccess = "READ-WRITE"
)

// DataProps is what a SW-DATA-DEF-PROPS says of a value: how it is
// stored, how it is converted, its unit and its limits. What an
// implementation data type that is named adds is filled in. They are
// made for every call and belong to the caller.
type DataProps struct {
	_ [0]func() // handed out as a pointer: not compared

	BaseType    *BaseType
	CompuMethod *CompuMethod
	Unit        *Unit
	Constr      *DataConstr
	// ImplementationType is the implementation data type the properties
	// name (IMPLEMENTATION-DATA-TYPE-REF), nil if they name none.
	ImplementationType *DataType
	// CalibrationAccess is the SW-CALIBRATION-ACCESS, "" if the file does
	// not say.
	CalibrationAccess CalibrationAccess

	invalid    float64
	hasInvalid bool
}

// InvalidValue returns the internal value that says "no value"; ok is
// false if the properties name none.
func (p *DataProps) InvalidValue() (float64, bool) { return p.invalid, p.hasInvalid }

// DataType is a data type of the application
// (APPLICATION-PRIMITIVE-DATA-TYPE, APPLICATION-RECORD-DATA-TYPE,
// APPLICATION-ARRAY-DATA-TYPE) or of the implementation
// (IMPLEMENTATION-DATA-TYPE).
type DataType struct {
	View
	// Kind is the name of the element.
	Kind string
	// Category is the CATEGORY: VALUE, ARRAY, STRUCTURE, TYPE_REFERENCE,
	// BOOLEAN, STRING and others.
	Category string
}

// TypeElement is a part of a data type: an element of a record, the
// elements of an array.
type TypeElement struct {
	View
	// Type is the data type of the part, nil if it is described in place.
	Type *DataType
	// Props are the properties of the part, with those of its type.
	Props *DataProps
	// ArraySize is the number of elements of an array, 0 for a part that
	// is none.
	ArraySize int
}

// dataTypeKinds are the names of the elements that are data types.
var dataTypeKinds = []string{"APPLICATION-PRIMITIVE-DATA-TYPE", "APPLICATION-RECORD-DATA-TYPE", "APPLICATION-ARRAY-DATA-TYPE", "IMPLEMENTATION-DATA-TYPE"}

// several returns the elements of some kinds, kind after kind.
func (db *Database) several(kinds []string) []*Element {
	var out []*Element
	for _, kind := range kinds {
		out = append(out, db.byKind[kind]...)
	}
	return out
}

// Units returns the UNITs of all files.
func (db *Database) Units() []*Unit {
	list := db.byKind["UNIT"]
	out := make([]*Unit, len(list))
	for i, e := range list {
		out[i] = db.unit(e)
	}
	return out
}

func (db *Database) unit(e *Element) *Unit {
	if e == nil || e.Name != "UNIT" {
		return nil
	}
	u := &Unit{View: db.view(e), DisplayName: e.Value("DISPLAY-NAME")}
	if u.DisplayName == "" {
		u.DisplayName = u.ShortName
	}
	u.Offset, _ = number(e.Child("OFFSET-SI-TO-UNIT"))
	return u
}

// BaseTypes returns the SW-BASE-TYPEs of all files.
func (db *Database) BaseTypes() []*BaseType {
	list := db.byKind["SW-BASE-TYPE"]
	out := make([]*BaseType, len(list))
	for i, e := range list {
		out[i] = db.baseType(e)
	}
	return out
}

func (db *Database) baseType(e *Element) *BaseType {
	if e == nil || e.Name != "SW-BASE-TYPE" {
		return nil
	}
	b := &BaseType{View: db.view(e), Encoding: e.Value("BASE-TYPE-ENCODING"), NativeDeclaration: e.Value("NATIVE-DECLARATION")}
	b.Size, _ = integer(e.Child("BASE-TYPE-SIZE"))
	return b
}

// DataConstrs returns the DATA-CONSTRs of all files.
func (db *Database) DataConstrs() []*DataConstr {
	list := db.byKind["DATA-CONSTR"]
	out := make([]*DataConstr, len(list))
	for i, e := range list {
		out[i] = db.dataConstr(e)
	}
	return out
}

func (db *Database) dataConstr(e *Element) *DataConstr {
	if e == nil || e.Name != "DATA-CONSTR" {
		return nil
	}
	c := &DataConstr{View: db.view(e)}
	for _, rule := range e.Child("DATA-CONSTR-RULES").All("DATA-CONSTR-RULE") {
		if c.Internal == nil {
			c.Internal = limitsOf(rule.Child("INTERNAL-CONSTRS"))
		}
		if c.Physical == nil {
			c.Physical = limitsOf(rule.Child("PHYS-CONSTRS"))
		}
	}
	return c
}

// limitsOf reads the limits inside an element; nil for no element.
func limitsOf(e *Element) *Limits {
	if e == nil {
		return nil
	}
	lower, upper := readLimit(e.Child("LOWER-LIMIT")), readLimit(e.Child("UPPER-LIMIT"))
	l := &Limits{LowerOpen: lower.open, UpperOpen: upper.open}
	// an end at infinity is none
	if lower.given && !math.IsInf(lower.value, -1) {
		l.lower, l.hasLower = lower.value, true
	}
	if upper.given && !math.IsInf(upper.value, 1) {
		l.upper, l.hasUpper = upper.value, true
	}
	return l
}

// conditional returns the properties inside one of the elements that
// hold a SW-DATA-DEF-PROPS (SW-DATA-DEF-PROPS itself,
// NETWORK-REPRESENTATION-PROPS, PHYSICAL-PROPS): those of the first
// variant.
func conditional(holder *Element) *Element {
	return holder.Child("SW-DATA-DEF-PROPS-VARIANTS").Child("SW-DATA-DEF-PROPS-CONDITIONAL")
}

// maxTypeChain is the number of data types that may name one another
// before the chain is taken for a circle.
const maxTypeChain = 32

// props reads what the properties inside some elements say, the first
// element first: what an earlier one says is not replaced by a later
// one. Then the chain of implementation data types is followed for
// what is still missing.
func (db *Database) props(holders ...*Element) *DataProps {
	p := &DataProps{}
	var next *Element // the implementation data type to go on with
	take := func(c *Element) {
		if c == nil {
			return
		}
		if p.BaseType == nil {
			p.BaseType = db.baseType(db.Target(c.Child("BASE-TYPE-REF")))
		}
		if p.CompuMethod == nil {
			p.CompuMethod = db.compuMethod(db.Target(c.Child("COMPU-METHOD-REF")))
		}
		if p.Unit == nil {
			p.Unit = db.unit(db.Target(c.Child("UNIT-REF")))
		}
		if p.Constr == nil {
			p.Constr = db.dataConstr(db.Target(c.Child("DATA-CONSTR-REF")))
		}
		if !p.hasInvalid {
			p.invalid, p.hasInvalid = number(c.Child("INVALID-VALUE").Child("NUMERICAL-VALUE-SPECIFICATION").Child("VALUE"))
		}
		if p.CalibrationAccess == "" {
			p.CalibrationAccess = CalibrationAccess(c.Value("SW-CALIBRATION-ACCESS"))
		}
		if next == nil {
			if next = db.Target(c.Child("IMPLEMENTATION-DATA-TYPE-REF")); next != nil && p.ImplementationType == nil {
				p.ImplementationType = db.dataType(next)
			}
		}
	}
	for _, h := range holders {
		take(conditional(h))
	}
	for i := 0; next != nil && i < maxTypeChain; i++ {
		t := next
		next = nil
		take(conditional(t.Child("SW-DATA-DEF-PROPS")))
	}
	if p.Unit == nil && p.CompuMethod != nil {
		p.Unit = p.CompuMethod.Unit()
	}
	return p
}

// DataTypes returns the data types of all files: those of the
// application, then those of the implementation.
func (db *Database) DataTypes() []*DataType {
	list := db.several(dataTypeKinds)
	out := make([]*DataType, len(list))
	for i, e := range list {
		out[i] = db.dataType(e)
	}
	return out
}

// DataType returns the data type with a path, nil if there is none.
func (db *Database) DataType(path string) *DataType {
	for _, e := range db.parts(path) {
		if t := db.dataType(e); t != nil {
			return t
		}
	}
	return nil
}

func (db *Database) dataType(e *Element) *DataType {
	if e == nil {
		return nil
	}
	for _, kind := range dataTypeKinds {
		if e.Name == kind {
			return &DataType{View: db.view(e), Kind: e.Name, Category: e.Value("CATEGORY")}
		}
	}
	return nil
}

// Props returns what the data type says of its values. An application
// data type that is mapped to an implementation data type
// (DATA-TYPE-MAP) gets the base type of that one.
func (t *DataType) Props() *DataProps {
	p := t.db.props(t.Element.Child("SW-DATA-DEF-PROPS"))
	if impl := t.Implementation(); impl != nil && impl.Element != t.Element && p.BaseType == nil {
		p.BaseType = impl.Props().BaseType
		if p.ImplementationType == nil {
			p.ImplementationType = impl
		}
	}
	return p
}

// Implementation returns the implementation data type of an application
// data type: the one a DATA-TYPE-MAP gives it. An implementation data
// type is its own; nil if no map names the type.
func (t *DataType) Implementation() *DataType {
	if t.Kind == "IMPLEMENTATION-DATA-TYPE" {
		return t
	}
	for _, ref := range t.db.usersOf(t.db.paths[t.Element]) {
		if ref.Name == "APPLICATION-DATA-TYPE-REF" && ref.parent != nil && ref.parent.Name == "DATA-TYPE-MAP" {
			if impl := t.db.dataType(t.db.Target(ref.parent.Child("IMPLEMENTATION-DATA-TYPE-REF"))); impl != nil {
				return impl
			}
		}
	}
	return nil
}

// Elements returns the parts of a data type: the elements of a record
// (APPLICATION-RECORD-ELEMENT, or the IMPLEMENTATION-DATA-TYPE-ELEMENTs
// of a structure), and for an array the one element that says what it
// is an array of.
func (t *DataType) Elements() []*TypeElement {
	var list []*Element
	switch t.Kind {
	case "APPLICATION-RECORD-DATA-TYPE":
		list = t.Element.Child("ELEMENTS").All("APPLICATION-RECORD-ELEMENT")
	case "APPLICATION-ARRAY-DATA-TYPE":
		list = t.Element.All("ELEMENT")
	case "IMPLEMENTATION-DATA-TYPE":
		list = t.Element.Child("SUB-ELEMENTS").All("IMPLEMENTATION-DATA-TYPE-ELEMENT")
	}
	out := make([]*TypeElement, len(list))
	for i, e := range list {
		el := &TypeElement{View: t.db.view(e), Type: t.db.dataType(t.db.Target(e.Child("TYPE-TREF")))}
		if el.ArraySize, _ = integer(e.Child("MAX-NUMBER-OF-ELEMENTS")); el.ArraySize == 0 {
			el.ArraySize, _ = integer(e.Child("ARRAY-SIZE"))
		}
		if el.Type != nil {
			el.Props = el.Type.Props()
		} else {
			el.Props = t.db.props(e.Child("SW-DATA-DEF-PROPS"))
			el.Type = el.Props.ImplementationType
		}
		out[i] = el
	}
	return out
}
