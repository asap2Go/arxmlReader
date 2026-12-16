package arxmlReader

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// BusKind is the kind of bus of a cluster: the name of its element
// without -CLUSTER.
type BusKind string

// The kinds of bus of the classic platform. A cluster of another kind
// has the name of its element without -CLUSTER all the same.
const (
	BusCAN      BusKind = "CAN"
	BusLIN      BusKind = "LIN"
	BusFlexRay  BusKind = "FLEXRAY"
	BusEthernet BusKind = "ETHERNET"
	BusJ1939    BusKind = "J-1939"
	BusTTCAN    BusKind = "TTCAN"
)

// Cluster is a communication cluster: a bus with everything that is
// sent on it.
type Cluster struct {
	View
	// Kind is the kind of bus: the name of the element without -CLUSTER.
	Kind BusKind
}

// Channel is a physical channel of a cluster.
type Channel struct {
	View
}

// FrameTriggering says how a frame is sent on a channel: under which
// identifier, by whom, to whom.
type FrameTriggering struct {
	View
}

// Frame is a frame: the bytes that travel in one piece, and the PDUs
// in them.
type Frame struct {
	View
	// Kind is the name of the element: CAN-FRAME,
	// LIN-UNCONDITIONAL-FRAME, FLEXRAY-FRAME, ETHERNET-FRAME and others.
	Kind string
}

// ByteOrder is the order in which the bytes of a value lie.
type ByteOrder int

const (
	// LittleEndian is MOST-SIGNIFICANT-BYTE-LAST: the byte that counts
	// least comes first. The start position is the bit that counts
	// least.
	LittleEndian ByteOrder = iota
	// BigEndian is MOST-SIGNIFICANT-BYTE-FIRST. The start position is the
	// bit that counts most.
	BigEndian
	// Opaque is OPAQUE: bytes that are no number and are not turned
	// round.
	Opaque
)

func (o ByteOrder) String() string {
	switch o {
	case LittleEndian:
		return "little endian"
	case BigEndian:
		return "big endian"
	case Opaque:
		return "opaque"
	}
	return "ByteOrder(" + strconv.Itoa(int(o)) + ")"
}

// byteOrder reads PACKING-BYTE-ORDER.
func byteOrder(text string) ByteOrder {
	switch text {
	case "MOST-SIGNIFICANT-BYTE-FIRST":
		return BigEndian
	case "OPAQUE":
		return Opaque
	}
	return LittleEndian
}

// PDUMapping says where a PDU lies in a frame.
type PDUMapping struct {
	View
	// StartPosition is the bit of the frame at which the PDU starts; bit 0
	// is the bit of the first byte that counts least.
	StartPosition int
	ByteOrder     ByteOrder
	// PDU is the PDU, nil if it is in none of the files.
	PDU *PDU
}

// PDU is a protocol data unit: a group of signals that is sent
// together, or data of another kind.
type PDU struct {
	View
	// Kind is the name of the element: I-SIGNAL-I-PDU for signals,
	// MULTIPLEXED-I-PDU, CONTAINER-I-PDU, SECURED-I-PDU, N-PDU, NM-PDU,
	// DCM-I-PDU, GENERAL-PURPOSE-PDU and others.
	Kind string
}

// TransferProperty says what a new value of a signal does to the
// sending of its PDU: the TRANSFER-PROPERTY of the mapping.
type TransferProperty string

// The values of TRANSFER-PROPERTY.
const (
	TransferPending                            TransferProperty = "PENDING"
	TransferTriggered                          TransferProperty = "TRIGGERED"
	TransferTriggeredOnChange                  TransferProperty = "TRIGGERED-ON-CHANGE"
	TransferTriggeredOnChangeWithoutRepetition TransferProperty = "TRIGGERED-ON-CHANGE-WITHOUT-REPETITION"
	TransferTriggeredWithoutRepetition         TransferProperty = "TRIGGERED-WITHOUT-REPETITION"
)

