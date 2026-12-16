package arxmlReader

import (
	"strings"
	"time"
)

// ComponentKind is the kind of a software component type: the name of
// its element without -SW-COMPONENT-TYPE.
type ComponentKind string

// The kinds of software component type of the classic platform.
const (
	ComponentApplication         ComponentKind = "APPLICATION"
	ComponentComposition         ComponentKind = "COMPOSITION"
	ComponentSensorActuator      ComponentKind = "SENSOR-ACTUATOR"
	ComponentService             ComponentKind = "SERVICE"
	ComponentComplexDeviceDriver ComponentKind = "COMPLEX-DEVICE-DRIVER"
	ComponentECUAbstraction      ComponentKind = "ECU-ABSTRACTION"
	ComponentNVBlock             ComponentKind = "NV-BLOCK"
	ComponentParameter           ComponentKind = "PARAMETER"
	ComponentServiceProxy        ComponentKind = "SERVICE-PROXY"
)

// Component is a software component type: an application component, a
// composition of components, a service, a driver and the other kinds.
type Component struct {
	View
	// Kind is the name of the element without -SW-COMPONENT-TYPE.
	Kind ComponentKind
}

// PortDirection says whether a port provides its interface, requires it
// or does both.
type PortDirection string

// The directions of a port, by the element of the port:
// P-PORT-PROTOTYPE, R-PORT-PROTOTYPE and PR-PORT-PROTOTYPE.
const (
	PortProvided         PortDirection = "P"
	PortRequired         PortDirection = "R"
	PortProvidedRequired PortDirection = "PR"
)

// Port is a port of a component: where it offers or needs an
// interface.
type Port struct {
	View
	// Direction is P for a port that provides, R for one that requires,
	// PR for one that does both.
	Direction PortDirection
	// Interface is the interface of the port, nil if it is in none of the
	// files.
	Interface *Interface
}

// InterfaceKind is the kind of a port interface: the name of its element
// without -INTERFACE.
type InterfaceKind string

// The kinds of port interface of the classic platform. An interface of
// another kind has the name of its element without -INTERFACE all the
// same.
const (
	InterfaceSenderReceiver InterfaceKind = "SENDER-RECEIVER"
	InterfaceClientServer   InterfaceKind = "CLIENT-SERVER"
	InterfaceModeSwitch     InterfaceKind = "MODE-SWITCH"
	InterfaceParameter      InterfaceKind = "PARAMETER"
	InterfaceNVData         InterfaceKind = "NV-DATA"
	InterfaceTrigger        InterfaceKind = "TRIGGER"
)

// Interface is a port interface.
type Interface struct {
	View
	// Kind is the name of the element without -INTERFACE.
	Kind InterfaceKind
	// IsService says that the interface is one of a service of the basic
	// software (IS-SERVICE).
	IsService bool
}

// ArgumentDirection is the DIRECTION of an argument of an operation.
type ArgumentDirection string

// The directions of an argument.
const (
	ArgumentIn    ArgumentDirection = "IN"
	ArgumentOut   ArgumentDirection = "OUT"
	ArgumentInOut ArgumentDirection = "INOUT"
)

// DataElement is a piece of data of an interface: a data element of a
// sender-receiver interface, a parameter, a piece of non-volatile
// data, or the argument of an operation.
type DataElement struct {
	View
	// Type is the data type, nil if it is in none of the files.
	Type *DataType
	// Direction is the direction of the argument of an operation, ""
	// otherwise.
	Direction ArgumentDirection
}

// Operation is an operation of a client-server interface.
type Operation struct {
	View
	Arguments []*DataElement
	// PossibleErrors are the errors the operation may answer with, in the
	// order of the file; one that is in none of the files is left out.
	PossibleErrors []*ApplicationError
}

// ApplicationError is an APPLICATION-ERROR: an error that the operations
// of a client-server interface may answer with.
type ApplicationError struct {
	View
}

// Code returns the number of the error (ERROR-CODE); ok is false if the
// file gives none.
func (a *ApplicationError) Code() (int, bool) { return integer(a.Element.Child("ERROR-CODE")) }

// Runnable is a RUNNABLE-ENTITY: a function of a component that the
// run-time environment calls.
type Runnable struct {
	View
	// Symbol is the name of the function in the code.
	Symbol string
	// MinStartInterval is the least time between two starts, 0 if the
	// file gives none.
	MinStartInterval time.Duration
	// Concurrent says that the function may run several times at once.
	Concurrent bool
}

