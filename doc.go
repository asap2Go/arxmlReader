// Package arxmlReader reads descriptions of AUTOSAR in the ARXML format
// (AUTOSAR classic platform, release 4): single files and sets of files
// that belong together.
//
// A Database holds the files as trees of elements, so nothing a file
// says is lost, and resolves what connects them: every element with a
// SHORT-NAME is found by its path (Database.Find), every reference is
// followed (Database.Target) and found from its target
// (Database.Referrers), and packages and elements that are split over
// files are put together.
//
// On top of the trees there are views for four fields:
//
//   - communication: clusters, channels, frames, PDUs and signals, with
//     the values of signals taken out of a message and written into one
//     (comm.go)
//   - data types and conversions: COMPU-METHOD, units, base types,
//     limits, the data types of the application and of the
//     implementation (compu.go, types.go)
//   - software components: component types, ports, interfaces,
//     compositions, runnables and events (swc.go)
//   - the diagnostic extract: trouble codes, data identifiers, routines,
//     sessions and the services that use them (dext.go)
//
// Every view embeds View: the element it shows, its SHORT-NAME and its
// path. Views are made when they are asked for and belong to the
// caller. Everything else is reached through the trees:
// Database.Elements returns all elements of a kind.
//
// The package depends on the standard library only. It logs nothing
// unless SetLogger gives it a logger of log/slog; what is wrong with the
// data without keeping it from being read is in Database.Warnings. A
// Database is not changed after it was read and may be used from several
// goroutines.
//
// From version 2 on the module follows semantic versioning: a change
// that breaks a program comes only in a new major version, under a
// module path of its own.
//
//   - element.go   the tree of elements and the XML reader of the standard library
//   - fastxml.go   the fast XML reader for the plain shape of nearly every file
//   - database.go  reading files, paths, references
//   - number.go    the numbers and limits of the files
package arxmlReader