// SignalMapping says where a signal lies in a PDU.
type SignalMapping struct {
	View
	// StartPosition is the bit of the PDU at which the signal starts. Bit
	// 0 is the bit of the first byte that counts least, bit 8 the one of
	// the second byte. For a little-endian signal it is the bit of the
	// signal that counts least, for a big-endian one the bit that counts
	// most.
	StartPosition int
	ByteOrder     ByteOrder
	// Signal is the signal, nil for the mapping of a signal group and for
	// a signal that is in none of the files.
	Signal *Signal
	// Group is the I-SIGNAL-GROUP of a mapping that is one of a group.
	Group *Element
	// TransferProperty is the TRANSFER-PROPERTY, "" if the file gives
	// none.
	TransferProperty TransferProperty
	// UpdateBit is the position of the bit that says that the signal was
	// updated (UPDATE-INDICATION-BIT-POSITION), -1 if it has none.
	UpdateBit int
}

// Signal is an I-SIGNAL: a value that is sent on a bus.
type Signal struct {
	View
}

// ECU is an ECU-INSTANCE: a control unit on the buses.
type ECU struct {
	View
}

// variant returns the content of an element that the files keep inside
// a variant: X-VARIANTS / X-CONDITIONAL. It is the first variant, and
// the element itself if it has none.
func variant(e *Element) *Element {
	if e == nil {
		return nil
	}
	for _, c := range e.Children {
		if strings.HasSuffix(c.Name, "-VARIANTS") {
			for _, v := range c.Children {
				if strings.HasSuffix(v.Name, "-CONDITIONAL") {
					return v
				}
			}
		}
	}
	return e
}

// kinds returns the elements with a SHORT-NAME whose names end in a
// suffix, in the order of the alphabet of the names and then of the
// files.
func (db *Database) kinds(suffix string) []*Element {
	var out []*Element
	for _, kind := range db.Kinds() {
		if strings.HasSuffix(kind, suffix) {
			out = append(out, db.byKind[kind]...)
		}
	}
	return out
}

// Clusters returns the clusters of all files.
func (db *Database) Clusters() []*Cluster {
	list := db.kinds("-CLUSTER")
	out := make([]*Cluster, len(list))
	for i, e := range list {
		out[i] = &Cluster{View: db.view(e), Kind: BusKind(strings.TrimSuffix(e.Name, "-CLUSTER"))}
	}
	return out
}

// Baudrate returns the speed of the bus in bits a second (BAUDRATE); ok
// is false if the file gives none.
func (c *Cluster) Baudrate() (float64, bool) { return number(variant(c.Element).Child("BAUDRATE")) }

// FDBaudrate returns the speed of the data phase of CAN FD
// (CAN-FD-BAUDRATE).
func (c *Cluster) FDBaudrate() (float64, bool) {
	return number(variant(c.Element).Child("CAN-FD-BAUDRATE"))
}

// Channels returns the physical channels of the cluster.
func (c *Cluster) Channels() []*Channel {
	var out []*Channel
	for _, e := range childrenOf(variant(c.Element).Child("PHYSICAL-CHANNELS")) {
		out = append(out, &Channel{View: c.db.view(e)})
	}
	return out
}

// FrameTriggerings returns the frames that are sent on the channel.
func (ch *Channel) FrameTriggerings() []*FrameTriggering {
	var out []*FrameTriggering
	for _, e := range childrenOf(ch.Element.Child("FRAME-TRIGGERINGS")) {
		out = append(out, &FrameTriggering{View: ch.db.view(e)})
	}
	return out
}

// Identifier returns the identifier under which the frame is sent: the
// identifier of CAN or LIN (IDENTIFIER), or the slot of FlexRay
// (SLOT-ID). ok is false if the file gives none.
func (t *FrameTriggering) Identifier() (id uint32, ok bool) {
	e := t.Element.Child("IDENTIFIER")
	if e == nil {
		e = t.Element.Child("ABSOLUTELY-SCHEDULED-TIMINGS").Child("FLEXRAY-ABSOLUTELY-SCHEDULED-TIMING").Child("SLOT-ID")
	}
	if e == nil {
		return 0, false
	}
	n, ok := parseInt(e.Text)
	if !ok || n < 0 || n > math.MaxUint32 {
		return 0, false
	}
	return uint32(n), true
}

// Extended reports whether the identifier is one of 29 bits
// (CAN-ADDRESSING-MODE is EXTENDED).
func (t *FrameTriggering) Extended() bool {
	return t.Element.Value("CAN-ADDRESSING-MODE") == "EXTENDED"
}

