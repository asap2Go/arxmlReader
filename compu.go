package arxmlReader

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// CompuCategory is the kind of a conversion: the CATEGORY of a
// COMPU-METHOD.
type CompuCategory string

// The categories of a COMPU-METHOD. A file may name another one; it is
// converted by its scales, or not at all if it has none.
const (
	CompuIdentical                 CompuCategory = "IDENTICAL"
	CompuLinear                    CompuCategory = "LINEAR"
	CompuScaleLinear               CompuCategory = "SCALE_LINEAR"
	CompuRatFunc                   CompuCategory = "RAT_FUNC"
	CompuScaleRatFunc              CompuCategory = "SCALE_RAT_FUNC"
	CompuTextTable                 CompuCategory = "TEXTTABLE"
	CompuScaleLinearAndTextTable   CompuCategory = "SCALE_LINEAR_AND_TEXTTABLE"
	CompuScaleRationalAndTextTable CompuCategory = "SCALE_RATIONAL_AND_TEXTTABLE"
	CompuTabNoIntp                 CompuCategory = "TAB_NOINTP"
	CompuBitfieldTextTable         CompuCategory = "BITFIELD_TEXTTABLE"
)

// CompuMethod is a COMPU-METHOD: the conversion between the internal
// value of a signal or a variable, which is what a bus or a memory
// holds, and the physical value a person reads.
type CompuMethod struct {
	View

	// the conversion, read once for every COMPU-METHOD and shared by all
	// its views and signals: nothing of it is exported, so that no
	// program changes it under another
	c *conversion
}

// conversion is what a COMPU-METHOD says of its conversion.
type conversion struct {
	category CompuCategory
	// the scales of COMPU-INTERNAL-TO-PHYS and of COMPU-PHYS-TO-INTERNAL;
	// with one of them the other direction is its inverse
	toPhys, toInternal *compuTable
}

// compuTable is one direction of a COMPU-METHOD.
type compuTable struct {
	scales []compuScale
	// COMPU-DEFAULT-VALUE: what a value outside all scales becomes
	fallback    Physical
	hasFallback bool
}

// compuScale is a COMPU-SCALE: an interval and what holds inside it.
type compuScale struct {
	lower, upper limit
	label        string // SHORT-LABEL, else SYMBOL
	mask         uint64 // MASK of a BITFIELD_TEXTTABLE
	masked       bool
	// what a value in the interval becomes: a text (COMPU-CONST with VT),
	// a number (with V), or the quotient of two polynomials
	// (COMPU-RATIONAL-COEFFS, the coefficient of x^0 first)
	text       string
	isText     bool
	constant   float64
	isConstant bool
	num, den   []float64
	// COMPU-INVERSE-VALUE: the way back where the scale has none
	inverse    float64
	hasInverse bool
}

// Physical is a physical value: a number or, for a conversion to text,
// a text. It is a value and may be compared with ==.
type Physical struct {
	Value  float64
	Text   string
	IsText bool
}

func (p Physical) String() string {
	if p.IsText {
		return p.Text
	}
	return formatNumber(p.Value)
}

// TextEntry is one text of a conversion to text with the internal
// values it stands for. It is a value and may be compared with ==.
type TextEntry struct {
	Lower, Upper float64
	Text         string
	// Mask is the mask of a BITFIELD_TEXTTABLE: the text holds if the
	// bits of the mask are a value from Lower to Upper. 0 if the entry
	// has none.
	Mask uint64
}

// CompuMethods returns the COMPU-METHODs of all files.
func (db *Database) CompuMethods() []*CompuMethod {
	list := db.byKind["COMPU-METHOD"]
	out := make([]*CompuMethod, len(list))
	for i, e := range list {
		out[i] = db.compuMethod(e)
	}
	return out
}

// compuMethod returns a view of a COMPU-METHOD, nil for no element.
func (db *Database) compuMethod(e *Element) *CompuMethod {
	if e == nil || e.Name != "COMPU-METHOD" {
		return nil
	}
	return &CompuMethod{View: db.view(e), c: db.conversion(e)}
}

// conversion reads the conversion of a COMPU-METHOD, once for every
// element.
func (db *Database) conversion(e *Element) *conversion {
	if c, ok := db.ready.Load(e); ok {
		return c.(*conversion)
	}
	c := &conversion{category: CompuCategory(e.Value("CATEGORY")), toPhys: readTable(e.Child("COMPU-INTERNAL-TO-PHYS")), toInternal: readTable(e.Child("COMPU-PHYS-TO-INTERNAL"))}
	if c.category == "" {
		c.category = CompuIdentical
	}
	made, _ := db.ready.LoadOrStore(e, c)
	return made.(*conversion)
}

// Category returns the kind of the conversion, IDENTICAL if the file
// gives none. It decides how values are converted.
func (c *CompuMethod) Category() CompuCategory { return c.c.category }

