package arxmlReader

import "strings"

// Component is a software component type: an application component, a
// composition of components, a service, a driver and the other kinds.
type Component struct {
	Element   *Element
	ShortName string
	// Kind is the name of the element without -SW-COMPONENT-TYPE:
	// APPLICATION, COMPOSITION, SENSOR-ACTUATOR, SERVICE,
	// COMPLEX-DEVICE-DRIVER, ECU-ABSTRACTION, NV-BLOCK, PARAMETER,
	// SERVICE-PROXY.
	Kind string

	db *Database
}

// Port is a port of a component: where it offers or needs an
// interface.
type Port struct {
	Element   *Element
	ShortName string
	// Direction is P for a port that provides, R for one that requires,
	// PR for one that does both.
	Direction string
	// Interface is the interface of the port, nil if it is in none of the
	// files.
	Interface *Interface
}

// Interface is a port interface.
type Interface struct {
	Element   *Element
	ShortName string
	// Kind is the name of the element without -INTERFACE:
	// SENDER-RECEIVER, CLIENT-SERVER, MODE-SWITCH, PARAMETER, NV-DATA,
	// TRIGGER.
	Kind string
	// IsService says that the interface is one of a service of the basic
	// software (IS-SERVICE).
	IsService bool

	db *Database
}

// DataElement is a piece of data of an interface: a data element of a
// sender-receiver interface, a parameter, a piece of non-volatile
// data, or the argument of an operation.
type DataElement struct {
	Element   *Element
	ShortName string
	// Type is the data type, nil if it is in none of the files.
	Type *DataType
	// Direction is IN, OUT or INOUT for the argument of an operation, ""
	// otherwise.
	Direction string
}

// Operation is an operation of a client-server interface.
type Operation struct {
	Element   *Element
	ShortName string
	Arguments []*DataElement
	// PossibleErrors are the SHORT-NAMEs of the errors the operation may
	// answer with.
	PossibleErrors []string
}

// Runnable is a RUNNABLE-ENTITY: a function of a component that the
// run-time environment calls.
type Runnable struct {
	Element   *Element
	ShortName string
	// Symbol is the name of the function in the code.
	Symbol string
	// MinStartInterval is the least time in seconds between two starts.
	MinStartInterval float64
	// Concurrent says that the function may run several times at once.
	Concurrent bool
}

// Event is an event of a component: what makes a runnable start.
type Event struct {
	Element   *Element
	ShortName string
	// Kind is the name of the element: TIMING-EVENT, INIT-EVENT,
	// DATA-RECEIVED-EVENT, OPERATION-INVOKED-EVENT and others.
	Kind string
	// Runnable is the SHORT-NAME of the runnable the event starts.
	Runnable string
	// Period is the time in seconds between two starts by a TIMING-EVENT,
	// 0 for other events.
	Period float64
}

// Prototype is a component inside a composition.
type Prototype struct {
	Element   *Element
	ShortName string
	// Type is the type of the component, nil if it is in none of the
	// files.
	Type *Component
}

// Connector connects two ports inside a composition.
type Connector struct {
	Element   *Element
	ShortName string
	// Kind is ASSEMBLY for a connection between two components of the
	// composition, DELEGATION for one between a component and a port of
	// the composition itself, PASS-THROUGH for one between two ports of
	// the composition.
	Kind string
	// An assembly: the component that provides with its port, and the
	// one that requires with its port, by the SHORT-NAMEs of the
	// prototypes and of the ports.
	ProviderComponent, ProviderPort   string
	RequesterComponent, RequesterPort string
	// A delegation: the port inside is ProviderPort of ProviderComponent
	// or RequesterPort of RequesterComponent, and OuterPort is the port of
	// the composition.
	OuterPort string
}

// last returns the last SHORT-NAME of the path a reference names.
func last(ref *Element) string {
	if ref == nil {
		return ""
	}
	return ref.Text[strings.LastIndexByte(ref.Text, '/')+1:]
}

// Components returns the software component types of all files.
func (db *Database) Components() []*Component {
	list := db.kinds("-SW-COMPONENT-TYPE")
	out := make([]*Component, len(list))
	for i, e := range list {
		out[i] = db.component(e)
	}
	return out
}

// Component returns the software component type with a path, nil if
// there is none.
func (db *Database) Component(path string) *Component {
	for _, e := range db.byPath[path] {
		if c := db.component(e); c != nil {
			return c
		}
	}
	return nil
}