// FD reports whether the frame is sent as CAN FD
// (CAN-FRAME-TX-BEHAVIOR is CAN-FD).
func (t *FrameTriggering) FD() bool { return t.Element.Value("CAN-FRAME-TX-BEHAVIOR") == "CAN-FD" }

// Frame returns the frame, nil if it is in none of the files.
func (t *FrameTriggering) Frame() *Frame {
	return t.db.frame(t.db.Target(t.Element.Child("FRAME-REF")))
}

// Senders returns the control units that send the frame on this
// channel, Receivers those that receive it: the owners of the ports the
// triggering names, by their direction, each once and in the order of
// the file.
func (t *FrameTriggering) Senders() []*ECU { return t.ecus("OUT") }

// Receivers returns the control units that receive the frame on this
// channel.
func (t *FrameTriggering) Receivers() []*ECU { return t.ecus("IN") }

func (t *FrameTriggering) ecus(direction string) []*ECU {
	var out []*ECU
	for _, ref := range t.Element.Child("FRAME-PORT-REFS").All("FRAME-PORT-REF") {
		port := t.db.Target(ref)
		if port.Value("COMMUNICATION-DIRECTION") != direction {
			continue
		}
		// a control unit that is split over files is one, by its path
		ecu := t.db.ecu(t.db.firstPart(owner(port, "ECU-INSTANCE")))
		if ecu == nil {
			continue
		}
		known := false
		for _, o := range out {
			known = known || o.Path() == ecu.Path()
		}
		if !known {
			out = append(out, ecu)
		}
	}
	return out
}

// Frames returns the frames of all files.
func (db *Database) Frames() []*Frame {
	list := db.kinds("-FRAME")
	out := make([]*Frame, len(list))
	for i, e := range list {
		out[i] = db.frame(e)
	}
	return out
}

func (db *Database) frame(e *Element) *Frame {
	if e == nil || !strings.HasSuffix(e.Name, "-FRAME") {
		return nil
	}
	return &Frame{View: db.view(e), Kind: e.Name}
}

// Length returns the number of bytes of the frame (FRAME-LENGTH), 0 if
// the file gives none.
func (f *Frame) Length() int {
	n, _ := integer(f.Element.Child("FRAME-LENGTH"))
	return n
}

// PDUs returns the PDUs of the frame with their places.
func (f *Frame) PDUs() []*PDUMapping {
	list := f.Element.Child("PDU-TO-FRAME-MAPPINGS").All("PDU-TO-FRAME-MAPPING")
	out := make([]*PDUMapping, len(list))
	for i, e := range list {
		m := &PDUMapping{View: f.db.view(e), ByteOrder: byteOrder(e.Value("PACKING-BYTE-ORDER")), PDU: f.db.pdu(f.db.Target(e.Child("PDU-REF")))}
		m.StartPosition, _ = integer(e.Child("START-POSITION"))
		out[i] = m
	}
	return out
}

// Triggerings returns where the frame is sent: the frame triggerings
// that name it.
func (f *Frame) Triggerings() []*FrameTriggering {
	var out []*FrameTriggering
	for _, ref := range f.db.usersOf(f.db.paths[f.Element]) {
		if ref.Name == "FRAME-REF" && ref.parent != nil && strings.HasSuffix(ref.parent.Name, "-FRAME-TRIGGERING") {
			out = append(out, &FrameTriggering{View: f.db.view(ref.parent)})
		}
	}
	return out
}

// Bytes returns the bytes of a frame that are the PDU: from the byte of
// its start position on, as many as the PDU is long, or all that
// follow if the PDU names no length. It is nil if the frame is too
// short for them.
func (m *PDUMapping) Bytes(frame []byte) []byte {
	start := m.StartPosition / 8
	if start < 0 || start > len(frame) {
		return nil
	}
	if m.PDU != nil {
		if n := m.PDU.Length(); n > 0 {
			if start+n > len(frame) {
				return nil
			}
			return frame[start : start+n]
		}
	}
	return frame[start:]
}

// PDUs returns the PDUs of all files.
func (db *Database) PDUs() []*PDU {
	list := db.kinds("-PDU")
	out := make([]*PDU, len(list))
	for i, e := range list {
		out[i] = db.pdu(e)
	}
	return out
}

