[![Codacy Badge](https://app.codacy.com/project/badge/Grade/ade7db16ea974b32af514a16a5135ec4)](https://app.codacy.com/gh/asap2Go/arxmlReader/dashboard?utm_source=gh&utm_medium=referral&utm_content=&utm_campaign=Badge_grade)
[![Codacy Badge](https://app.codacy.com/project/badge/Coverage/ade7db16ea974b32af514a16a5135ec4)](https://app.codacy.com/gh/asap2Go/arxmlReader/dashboard?utm_source=gh&utm_medium=referral&utm_content=&utm_campaign=Badge_coverage)
[![Build and Test](https://github.com/asap2Go/arxmlReader/actions/workflows/test.yml/badge.svg)](https://github.com/asap2Go/arxmlReader/actions/workflows/test.yml)
[![CodeQL](https://github.com/asap2Go/arxmlReader/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/asap2Go/arxmlReader/actions/workflows/github-code-scanning/codeql)
[![Go Reference](https://pkg.go.dev/badge/github.com/asap2Go/arxmlReader.svg)](https://pkg.go.dev/github.com/asap2Go/arxmlReader)

# arxmlReader

A Go library that reads descriptions of AUTOSAR in the ARXML format (classic platform, release 4):
single files and sets of files that belong together. It depends on the standard library only
and needs Go 1.21 or newer.

It is a sibling of [odxReader](https://github.com/asap2Go/odxReader) and
[calibrationReader](https://github.com/asap2Go/calibrationReader) and built the same way: the files
are kept as trees of elements, and typed views lie on top of them.

## Contents
- [What it does](#what-it-does)
- [Installation](#installation)
- [Example](#example)
- [How the data is resolved](#how-the-data-is-resolved)
- [The views](#the-views)
- [Speed](#speed)
- [Scope](#scope)
- [Tests](#tests)
- [Repository layout](#repository-layout)

## What it does
- **Read** ARXML files, one or many, also all files of a folder. Every file is kept as a tree of
  elements, so everything a file says can be read.
- **Find** every element with a `SHORT-NAME` by its path, and all elements of a kind.
- **Resolve references**: follow a reference to its target, in the same or in another file, and
  find the references that name an element. Paths that start at a package (`REFERENCE-BASE`) are
  resolved too.
- **Put together** packages and elements that are split over files.
- **Communication**: clusters, channels, frame triggerings with their identifiers, frames, PDUs
  and signals; the values of signals are taken out of a message and written into one.
- **Data types and conversions**: `COMPU-METHOD` in all its categories and both directions,
  units, base types, limits, the data types of the application and of the implementation.
- **Software components**: component types with their ports and interfaces, compositions with
  their connectors, runnables and events.
- **Diagnostic extract**: trouble codes, data identifiers, routines, sessions, security levels
  and the services that use them.
- **Warnings** for what is wrong with the data without keeping it from being read.

## Installation
```
go get github.com/asap2Go/arxmlReader
```

## Example
```go
db, err := arxmlReader.ReadFiles("testdata") // a folder, or the names of files
if err != nil {
	return err
}
for _, cluster := range db.Clusters() {
	for _, channel := range cluster.Channels() {
		for _, triggering := range channel.FrameTriggerings() {
			id, _ := triggering.Identifier()
			fmt.Printf("%s 0x%X %s from %v\n", cluster.ShortName, id, triggering.Frame().ShortName, triggering.Senders())
		}
	}
}
// Powertrain 0x123 EngineFrame from [Engine]
// ...

frame := db.Frames()[0]
message := []byte{0x10, 0x27, 0x8C, 0xE5, 0xFF, 0xFD, 0x85, 0x09}
for _, part := range frame.PDUs() {
	for _, signal := range part.PDU.Signals() {
		value, _ := signal.Decode(part.Bytes(message))
		fmt.Println(signal.Signal.ShortName, "=", value)
	}
}
// EngineSpeed = 2500 1/min
// CoolantTemp = 30 °C
// State = running
// Torque = -1.5 Nm
// ...

// everything else is reached by its path or by its kind
speed := db.Find("/Demo/Signals/EngineSpeed")
system := db.Target(speed.Child("SYSTEM-SIGNAL-REF"))
all := db.Elements("I-SIGNAL")
```
The examples run as part of `go test` (`example_test.go`) with the files in `testdata`.

## How the data is resolved
A `Database` keeps every file as a tree of elements (`File.Root`, `Element`). On top of the trees
it resolves what connects the data:
- **Paths.** Every element with a `SHORT-NAME` has a path: the names of the elements above it
  and its own, each after a slash (`/Demo/Signals/EngineSpeed`). `Database.Find` returns the
  element of a path, `Database.Path` the path of an element, `Database.Elements` all elements of
  a kind (the name of the element, for example `I-SIGNAL`).
- **References.** An element with the attribute `DEST` names another element by its path.
  `Database.Target` follows it; `Database.Referrers` returns the references that name an
  element, which is how "where is this used" is answered. A path that does not begin with a
  slash starts at the package a `REFERENCE-BASE` names: the one with the label of the attribute
  `BASE`, or the default one of the packages above the reference.
- **Split elements.** A package may be in several files, and so may other elements, for example
  a component whose behavior is in a file of its own. `Database.FindAll` returns all parts. The
  views read the lists of all parts where that is usual: the ports, behaviors, runnables,
  events, components and connectors of a component type.
- **Variants.** Where the files keep content inside `X-VARIANTS / X-CONDITIONAL`, the views read
  the first variant.

`Database.Warnings` lists what is wrong with the data without keeping it from being read:
references that lead nowhere, and paths that elements of different kinds share.

The library prints nothing and logs nothing by default. `SetLogger` takes a logger of `log/slog`:
```go
handler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})
arxmlReader.SetLogger(slog.New(handler)) // at any time; nil switches it off
```
It gets the warnings at warn level when they are found, files that cannot be read at error level
(they are the error of `ReadFiles` as well) and what was read at debug level.

## The views
- **Communication** (`comm.go`). `Clusters` → `Channels` → `FrameTriggerings` (identifier,
  extended or not, CAN FD, sending and receiving control units) → `Frame` → `PDUs` → `Signals`.
  A `SignalMapping` reads its signal from the bytes of a PDU (`Decode`: the bits, the internal
  value by the base type, the physical value by the `COMPU-METHOD`, the unit) and writes it
  (`Encode`, `EncodeText`, `SetRaw`). Bit 0 of a PDU is the bit of its first byte that counts
  least; the start position of a little-endian signal is its bit that counts least, the one of
  a big-endian signal its bit that counts most. Multiplexed PDUs give their parts and their
  selector field.
- **Data types and conversions** (`compu.go`, `types.go`). `CompuMethod.ToPhysical`,
  `ToInternal`, `TextToInternal`, `Texts`. Lines are solved for the way back; a curve
  (`RAT_FUNC`) has one only if the file gives both directions. `DataType.Props` says how a value
  is stored and converted: base type, conversion, unit, limits; what an implementation data
  type that is named adds is filled in, and an application data type gets the base type of the
  implementation data type it is mapped to.
- **Software components** (`swc.go`). `Components` with `Ports` (and the `Interface` of each),
  `Runnables`, `Events`; for a composition `Prototypes` and `Connectors`. `Interface` gives data
  elements, operations with their arguments, and `Users`: the ports that have it.
- **Diagnostic extract** (`dext.go`). `DTCs` (with the events mapped to them), `DIDs` with their
  data elements, `Routines`, `DiagSessions`, `SecurityLevels`, and `DiagServices`: every use of
  a service of UDS with its service identifier, what it reads or runs, and in which sessions
  and at which security levels it is allowed.

## Speed
Files are read by a reader of their own for the plain shape nearly all XML of this kind has
(`fastxml.go`). Whatever it does not know for certain it hands to the decoder of the standard
library, which reads the file instead and words the errors; tests and a fuzz target hold the two
to the same result. Several files are read at the same time, as many as Go has threads for
(`GOMAXPROCS`).

Measured with `go test -bench . -benchtime=1s` on two cores of a cloud machine, the median of
three runs in turns with the first version:

| | first version | now |
|---|---|---|
| read a file of 18 MB (400 copies of the buses of the test data) | 574 ms, 32 MB/s | 104 ms, 174 MB/s |
| decode the seven signals of a message | 5.5 µs, 23 allocations | 1.3 µs, 4 allocations |
| ask all views for everything in the test files | 315 µs | 275 µs |

The benchmarks are in `bench_test.go`; the numbers of another machine differ.

## Scope
- **Checked against the schema, not yet against files of a project.** The four test files are
  valid against the schema of release R22-11 (`AUTOSAR_00051.xsd`), and against those of 4.2.2
  and 4.3.1 but for the two kinds of element these do not have yet. Every child a view asks an
  element for was held against the three schemas while the tests ran; what was not in them is
  corrected. No file of a real project has been read yet, so forms that the schema allows and
  the test files do not use may still be missing.
- The part below the views (trees, paths, references) depends on no name of the schema but
  `SHORT-NAME`, `DEST`, `AR-PACKAGE` and `REFERENCE-BASE`.
- A diagnostic service of the manufacturer is an element that names its class
  (`DIAGNOSTIC-CUSTOM-SERVICE-INSTANCE`); 4.2.2 and 4.3.1 have the class alone, which is then
  listed as the service.
- Of several variants the first is read; variation points are not evaluated.
- Numbers are floats: a value of more than 53 bits loses its last bits in a conversion (the bits
  of a signal are exact up to 64, see `SignalMapping.Raw`).
- Not done: Ethernet and SOME/IP in detail, the timing of LIN and FlexRay beyond identifier and
  slot, end-to-end protection, the mapping of signals to ports of components, the adaptive
  platform. These elements are read and can be walked.

## Tests
- The tests read the files of a made-up control unit (`testdata`) and constructed cases
  (`arxml_test.go`).
- The schema of AUTOSAR is not part of the repository. With a copy of it the test files are
  checked like this: `xmllint --noout --schema AUTOSAR_00051.xsd testdata/*.arxml`.
- `ARXML_FILES` reads further files and folders and reports what they hold:
  `ARXML_FILES="a.arxml;folder" go test -run TestExternalFiles -v`.
- The fast reader is held against the decoder of the standard library with the test files and a
  list of shapes it reads or hands over (`fastxml_test.go`).
- The tests reach 99.9 % of the statements (`go test -cover`).
- Files are read in goroutines of their own. A panic there could not be caught by the program
  that uses the library, so it is returned as the error of that file.
- On GitHub every pushed commit is built, vetted and tested with the race detector on Linux and
  Windows, and the licences of what the module is built from are checked (`test.yml`). For
  `main` the coverage of the tests is measured and shown in the summary of the run
  (`codacy-coverage.yml`), and the code is scanned by DevSkim and Codacy, next to the CodeQL scan
  that GitHub runs by itself (its default setup; a CodeQL workflow of the repository cannot be
  used next to it). The two Codacy workflows send their results only where the repository has the
  secret `CODACY_PROJECT_TOKEN`.
- Fuzzing, one target at a time: `go test -run '^$' -fuzz='^FuzzRead$' -fuzztime=10m`. `tools/fuzz.sh` and
  `tools/fuzz.ps1` run all targets one after the other, each for one minute or for the time given
  (`tools/fuzz.sh 10s`). With `-keep` (`-Keep`) the inputs a run collects are written to
  `testdata/fuzz` of the packages instead of the build cache of Go, to be committed now and then. No input
  may end the program, and what is read has to hold together:
  - `FuzzRead`: any text as an ARXML file; what is read is asked for all its views, and read a
    second time it gives the same warnings.
  - `FuzzFastReader`: any text gives the same tree and the same refusal with the fast reader as
    with the decoder of the standard library.
  - `FuzzSignal`: the bits of a signal of any length at any place of a message, in either byte
    order: refused without a change to the message, or read again, with no bit beside the
    signal changed. (It found that a signal which did not fit was written as far as the message
    went before it was refused; the input is kept in `testdata/fuzz`.)
  - `FuzzCompuMethod`: any conversion with any value, in both directions.
  - `FuzzNumber`: any text where a file has a number.

## Repository layout
```
doc.go         the package and which file holds what
element.go     the tree of elements, and reading a file with the decoder of the standard library
fastxml.go     the reader for the plain shape of XML that nearly every file has
database.go    reading files, paths, references
number.go      the numbers and limits of the files
compu.go       COMPU-METHOD
types.go       units, base types, limits, data types
comm.go        clusters, frames, PDUs, signals and their values
swc.go         software components, ports, interfaces
dext.go        the diagnostic extract
testdata/      the files of a made-up control unit, written for the tests
```

## Disclaimer
This library is not affiliated with AUTOSAR. AUTOSAR is a registered trademark of the AUTOSAR
development partnership.