// Event is an event of a component: what makes a runnable start.
type Event struct {
	View
	// Kind is the name of the element: TIMING-EVENT, INIT-EVENT,
	// DATA-RECEIVED-EVENT, OPERATION-INVOKED-EVENT and others.
	Kind string
	// Runnable is the runnable the event starts, nil if it is in none of
	// the files.
	Runnable *Runnable
	// Period is the time between two starts by a TIMING-EVENT, 0 for
	// other events.
	Period time.Duration
}

// Prototype is a component inside a composition.
type Prototype struct {
	View
	// Type is the type of the component, nil if it is in none of the
	// files.
	Type *Component
}

// ConnectorKind is the kind of a connector: the name of its element
// without -SW-CONNECTOR.
type ConnectorKind string

// The kinds of connector.
const (
	ConnectorAssembly    ConnectorKind = "ASSEMBLY"
	ConnectorDelegation  ConnectorKind = "DELEGATION"
	ConnectorPassThrough ConnectorKind = "PASS-THROUGH"
)

// Connector connects two ports inside a composition. A port or a
// component that is in none of the files is nil.
type Connector struct {
	View
	// Kind is ASSEMBLY for a connection between two components of the
	// composition, DELEGATION for one between a component and a port of
	// the composition itself, PASS-THROUGH for one between two ports of
	// the composition.
	Kind ConnectorKind
	// An assembly: the component that provides with its port, and the
	// one that requires with its port. The components are the prototypes
	// inside the composition, the ports are those of their types.
	ProviderComponent  *Prototype
	ProviderPort       *Port
	RequesterComponent *Prototype
	RequesterPort      *Port
	// A delegation: the port inside is ProviderPort of ProviderComponent
	// or RequesterPort of RequesterComponent, and OuterPort is the port of
	// the composition. A pass-through: ProviderPort and RequesterPort are
	// ports of the composition, and there are no components.
	OuterPort *Port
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
	for _, e := range db.parts(path) {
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
	return &Component{View: db.view(e), Kind: ComponentKind(strings.TrimSuffix(e.Name, "-SW-COMPONENT-TYPE"))}
}

// Ports returns the ports of the component.
func (c *Component) Ports() []*Port {
	var out []*Port
	for _, e := range c.db.merged(c.Element, "PORTS") {
		if p := c.db.port(e); p != nil {
			out = append(out, p)
		}
	}
	return out
}

// port returns a view of a port prototype, nil for another element.
func (db *Database) port(e *Element) *Port {
	if e == nil {
		return nil
	}
	p := &Port{View: db.view(e)}
	var ref *Element
	switch e.Name {
	case "P-PORT-PROTOTYPE":
		p.Direction, ref = PortProvided, e.Child("PROVIDED-INTERFACE-TREF")
	case "R-PORT-PROTOTYPE":
		p.Direction, ref = PortRequired, e.Child("REQUIRED-INTERFACE-TREF")
	case "PR-PORT-PROTOTYPE":
		p.Direction, ref = PortProvidedRequired, e.Child("PROVIDED-REQUIRED-INTERFACE-TREF")
	default:
		return nil
	}
	p.Interface = db.portInterface(db.Target(ref))
	return p
}

// behaviors returns the internal behaviors of the component, of all
// its parts.
func (c *Component) behaviors() []*Element {
	var out []*Element
	for _, e := range c.db.merged(c.Element, "INTERNAL-BEHAVIORS") {
		// a behavior that is split is taken once; its lists are merged
		if e.Name == "SWC-INTERNAL-BEHAVIOR" && c.db.firstPart(e) == e {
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
			if r := c.db.runnable(e); r != nil {
				out = append(out, r)
			}
		}
	}
	return out
}

func (db *Database) runnable(e *Element) *Runnable {
	if e == nil || e.Name != "RUNNABLE-ENTITY" {
		return nil
	}
	r := &Runnable{View: db.view(e), Symbol: e.Value("SYMBOL"), Concurrent: isTrue(e.Value("CAN-BE-INVOKED-CONCURRENTLY"))}
	r.MinStartInterval, _ = duration(e.Child("MINIMUM-START-INTERVAL"))
	return r
}

// Events returns the events of the component.
func (c *Component) Events() []*Event {
	var out []*Event
	for _, b := range c.behaviors() {
		for _, e := range c.db.merged(b, "EVENTS") {
			ev := &Event{View: c.db.view(e), Kind: e.Name, Runnable: c.db.runnable(c.db.Target(e.Child("START-ON-EVENT-REF")))}
			ev.Period, _ = duration(e.Child("PERIOD"))
			out = append(out, ev)
		}
	}
	return out
}

// Prototypes returns the components inside a composition.
func (c *Component) Prototypes() []*Prototype {
	var out []*Prototype
	for _, e := range c.db.merged(c.Element, "COMPONENTS") {
		out = append(out, c.db.prototype(e))
	}
	return out
}

func (db *Database) prototype(e *Element) *Prototype {
	if e == nil {
		return nil
	}
	return &Prototype{View: db.view(e), Type: db.component(db.Target(e.Child("TYPE-TREF")))}
}

// Connectors returns the connections inside a composition.
func (c *Component) Connectors() []*Connector {
	var out []*Connector
	db := c.db
	for _, e := range db.merged(c.Element, "CONNECTORS") {
		k := &Connector{View: db.view(e), Kind: ConnectorKind(strings.TrimSuffix(e.Name, "-SW-CONNECTOR"))}
		provider, requester := e.Child("PROVIDER-IREF"), e.Child("REQUESTER-IREF")
		if inner := e.Child("INNER-PORT-IREF"); inner != nil {
			provider, requester = inner.Child("P-PORT-IN-COMPOSITION-INSTANCE-REF"), inner.Child("R-PORT-IN-COMPOSITION-INSTANCE-REF")
			k.OuterPort = db.port(db.Target(e.Child("OUTER-PORT-REF")))
		}
		k.ProviderComponent, k.ProviderPort = db.prototype(db.Target(provider.Child("CONTEXT-COMPONENT-REF"))), db.port(db.Target(provider.Child("TARGET-P-PORT-REF")))
		k.RequesterComponent, k.RequesterPort = db.prototype(db.Target(requester.Child("CONTEXT-COMPONENT-REF"))), db.port(db.Target(requester.Child("TARGET-R-PORT-REF")))
		if e.Name == "PASS-THROUGH-SW-CONNECTOR" {
			k.ProviderPort, k.RequesterPort = db.port(db.Target(e.Child("PROVIDED-OUTER-PORT-REF"))), db.port(db.Target(e.Child("REQUIRED-OUTER-PORT-REF")))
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
	for _, e := range db.parts(path) {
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
	return &Interface{View: db.view(e), Kind: InterfaceKind(strings.TrimSuffix(e.Name, "-INTERFACE")), IsService: isTrue(e.Value("IS-SERVICE"))}
}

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
	return &DataElement{View: db.view(e), Type: db.dataType(db.Target(e.Child("TYPE-TREF"))), Direction: ArgumentDirection(e.Value("DIRECTION"))}
}

// Operations returns the operations of a client-server interface.
func (i *Interface) Operations() []*Operation {
	var out []*Operation
	for _, e := range i.Element.Child("OPERATIONS").All("CLIENT-SERVER-OPERATION") {
		op := &Operation{View: i.db.view(e)}
		for _, a := range e.Child("ARGUMENTS").All("ARGUMENT-DATA-PROTOTYPE") {
			op.Arguments = append(op.Arguments, i.db.dataElement(a))
		}
		for _, ref := range e.Child("POSSIBLE-ERROR-REFS").All("POSSIBLE-ERROR-REF") {
			if a := i.db.applicationError(i.db.Target(ref)); a != nil {
				op.PossibleErrors = append(op.PossibleErrors, a)
			}
		}
		out = append(out, op)
	}
	return out
}

// Errors returns the errors a client-server interface knows, in the
// order of the file.
func (i *Interface) Errors() []*ApplicationError {
	var out []*ApplicationError
	for _, e := range i.Element.Child("POSSIBLE-ERRORS").All("APPLICATION-ERROR") {
		out = append(out, i.db.applicationError(e))
	}
	return out
}

func (db *Database) applicationError(e *Element) *ApplicationError {
	if e == nil || e.Name != "APPLICATION-ERROR" {
		return nil
	}
	return &ApplicationError{View: db.view(e)}
}

// Users returns the ports that have the interface, each with the
// component it belongs to: who offers and who needs it.
func (i *Interface) Users() []*PortUse {
	var out []*PortUse
	for _, ref := range i.db.usersOf(i.db.paths[i.Element]) {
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
	_ [0]func() // handed out as a pointer: not compared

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