func (db *Database) pdu(e *Element) *PDU {
	if e == nil || !strings.HasSuffix(e.Name, "-PDU") {
		return nil
	}
	return &PDU{View: db.view(e), Kind: e.Name}
}

// Length returns the number of bytes of the PDU (LENGTH), 0 if the
// file gives none.
func (p *PDU) Length() int {
	n, _ := integer(p.Element.Child("LENGTH"))
	return n
}

// CycleTime returns the time between two sendings of a PDU that is sent
// in a cycle; ok is false for a PDU that is not.
func (p *PDU) CycleTime() (time.Duration, bool) {
	timing := variant(p.Element.Child("I-PDU-TIMING-SPECIFICATIONS").Child("I-PDU-TIMING"))
	cyclic := timing.Child("TRANSMISSION-MODE-DECLARATION").Child("TRANSMISSION-MODE-TRUE-TIMING").Child("CYCLIC-TIMING")
	return duration(cyclic.Child("TIME-PERIOD").Child("VALUE"))
}

// Signals returns the signals of the PDU with their places, in the
// order of the file.
func (p *PDU) Signals() []*SignalMapping {
	list := p.Element.Child("I-SIGNAL-TO-PDU-MAPPINGS").All("I-SIGNAL-TO-I-PDU-MAPPING")
	out := make([]*SignalMapping, len(list))
	for i, e := range list {
		m := &SignalMapping{View: p.db.view(e), ByteOrder: byteOrder(e.Value("PACKING-BYTE-ORDER")), TransferProperty: TransferProperty(e.Value("TRANSFER-PROPERTY")), UpdateBit: -1,
			Signal: p.db.signal(p.db.Target(e.Child("I-SIGNAL-REF"))), Group: p.db.Target(e.Child("I-SIGNAL-GROUP-REF"))}
		m.StartPosition, _ = integer(e.Child("START-POSITION"))
		if bit, ok := integer(e.Child("UPDATE-INDICATION-BIT-POSITION")); ok {
			m.UpdateBit = bit
		}
		out[i] = m
	}
	return out
}

// Signal returns the mapping of the signal with a SHORT-NAME, nil if
// the PDU has none.
func (p *PDU) Signal(shortName string) *SignalMapping {
	for _, m := range p.Signals() {
		if m.Signal != nil && m.Signal.ShortName == shortName {
			return m
		}
	}
	return nil
}

// Frames returns the frames the PDU is sent in.
func (p *PDU) Frames() []*Frame {
	var out []*Frame
	for _, ref := range p.db.usersOf(p.db.paths[p.Element]) {
		if ref.Name == "PDU-REF" && ref.parent != nil && ref.parent.Name == "PDU-TO-FRAME-MAPPING" {
			if f := p.db.frame(owner(ref.parent.parent, p.db.frameKinds()...)); f != nil {
				out = append(out, f)
			}
		}
	}
	return out
}

// frameKinds returns the names of the elements that are frames.
func (db *Database) frameKinds() []string {
	var out []string
	for kind := range db.byKind {
		if strings.HasSuffix(kind, "-FRAME") {
			out = append(out, kind)
		}
	}
	return out
}

// PDUPart is one of the PDUs a multiplexed PDU is put together of. Its
// element is the STATIC-PART or the DYNAMIC-PART-ALTERNATIVE.
type PDUPart struct {
	View
	// PDU is the part, nil if it is in none of the files.
	PDU *PDU
	// Static is true for the part that is always there. The other parts
	// take turns: the one whose Selector the selector field holds is the
	// one in the message.
	Static   bool
	Selector int
}

// Parts returns the parts of a MULTIPLEXED-I-PDU: the static part and
// the parts that take turns. Other PDUs have none.
func (p *PDU) Parts() []*PDUPart {
	var out []*PDUPart
	for _, s := range p.Element.Child("STATIC-PARTS").All("STATIC-PART") {
		out = append(out, &PDUPart{View: p.db.view(s), PDU: p.db.pdu(p.db.Target(s.Child("I-PDU-REF"))), Static: true})
	}
	for _, d := range p.Element.Child("DYNAMIC-PARTS").All("DYNAMIC-PART") {
		for _, a := range d.Child("DYNAMIC-PART-ALTERNATIVES").All("DYNAMIC-PART-ALTERNATIVE") {
			part := &PDUPart{View: p.db.view(a), PDU: p.db.pdu(p.db.Target(a.Child("I-PDU-REF")))}
			part.Selector, _ = integer(a.Child("SELECTOR-FIELD-CODE"))
			out = append(out, part)
		}
	}
	return out
}