// readTable reads one direction; nil if the file does not give it.
func readTable(e *Element) *compuTable {
	if e == nil {
		return nil
	}
	list := e.Child("COMPU-SCALES").All("COMPU-SCALE")
	t := &compuTable{scales: make([]compuScale, len(list))}
	for i, s := range list {
		scale := &t.scales[i]
		scale.lower, scale.upper = readLimit(s.Child("LOWER-LIMIT")), readLimit(s.Child("UPPER-LIMIT"))
		if scale.label = s.Value("SHORT-LABEL"); scale.label == "" {
			scale.label = s.Value("SYMBOL")
		}
		if mask, ok := parseInt(s.Value("MASK")); ok {
			scale.mask, scale.masked = uint64(mask), true
		}
		scale.inverse, scale.hasInverse = number(s.Child("COMPU-INVERSE-VALUE").Child("V"))
		if k := s.Child("COMPU-CONST"); k != nil {
			if vt := k.Child("VT"); vt != nil {
				scale.text, scale.isText = vt.Text, true
			} else {
				scale.constant, scale.isConstant = number(k.Child("V"))
			}
		}
		if r := s.Child("COMPU-RATIONAL-COEFFS"); r != nil {
			scale.num, scale.den = readCoeffs(r.Child("COMPU-NUMERATOR")), readCoeffs(r.Child("COMPU-DENOMINATOR"))
		}
	}
	if d := e.Child("COMPU-DEFAULT-VALUE"); d != nil {
		if vt := d.Child("VT"); vt != nil {
			t.fallback, t.hasFallback = Physical{Text: vt.Text, IsText: true}, true
		} else if v, ok := number(d.Child("V")); ok {
			t.fallback, t.hasFallback = Physical{Value: v}, true
		}
	}
	return t
}

// readCoeffs reads the coefficients of a polynomial. One that is no
// number makes the polynomial no number.
func readCoeffs(e *Element) []float64 {
	list := e.All("V")
	if len(list) == 0 {
		return nil
	}
	out := make([]float64, len(list))
	for i, v := range list {
		x, ok := parseNumber(v.Text)
		if !ok {
			x = math.NaN()
		}
		out[i] = x
	}
	return out
}

// holds reports whether a value is in the interval of the scale. A
// scale that is one value (a text, a number) and has no upper limit
// stands for its lower limit alone.
func (s *compuScale) holds(x float64) bool {
	upper := s.upper
	if !upper.given && s.lower.given && s.num == nil {
		upper = limit{given: true, value: s.lower.value}
	}
	return between(s.lower, upper, x)
}

// polynomial works out a polynomial by Horner's scheme.
func polynomial(coeffs []float64, x float64) float64 {
	sum := 0.0
	for i := len(coeffs) - 1; i >= 0; i-- {
		sum = sum*x + coeffs[i]
	}
	return sum
}

// apply converts in the direction the file writes.
func (t *compuTable) apply(x float64) (Physical, error) {
	for i := range t.scales {
		s := &t.scales[i]
		if !s.holds(x) {
			continue
		}
		switch {
		case s.isText:
			return Physical{Value: x, Text: s.text, IsText: true}, nil
		case s.isConstant:
			return Physical{Value: s.constant}, nil
		case s.num != nil:
			den := 1.0
			if s.den != nil {
				den = polynomial(s.den, x)
			}
			y := polynomial(s.num, x) / den
			if den == 0 || math.IsNaN(y) || math.IsInf(y, 0) {
				return Physical{}, fmt.Errorf("the calculation for %s has no finite result", formatNumber(x))
			}
			return Physical{Value: y}, nil
		}
		return Physical{}, fmt.Errorf("COMPU-SCALE %d says nothing of its values", i+1)
	}
	if t.hasFallback {
		return t.fallback, nil
	}
	return Physical{}, fmt.Errorf("no COMPU-SCALE holds the value %s", formatNumber(x))
}

// invert converts against the direction the file writes: a line is
// solved, a constant leads back where the file says to what.
func (t *compuTable) invert(y float64) (float64, error) {
	for i := range t.scales {
		s := &t.scales[i]
		switch {
		case s.isText:
			continue
		case s.isConstant || (s.num != nil && (len(s.num) < 2 || s.num[1] == 0) && len(s.num) <= 2 && len(s.den) <= 1):
			value := s.constant
			if !s.isConstant {
				den := 1.0
				if len(s.den) == 1 {
					den = s.den[0]
				}
				value = s.num[0] / den
			}
			if value != y {
				continue
			}
			switch {
			case s.hasInverse:
				return s.inverse, nil
			case s.lower.given && !s.lower.open && (!s.upper.given || s.upper.value == s.lower.value):
				return s.lower.value, nil
			}
		case s.num != nil && len(s.num) == 2 && len(s.den) <= 1:
			den := 1.0
			if len(s.den) == 1 {
				den = s.den[0]
			}
			if x := (y*den - s.num[0]) / s.num[1]; s.holds(x) {
				return x, nil
			}
		}
	}
	return 0, fmt.Errorf("no COMPU-SCALE leads to the value %s", formatNumber(y))
}