func (db *Database) component(e *Element) *Component {
	if e == nil || !strings.HasSuffix(e.Name, "-SW-COMPONENT-TYPE") {
		return nil
	}
	return &Component{Element: e, ShortName: e.ShortName(), Kind: strings.TrimSuffix(e.Name, "-SW-COMPONENT-TYPE"), db: db}
}

// Path returns the path of the component type.
func (c *Component) Path() string { return c.db.paths[c.Element] }

// Ports returns the ports of the component.
func (c *Component) Ports() []*Port {
	var out []*Port
	for _, e := range c.db.merged(c.Element, "PORTS") {
		p := &Port{Element: e, ShortName: e.ShortName()}
		var ref *Element
		switch e.Name {
		case "P-PORT-PROTOTYPE":
			p.Direction, ref = "P", e.Child("PROVIDED-INTERFACE-TREF")
		case "R-PORT-PROTOTYPE":
			p.Direction, ref = "R", e.Child("REQUIRED-INTERFACE-TREF")
		case "PR-PORT-PROTOTYPE":
			p.Direction, ref = "PR", e.Child("PROVIDED-REQUIRED-INTERFACE-TREF")
		default:
			continue
		}
		p.Interface = c.db.portInterface(c.db.Target(ref))
		out = append(out, p)
	}
	return out
}

// behaviors returns the internal behaviors of the component, of all
// its parts.
func (c *Component) behaviors() []*Element {
	var out []*Element
	for _, e := range c.db.merged(c.Element, "INTERNAL-BEHAVIORS") {
		// a behavior that is split is taken once; its lists are merged
		if parts := c.db.byPath[c.db.paths[e]]; e.Name == "SWC-INTERNAL-BEHAVIOR" && (len(parts) == 0 || c.db.firstPart(e) == e) {
			out = append(out, e)
		}
	}
	return out
}

// Runnables returns the runnables of the component.
func (c *Component) Runnables() []*Runnable {
	var out []*Runnable
	for _, b := range c.behaviors() {
		for _, e := range c.db.merged(b, "RUNNABLES") {
			r := &Runnable{Element: e, ShortName: e.ShortName(), Symbol: e.Value("SYMBOL"), Concurrent: isTrue(e.Value("CAN-BE-INVOKED-CONCURRENTLY"))}
			r.MinStartInterval, _ = number(e.Child("MINIMUM-START-INTERVAL"))
			out = append(out, r)
		}
	}
	return out
}

// Events returns the events of the component.
func (c *Component) Events() []*Event {
	var out []*Event
	for _, b := range c.behaviors() {
		for _, e := range c.db.merged(b, "EVENTS") {
			ev := &Event{Element: e, ShortName: e.ShortName(), Kind: e.Name, Runnable: last(e.Child("START-ON-EVENT-REF"))}
			ev.Period, _ = number(e.Child("PERIOD"))
			out = append(out, ev)
		}
	}
	return out
}

// Prototypes returns the components inside a composition.
func (c *Component) Prototypes() []*Prototype {
	var out []*Prototype
	for _, e := range c.db.merged(c.Element, "COMPONENTS") {
		out = append(out, &Prototype{Element: e, ShortName: e.ShortName(), Type: c.db.component(c.db.Target(e.Child("TYPE-TREF")))})
	}
	return out
}

// Connectors returns the connections inside a composition.
func (c *Component) Connectors() []*Connector {
	var out []*Connector
	for _, e := range c.db.merged(c.Element, "CONNECTORS") {
		k := &Connector{Element: e, ShortName: e.ShortName(), Kind: strings.TrimSuffix(e.Name, "-SW-CONNECTOR")}
		provider, requester := e.Child("PROVIDER-IREF"), e.Child("REQUESTER-IREF")
		if inner := e.Child("INNER-PORT-IREF"); inner != nil {
			provider, requester = inner.Child("P-PORT-IN-COMPOSITION-INSTANCE-REF"), inner.Child("R-PORT-IN-COMPOSITION-INSTANCE-REF")
			k.OuterPort = last(e.Child("OUTER-PORT-REF"))
		}
		k.ProviderComponent, k.ProviderPort = last(provider.Child("CONTEXT-COMPONENT-REF")), last(provider.Child("TARGET-P-PORT-REF"))
		k.RequesterComponent, k.RequesterPort = last(requester.Child("CONTEXT-COMPONENT-REF")), last(requester.Child("TARGET-R-PORT-REF"))
		if e.Name == "PASS-THROUGH-SW-CONNECTOR" {
			k.ProviderPort, k.RequesterPort = last(e.Child("PROVIDED-OUTER-PORT-REF")), last(e.Child("REQUIRED-OUTER-PORT-REF"))
		}
		out = append(out, k)
	}
	return out
}