// Selector is the place of the selector field of a multiplexed PDU:
// the field whose value says which of the parts that take turns a
// message holds. It is a value and may be compared with ==.
type Selector struct {
	// StartPosition is the bit of the PDU at which the field starts,
	// counted as the start position of a signal.
	StartPosition int
	// Length is the number of bits of the field.
	Length    int
	ByteOrder ByteOrder
}

// Selector returns the selector field of a MULTIPLEXED-I-PDU; ok is
// false for other PDUs.
func (p *PDU) Selector() (Selector, bool) {
	length, ok := integer(p.Element.Child("SELECTOR-FIELD-LENGTH"))
	if !ok {
		return Selector{}, false
	}
	start, _ := integer(p.Element.Child("SELECTOR-FIELD-START-POSITION"))
	return Selector{StartPosition: start, Length: length, ByteOrder: byteOrder(p.Element.Value("SELECTOR-FIELD-BYTE-ORDER"))}, true
}

// Signals returns the I-SIGNALs of all files.
func (db *Database) Signals() []*Signal {
	list := db.byKind["I-SIGNAL"]
	out := make([]*Signal, len(list))
	for i, e := range list {
		out[i] = db.signal(e)
	}
	return out
}

func (db *Database) signal(e *Element) *Signal {
	if e == nil || e.Name != "I-SIGNAL" {
		return nil
	}
	return &Signal{View: db.view(e)}
}

// Length returns the number of bits of the signal (LENGTH).
func (s *Signal) Length() int {
	n, _ := integer(s.Element.Child("LENGTH"))
	return n
}

// SystemSignal returns the SYSTEM-SIGNAL the signal carries, nil if it
// names none.
func (s *Signal) SystemSignal() *Element { return s.db.Target(s.Element.Child("SYSTEM-SIGNAL-REF")) }

// Props returns how the signal is stored and converted: what the
// signal says of its form on the bus (NETWORK-REPRESENTATION-PROPS),
// completed by what its system signal says (PHYSICAL-PROPS). They are
// made for every call and belong to the caller.
func (s *Signal) Props() *DataProps {
	if s.db == nil {
		return &DataProps{}
	}
	return s.db.signalProps(s.Element)
}

func (db *Database) signalProps(e *Element) *DataProps {
	return db.props(e.Child("NETWORK-REPRESENTATION-PROPS"), db.Target(e.Child("SYSTEM-SIGNAL-REF")).Child("PHYSICAL-PROPS"))
}

// props returns the properties Decode and Encode go by, made once for
// every signal. They are never handed out, so that no program can
// change them under another.
func (s *Signal) props() *DataProps {
	if s.db == nil {
		return &DataProps{}
	}
	if p, ok := s.db.ready.Load(s.Element); ok {
		return p.(*DataProps)
	}
	p, _ := s.db.ready.LoadOrStore(s.Element, s.db.signalProps(s.Element))
	return p.(*DataProps)
}

// InitValue returns the internal value the signal has before it was
// first sent (INIT-VALUE); ok is false if the file gives none or one
// that is no number.
func (s *Signal) InitValue() (float64, bool) {
	return number(s.Element.Child("INIT-VALUE").Child("NUMERICAL-VALUE-SPECIFICATION").Child("VALUE"))
}

// PDUs returns the PDUs the signal is sent in.
func (s *Signal) PDUs() []*PDU {
	var out []*PDU
	for _, ref := range s.db.usersOf(s.db.paths[s.Element]) {
		if ref.Name == "I-SIGNAL-REF" && ref.parent != nil && ref.parent.Name == "I-SIGNAL-TO-I-PDU-MAPPING" {
			if p := s.db.pdu(owner(ref.parent, "I-SIGNAL-I-PDU")); p != nil {
				out = append(out, p)
			}
		}
	}
	return out
}