// errNoDirection says that a COMPU-METHOD gives no scales at all.
var errNoDirection = errors.New("the COMPU-METHOD has neither COMPU-INTERNAL-TO-PHYS nor COMPU-PHYS-TO-INTERNAL")

// ToPhysical converts an internal value into the physical one. For a
// conversion to text the result is the text; its Value is the internal
// value then. A BITFIELD_TEXTTABLE gives the texts of all its bit
// fields, with ", " between them.
func (c *CompuMethod) ToPhysical(internal float64) (Physical, error) {
	k := c.c
	switch {
	case k.category == CompuIdentical || (k.toPhys == nil && k.toInternal == nil && !k.calculates()):
		return Physical{Value: internal}, nil
	case k.category == CompuBitfieldTextTable && k.toPhys != nil:
		if internal < 0 || internal != math.Trunc(internal) || internal >= 1<<64 {
			return Physical{}, fmt.Errorf("%s is no number of bits", formatNumber(internal))
		}
		var texts []string
		for i := range k.toPhys.scales {
			s := &k.toPhys.scales[i]
			if field := float64(uint64(internal) & s.mask); s.masked && s.isText && s.holds(field) {
				texts = append(texts, s.text)
			}
		}
		return Physical{Value: internal, Text: strings.Join(texts, ", "), IsText: true}, nil
	case k.toPhys != nil:
		return k.toPhys.apply(internal)
	case k.toInternal != nil:
		// the file gives the other direction: a text is found by its
		// number, a line is solved
		for i := range k.toInternal.scales {
			if s := &k.toInternal.scales[i]; s.isConstant && s.constant == internal && s.lower.given && s.lower.text != "" && math.IsNaN(s.lower.value) {
				return Physical{Value: internal, Text: s.lower.text, IsText: true}, nil
			}
		}
		y, err := k.toInternal.invert(internal)
		return Physical{Value: y}, err
	}
	return Physical{}, errNoDirection
}

// calculates reports whether the category is one that needs scales.
func (c *conversion) calculates() bool {
	switch c.category {
	case CompuLinear, CompuScaleLinear, CompuRatFunc, CompuScaleRatFunc, CompuTextTable, CompuScaleLinearAndTextTable, CompuScaleRationalAndTextTable, CompuTabNoIntp, CompuBitfieldTextTable:
		return true
	}
	return false
}

// ToInternal converts a physical number into the internal value. It is
// an error if the conversion has no way back for the number: only
// lines are solved; a curve (RAT_FUNC) has a way back if the file
// gives both directions.
func (c *CompuMethod) ToInternal(physical float64) (float64, error) {
	k := c.c
	switch {
	case k.category == CompuIdentical || (k.toPhys == nil && k.toInternal == nil && !k.calculates()):
		return physical, nil
	case k.toInternal != nil:
		p, err := k.toInternal.apply(physical)
		if err == nil && p.IsText {
			err = fmt.Errorf("the way back of %s is a text", formatNumber(physical))
		}
		return p.Value, err
	case k.toPhys != nil:
		return k.toPhys.invert(physical)
	}
	return 0, errNoDirection
}

// TextToInternal returns the internal value a text of a conversion to
// text stands for: the one the file names for the way back
// (COMPU-INVERSE-VALUE), else the lower limit of the range of the text.
func (c *CompuMethod) TextToInternal(text string) (float64, error) {
	if k := c.c.toPhys; k != nil {
		for i := range k.scales {
			s := &k.scales[i]
			switch {
			case !s.isText || s.text != text || s.masked:
			case s.hasInverse:
				return s.inverse, nil
			case s.lower.given && !s.lower.open && !math.IsNaN(s.lower.value):
				return s.lower.value, nil
			}
		}
	}
	if k := c.c.toInternal; k != nil {
		for i := range k.scales {
			if s := &k.scales[i]; s.isConstant && s.lower.text == text {
				return s.constant, nil
			}
		}
	}
	return 0, fmt.Errorf("the COMPU-METHOD %s has no text %q", c.ShortName, text)
}

// Texts returns the texts of a conversion to text in the order of the
// file, with the internal values each stands for.
func (c *CompuMethod) Texts() []TextEntry {
	var out []TextEntry
	if k := c.c.toPhys; k != nil {
		for i := range k.scales {
			if s := &k.scales[i]; s.isText {
				entry := TextEntry{Lower: s.lower.value, Upper: s.upper.value, Text: s.text, Mask: s.mask}
				if !s.upper.given {
					entry.Upper = entry.Lower
				}
				out = append(out, entry)
			}
		}
	}
	return out
}

// Unit returns the unit of the physical value, nil if the COMPU-METHOD
// names none.
func (c *CompuMethod) Unit() *Unit {
	return c.db.unit(c.db.Target(c.Element.Child("UNIT-REF")))
}