// Interfaces returns the port interfaces of all files.
func (db *Database) Interfaces() []*Interface {
	var out []*Interface
	for _, e := range db.kinds("-INTERFACE") {
		if i := db.portInterface(e); i != nil {
			out = append(out, i)
		}
	}
	return out
}

// Interface returns the port interface with a path, nil if there is
// none.
func (db *Database) Interface(path string) *Interface {
	for _, e := range db.byPath[path] {
		if i := db.portInterface(e); i != nil {
			return i
		}
	}
	return nil
}

func (db *Database) portInterface(e *Element) *Interface {
	if e == nil || !strings.HasSuffix(e.Name, "-INTERFACE") {
		return nil
	}
	return &Interface{Element: e, ShortName: e.ShortName(), Kind: strings.TrimSuffix(e.Name, "-INTERFACE"), IsService: isTrue(e.Value("IS-SERVICE")), db: db}
}

// Path returns the path of the interface.
func (i *Interface) Path() string { return i.db.paths[i.Element] }

// DataElements returns the pieces of data of the interface: the data
// elements of a sender-receiver interface, the parameters of a
// parameter interface, the data of a non-volatile data interface.
func (i *Interface) DataElements() []*DataElement {
	var out []*DataElement
	for _, list := range []string{"DATA-ELEMENTS", "PARAMETERS", "NV-DATAS"} {
		for _, e := range i.Element.Child(list).All("VARIABLE-DATA-PROTOTYPE") {
			out = append(out, i.db.dataElement(e))
		}
		for _, e := range i.Element.Child(list).All("PARAMETER-DATA-PROTOTYPE") {
			out = append(out, i.db.dataElement(e))
		}
	}
	return out
}

func (db *Database) dataElement(e *Element) *DataElement {
	return &DataElement{Element: e, ShortName: e.ShortName(), Type: db.dataType(db.Target(e.Child("TYPE-TREF"))), Direction: e.Value("DIRECTION")}
}

// Operations returns the operations of a client-server interface.
func (i *Interface) Operations() []*Operation {
	var out []*Operation
	for _, e := range i.Element.Child("OPERATIONS").All("CLIENT-SERVER-OPERATION") {
		op := &Operation{Element: e, ShortName: e.ShortName()}
		for _, a := range e.Child("ARGUMENTS").All("ARGUMENT-DATA-PROTOTYPE") {
			op.Arguments = append(op.Arguments, i.db.dataElement(a))
		}
		for _, ref := range e.Child("POSSIBLE-ERROR-REFS").All("POSSIBLE-ERROR-REF") {
			op.PossibleErrors = append(op.PossibleErrors, last(ref))
		}
		out = append(out, op)
	}
	return out
}

// Errors returns the errors a client-server interface knows, by their
// SHORT-NAMEs with their codes.
func (i *Interface) Errors() map[string]int {
	list := i.Element.Child("POSSIBLE-ERRORS").All("APPLICATION-ERROR")
	if len(list) == 0 {
		return nil
	}
	out := make(map[string]int, len(list))
	for _, e := range list {
		out[e.ShortName()], _ = integer(e.Child("ERROR-CODE"))
	}
	return out
}

// Users returns the ports that have the interface, each with the
// component it belongs to: who offers and who needs it.
func (i *Interface) Users() []*PortUse {
	var out []*PortUse
	for _, ref := range i.db.refs[i.db.paths[i.Element]] {
		port := ref.parent
		if port == nil || !strings.HasSuffix(port.Name, "-PORT-PROTOTYPE") {
			continue
		}
		c := i.db.component(owner(port, i.db.componentKinds()...))
		if c == nil {
			continue
		}
		for _, p := range c.Ports() {
			if p.Element == port {
				out = append(out, &PortUse{Component: c, Port: p})
			}
		}
	}
	return out
}

// PortUse is a port with the component it belongs to.
type PortUse struct {
	Component *Component
	Port      *Port
}

// componentKinds returns the names of the elements that are software
// component types.
func (db *Database) componentKinds() []string {
	var out []string
	for kind := range db.byKind {
		if strings.HasSuffix(kind, "-SW-COMPONENT-TYPE") {
			out = append(out, kind)
		}
	}
	return out
}