// ECUs returns the control units of all files.
func (db *Database) ECUs() []*ECU {
	list := db.byKind["ECU-INSTANCE"]
	out := make([]*ECU, len(list))
	for i, e := range list {
		out[i] = db.ecu(e)
	}
	return out
}

func (db *Database) ecu(e *Element) *ECU {
	if e == nil || e.Name != "ECU-INSTANCE" {
		return nil
	}
	return &ECU{View: db.view(e)}
}

// SignalValue is the value of a signal in a message. It is a value and
// may be compared with ==.
type SignalValue struct {
	// Raw are the bits of the signal as a number without a sign.
	Raw uint64
	// Internal is the internal value: the bits read as the base type of
	// the signal says, with a sign or as a float.
	Internal float64
	// Physical is the internal value after the conversion of the signal.
	Physical Physical
	// Unit is the unit of the physical value, "" if the signal has none.
	Unit string
}

// String writes the physical value with its unit.
func (v SignalValue) String() string {
	if v.Unit == "" || v.Physical.IsText {
		return v.Physical.String()
	}
	return v.Physical.String() + " " + v.Unit
}

// errSignal says that a mapping has no signal to read.
var errSignal = errors.New("the mapping has no signal")

// bits walks the bits of a signal in a message from the bit that counts
// least to the one that counts most, and calls f with the byte, the
// bit in it and the bit of the value. It is an error if the message
// does not hold them all.
func (m *SignalMapping) bits(size int, f func(index, bit, valueBit int)) error {
	if m.Signal == nil {
		return errSignal
	}
	length := m.Signal.Length()
	if length < 1 || length > 64 {
		return fmt.Errorf("the signal %s has %d bits; a number has 1 to 64", m.Signal.ShortName, length)
	}
	if m.StartPosition < 0 {
		return fmt.Errorf("the signal %s starts at bit %d", m.Signal.ShortName, m.StartPosition)
	}
	index, bit := m.StartPosition/8, m.StartPosition%8
	// the last byte of the signal is known before a bit is touched, so
	// that a signal that does not fit leaves the message as it was
	last := (m.StartPosition + length - 1) / 8
	if m.ByteOrder == BigEndian {
		last = index
		if rest := length - bit - 1; rest > 0 {
			last += (rest + 7) / 8
		}
	}
	if last >= size {
		return fmt.Errorf("the signal %s does not fit into %d bytes", m.Signal.ShortName, size)
	}
	if m.ByteOrder == BigEndian {
		// from the bit that counts most downwards, into the next byte at
		// its top bit
		for i := length - 1; i >= 0; i-- {
			f(index, bit, i)
			if bit--; bit < 0 {
				index, bit = index+1, 7
			}
		}
		return nil
	}
	for i := 0; i < length; i++ {
		f(index, bit, i)
		if bit++; bit > 7 {
			index, bit = index+1, 0
		}
	}
	return nil
}

// Raw takes the bits of the signal out of the bytes of its PDU, as a
// number without a sign.
func (m *SignalMapping) Raw(pdu []byte) (uint64, error) {
	var raw uint64
	err := m.bits(len(pdu), func(index, bit, valueBit int) {
		raw |= uint64(pdu[index]>>uint(bit)&1) << uint(valueBit)
	})
	return raw, err
}

// SetRaw writes the bits of the signal into the bytes of its PDU. The
// other bits stay.
func (m *SignalMapping) SetRaw(pdu []byte, raw uint64) error {
	if m.Signal != nil {
		if length := m.Signal.Length(); length >= 1 && length < 64 && raw>>uint(length) != 0 {
			return fmt.Errorf("%d does not fit into the %d bits of the signal %s", raw, length, m.Signal.ShortName)
		}
	}
	return m.bits(len(pdu), func(index, bit, valueBit int) {
		pdu[index] = pdu[index]&^(1<<uint(bit)) | byte(raw>>uint(valueBit)&1)<<uint(bit)
	})
}

