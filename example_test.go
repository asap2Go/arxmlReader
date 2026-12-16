package arxmlReader_test

import (
	"fmt"

	"github.com/asap2Go/arxmlReader/v2"
)

// The buses of a made-up control unit: what is sent under which
// identifier, and the values of the signals in a message.
func ExampleReadFiles() {
	db, err := arxmlReader.ReadFiles("testdata")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, cluster := range db.Clusters() {
		for _, channel := range cluster.Channels() {
			for _, triggering := range channel.FrameTriggerings() {
				if id, ok := triggering.Identifier(); ok {
					var senders []string
					for _, ecu := range triggering.Senders() {
						senders = append(senders, ecu.ShortName)
					}
					fmt.Printf("%s 0x%X %s from %v\n", cluster.ShortName, id, triggering.Frame().ShortName, senders)
				}
			}
		}
	}

	frame := db.Frames()[0]
	message := []byte{0x10, 0x27, 0x8C, 0xE5, 0xFF, 0xFD, 0x85, 0x09}
	for _, part := range frame.PDUs() {
		for _, signal := range part.PDU.Signals() {
			if value, err := signal.Decode(part.Bytes(message)); err == nil {
				fmt.Println(signal.Signal.ShortName, "=", value)
			}
		}
	}

	// everything else is reached by its path or by its kind
	speed := db.Find("/Demo/Signals/EngineSpeed")
	fmt.Println(speed.Name, speed.Value("LENGTH"), db.Path(db.Target(speed.Child("SYSTEM-SIGNAL-REF"))))
	fmt.Println(len(db.Elements("I-SIGNAL")), "signals,", len(db.Warnings()), "warnings, the first:")
	fmt.Println(db.Warnings()[0])
	// Output:
	// Powertrain 0x123 EngineFrame from [Engine]
	// Powertrain 0x18FF1234 AuxFrame from [Engine]
	// Powertrain 0x200 MuxFrame from [Engine]
	// Powertrain 0x7E0 DiagFrame from [Gateway]
	// Chassis 0x7 ChassisFrame from []
	// Body 0x21 DoorFrame from []
	// EngineSpeed = 2500 1/min
	// CoolantTemp = 30 °C
	// State = running
	// Gear = reverse
	// Torque = -1.5 Nm
	// Flags = lamp, hot, limp home
	// Counter = 9
	// I-SIGNAL 16 /Demo/Signals/EngineSpeed_Sys
	// 18 signals, 3 warnings, the first:
	// Demo_Components.arxml: /Demo/Components/Engine/ghost: the TYPE-TREF names /Demo/Components/Missing, which is in none of the files
}

// The software components and the diagnostic extract of the same
// control unit.
func ExampleDatabase_Components() {
	db, err := arxmlReader.ReadFiles("testdata")
	if err != nil {
		fmt.Println(err)
		return
	}
	engine := db.Component("/Demo/Components/Engine")
	for _, connector := range engine.Connectors() {
		if connector.Kind == arxmlReader.ConnectorAssembly {
			fmt.Printf("%s.%s -> %s.%s\n", connector.ProviderComponent.ShortName, connector.ProviderPort.ShortName, connector.RequesterComponent.ShortName, connector.RequesterPort.ShortName)
		}
	}
	for _, port := range db.Component("/Demo/Components/TempSensor").Ports() {
		for _, data := range port.Interface.DataElements() {
			props := data.Type.Props()
			fmt.Println(port.ShortName, port.Direction, data.ShortName, data.Type.ShortName, props.BaseType.ShortName, props.CompuMethod.ShortName, props.Unit.DisplayName)
		}
	}
	for _, service := range db.DiagServices() {
		if did := service.DID(); did != nil {
			id, _ := did.ID()
			fmt.Printf("0x%02X %s 0x%04X %d bytes\n", service.SID, service.ShortName, id, did.Length())
		}
	}
	for _, dtc := range db.DTCs() {
		if code, ok := dtc.TroubleCode(); ok {
			var events []string
			for _, event := range dtc.Events() {
				events = append(events, event.ShortName)
			}
			fmt.Printf("%s 0x%06X %v\n", dtc.ShortName, code, events)
		}
	}
	// Output:
	// sensor.Out -> control.Coolant
	// Out P Value Temperature uint8 CM_Temp °C
	// 0x22 Read_VIN 0xF190 17 bytes
	// 0x22 Read_Temperatures 0x1001 4 bytes
	// 0x2E Write_VIN 0xF190 17 bytes
	// SPN110 0x00006E []
	// P0562 0x000562 []
	// P0115 0x011500 [CoolantSensorShort CoolantSensorOpen]
	// U0100 0xC10000 [BusOff]
}