// Decode reads the signal from the bytes of its PDU: the bits, the
// internal value they are by the base type of the signal, and the
// physical value by its COMPU-METHOD. A signal without a COMPU-METHOD
// has its internal value as the physical one. If the conversion has no
// result for the value, the error says so and the value has its bits
// and its internal value all the same.
func (m *SignalMapping) Decode(pdu []byte) (SignalValue, error) {
	raw, err := m.Raw(pdu)
	if err != nil {
		return SignalValue{}, err
	}
	props := m.Signal.props()
	v := SignalValue{Raw: raw, Internal: internalOf(raw, m.Signal.Length(), props.BaseType)}
	if props.Unit != nil {
		v.Unit = props.Unit.DisplayName
	}
	v.Physical = Physical{Value: v.Internal}
	if props.CompuMethod != nil {
		if v.Physical, err = props.CompuMethod.ToPhysical(v.Internal); err != nil {
			return v, fmt.Errorf("the signal %s: %w", m.Signal.ShortName, err)
		}
	}
	return v, nil
}

// internalOf reads bits as the number a base type says they are.
func internalOf(raw uint64, length int, base *BaseType) float64 {
	switch {
	case base != nil && base.Float() && length == 32:
		return float64(math.Float32frombits(uint32(raw)))
	case base != nil && base.Float() && length == 64:
		return math.Float64frombits(raw)
	case base != nil && base.Signed() && length < 64 && raw>>uint(length-1)&1 == 1:
		switch base.Encoding {
		case "SM":
			return -float64(raw &^ (1 << uint(length-1)))
		case "1C":
			return -float64(^raw & (1<<uint(length) - 1))
		}
		return float64(int64(raw | ^uint64(0)<<uint(length))) // the sign fills the bits above
	case base != nil && base.Signed():
		return float64(int64(raw))
	}
	return float64(raw)
}

// rawOf turns an internal value into the bits a base type gives it.
func rawOf(internal float64, length int, base *BaseType) (uint64, error) {
	if base != nil && base.Float() && (length == 32 || length == 64) {
		if length == 32 {
			return uint64(math.Float32bits(float32(internal))), nil
		}
		return math.Float64bits(internal), nil
	}
	r := math.Round(internal)
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return 0, fmt.Errorf("%v is no value of a signal", internal)
	}
	least, above := 0.0, math.Ldexp(1, length) // from least to below above
	if base != nil && base.Signed() {
		least, above = -math.Ldexp(1, length-1), math.Ldexp(1, length-1)
		if base.Encoding != "2C" {
			least++
		}
	}
	if r < least || r >= above {
		return 0, fmt.Errorf("%s does not fit into %d bits", formatNumber(r), length)
	}
	if r >= 0 {
		return uint64(r), nil
	}
	mask := uint64(math.MaxUint64)
	if length < 64 {
		mask = 1<<uint(length) - 1
	}
	switch base.Encoding {
	case "SM":
		return uint64(-r) | 1<<uint(length-1), nil
	case "1C":
		return ^uint64(-r) & mask, nil
	}
	return uint64(int64(r)) & mask, nil
}

// Encode writes a physical value of the signal into the bytes of its
// PDU: it is converted by the COMPU-METHOD of the signal, rounded to
// a whole number unless the signal is a float, and written into the
// bits of the signal. The other bits stay.
func (m *SignalMapping) Encode(pdu []byte, physical float64) error {
	if m.Signal == nil {
		return errSignal
	}
	props := m.Signal.props()
	internal := physical
	if props.CompuMethod != nil {
		var err error
		if internal, err = props.CompuMethod.ToInternal(physical); err != nil {
			return fmt.Errorf("the signal %s: %w", m.Signal.ShortName, err)
		}
	}
	return m.encodeInternal(pdu, internal, props)
}

// EncodeText writes the value a text of the signal stands for.
func (m *SignalMapping) EncodeText(pdu []byte, text string) error {
	if m.Signal == nil {
		return errSignal
	}
	props := m.Signal.props()
	if props.CompuMethod == nil {
		return fmt.Errorf("the signal %s has no texts", m.Signal.ShortName)
	}
	internal, err := props.CompuMethod.TextToInternal(text)
	if err != nil {
		return fmt.Errorf("the signal %s: %w", m.Signal.ShortName, err)
	}
	return m.encodeInternal(pdu, internal, props)
}

func (m *SignalMapping) encodeInternal(pdu []byte, internal float64, props *DataProps) error {
	raw, err := rawOf(internal, m.Signal.Length(), props.BaseType)
	if err != nil {
		return fmt.Errorf("the signal %s: %w", m.Signal.ShortName, err)
	}
	return m.SetRaw(pdu, raw)
}
