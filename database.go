package arxmlReader

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Database is a set of ARXML files that belong together, for example
// the files of one ECU or of a whole vehicle. What a file says of an
// element of another file is resolved within it.
type Database struct {
	// Files are the files in the order they were given; the files of a
	// folder come in the order of their names.
	Files []*File

	byPath   map[string][]*Element // the elements with a SHORT-NAME by their path
	paths    map[*Element]string   // and the path of each of them
	byKind   map[string][]*Element // the same elements by the name of the element
	refs     map[string][]*Element // the references by the path they name
	relative []*Element            // references whose path starts at a package, until they are resolved
	fileOf   map[*Element]*File    // by the root of a file
	warnings []string
	// what the views made ready, by the element they made it of
	ready sync.Map
}

// File is one ARXML file.
type File struct {
	// Name is the name of the file without its folder.
	Name string
	// Root is the element AUTOSAR.
	Root *Element
	// Schema is the schema the file names for itself, for example
	// AUTOSAR_4-2-2.xsd or AUTOSAR_00046.xsd; "" if it names none.
	Schema string
}

// Document is a file that is not on a disk: its name and its bytes.
type Document struct {
	Name string
	Data []byte
}

// maxWarnings is the number of warnings a database keeps.
const maxWarnings = 200

// ReadFile reads one ARXML file.
func ReadFile(name string) (*Database, error) { return ReadFiles(name) }

// ReadFiles reads ARXML files that belong together into one database.
// A name may be a folder; then all files in it and in the folders
// below it whose names end in .arxml are read.
func ReadFiles(names ...string) (*Database, error) {
	var docs []Document
	for _, name := range names {
		info, err := os.Stat(name)
		if err != nil {
			return nil, err
		}
		list := []string{name}
		if info.IsDir() {
			list = nil
			err := filepath.WalkDir(name, func(path string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(path), ".arxml") {
					list = append(list, path)
				}
				return err
			})
			if err != nil {
				return nil, err
			}
			sort.Strings(list)
		}
		for _, path := range list {
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			docs = append(docs, Document{Name: filepath.Base(path), Data: data})
		}
	}
	return ReadDocuments(docs...)
}

// ReadDocuments reads ARXML files that are in memory into one database.
func ReadDocuments(docs ...Document) (*Database, error) {
	if len(docs) == 0 {
		return nil, errors.New("no file given")
	}
	db := &Database{byPath: map[string][]*Element{}, paths: map[*Element]string{}, byKind: map[string][]*Element{}, refs: map[string][]*Element{}, fileOf: map[*Element]*File{}}
	roots := make([]*Element, len(docs))
	errs := make([]error, len(docs))
	var wg sync.WaitGroup
	for i := range docs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			roots[i], errs[i] = parseElements(docs[i].Data)
		}(i)
	}
	wg.Wait()
	for i, root := range roots {
		if errs[i] != nil {
			return nil, fmt.Errorf("%s: %w", docs[i].Name, errs[i])
		}
		if root.Name != "AUTOSAR" {
			return nil, fmt.Errorf("%s: the root element is %s, not AUTOSAR", docs[i].Name, root.Name)
		}
		f := &File{Name: docs[i].Name, Root: root}
		// xsi:schemaLocation names the namespace and the schema
		if location := strings.Fields(root.Attr("xsi:schemaLocation")); len(location) > 0 {
			f.Schema = location[len(location)-1]
		}
		db.Files = append(db.Files, f)
		db.fileOf[root] = f
		db.index(root, "")
	}
	db.check()
	return db, nil
}

// IsRef reports whether an element is a reference: it names another
// element by its path and says of which kind that element is (DEST).
func IsRef(e *Element) bool {
	if e == nil {
		return false
	}
	for i := range e.Attrs {
		if e.Attrs[i].Name == "DEST" {
			return true
		}
	}
	return false
}

// index notes the elements with a SHORT-NAME below an element, and the
// references. path is the path of the nearest element above that has a
// SHORT-NAME.
func (db *Database) index(e *Element, path string) {
	if name := e.ShortName(); name != "" {
		path += "/" + name
		// an element that is split over files is listed once, as its
		// first part
		first := true
		for _, other := range db.byPath[path] {
			first = first && other.Name != e.Name
		}
		if first {
			db.byKind[e.Name] = append(db.byKind[e.Name], e)
		}
		db.byPath[path] = append(db.byPath[path], e)
		db.paths[e] = path
	}
	if e.Text != "" && IsRef(e) {
		// a path that starts at a package waits until all packages are known
		if strings.HasPrefix(e.Text, "/") {
			db.refs[e.Text] = append(db.refs[e.Text], e)
		} else {
			db.relative = append(db.relative, e)
		}
	}
	for _, c := range e.Children {
		db.index(c, path)
	}
}

// warn notes what is wrong with the data without keeping it from being
// read.
func (db *Database) warn(format string, args ...interface{}) {
	if len(db.warnings) < maxWarnings {
		db.warnings = append(db.warnings, fmt.Sprintf(format, args...))
	}
}

// check looks for what is wrong with the data: paths that two elements
// of different kinds have, and references that lead nowhere.
func (db *Database) check() {
	for _, ref := range db.relative {
		if path, ok := db.absolute(ref); ok {
			db.refs[path] = append(db.refs[path], ref)
		} else {
			db.warn("%s: the %s names %s, and no package above it says where such a path starts (REFERENCE-BASE)", db.where(ref), ref.Name, ref.Text)
		}
	}
	db.relative = nil
	paths := make([]string, 0, len(db.byPath))
	for path, list := range db.byPath {
		for _, e := range list[1:] {
			// a package and many other elements may be split over files; two
			// elements of different kinds under one path are something else
			if e.Name != list[0].Name {
				paths = append(paths, path)
				break
			}
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		list := db.byPath[path]
		db.warn("%s is the path of a %s and of a %s", path, list[0].Name, list[1].Name)
	}
	dead := make([]string, 0)
	for path := range db.refs {
		if len(db.byPath[path]) == 0 {
			dead = append(dead, path)
		}
	}
	sort.Strings(dead)
	for _, path := range dead {
		ref := db.refs[path][0]
		db.warn("%s: the %s names %s, which is in none of the files", db.where(ref), ref.Name, path)
	}
}

// where names the place of an element for a message: its file and the
// path of the element with a SHORT-NAME it is in.
func (db *Database) where(e *Element) string {
	root := e
	for root.parent != nil {
		root = root.parent
	}
	name := ""
	if f := db.fileOf[root]; f != nil {
		name = f.Name + ": "
	}
	return name + db.Path(e)
}

// Warnings returns what is wrong with the data without keeping it from
// being read: references that lead nowhere, and paths that elements of
// different kinds share. At most 200 are kept.
func (db *Database) Warnings() []string { return append([]string(nil), db.warnings...) }

// Find returns the element with a path of SHORT-NAMEs like
// /Signals/EngineSpeed, nil if there is none. If the element is split
// over several files, it is the part that was read first; FindAll
// returns all parts.
func (db *Database) Find(path string) *Element {
	if list := db.byPath[path]; len(list) > 0 {
		return list[0]
	}
	return nil
}

// FindAll returns the elements with a path. A package, and what else
// may be split over files, is one element in every file it is in.
func (db *Database) FindAll(path string) []*Element {
	return append([]*Element(nil), db.byPath[path]...)
}

// Path returns the path of an element: the SHORT-NAMEs of the elements
// above it and its own, each after a slash. An element without a
// SHORT-NAME has the path of the nearest element above it that has
// one; "" if there is none.
func (db *Database) Path(e *Element) string {
	for ; e != nil; e = e.parent {
		if path, ok := db.paths[e]; ok {
			return path
		}
	}
	return ""
}

// FileOf returns the file an element is in.
func (db *Database) FileOf(e *Element) *File {
	if e == nil {
		return nil
	}
	for e.parent != nil {
		e = e.parent
	}
	return db.fileOf[e]
}

// Elements returns the elements of a kind that have a SHORT-NAME, for
// example all I-SIGNAL, in the order of the files. The kind is the name
// of the element. An element that is split over files is there once,
// as the part that was read first; FindAll returns all parts.
func (db *Database) Elements(kind string) []*Element {
	return append([]*Element(nil), db.byKind[kind]...)
}

// Kinds returns the names of the elements that have a SHORT-NAME, in
// the order of the alphabet: what Elements can be asked for.
func (db *Database) Kinds() []string {
	kinds := make([]string, 0, len(db.byKind))
	for kind := range db.byKind {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	return kinds
}

// Target follows a reference to the element it names, nil if the
// element is in none of the files or if ref is no reference. Of the
// parts of a split element it is the one of the kind the reference
// names (DEST), else the first.
//
// A path that does not begin with a slash is relative to a package:
// the one the reference names by the label of a REFERENCE-BASE (BASE),
// or the default REFERENCE-BASE of the packages the reference is in.
func (db *Database) Target(ref *Element) *Element {
	if ref == nil || ref.Text == "" || !IsRef(ref) {
		return nil
	}
	path, ok := db.absolute(ref)
	if !ok {
		return nil
	}
	list := db.byPath[path]
	if len(list) == 0 {
		return nil
	}
	dest := ref.Attr("DEST")
	for _, e := range list {
		if e.Name == dest {
			return e
		}
	}
	return list[0]
}

// absolute returns the full path a reference names.
func (db *Database) absolute(ref *Element) (string, bool) {
	if strings.HasPrefix(ref.Text, "/") {
		return ref.Text, true
	}
	base, ok := db.referenceBase(ref)
	return strings.TrimSuffix(base, "/") + "/" + ref.Text, ok
}

// referenceBase finds the package a relative reference starts from: the
// REFERENCE-BASE of that label, or the default one, of the nearest
// package above the reference that has one.
func (db *Database) referenceBase(ref *Element) (string, bool) {
	label := ref.Attr("BASE")
	for e := ref.parent; e != nil; e = e.parent {
		if e.Name != "AR-PACKAGE" {
			continue
		}
		for _, base := range e.Child("REFERENCE-BASES").All("REFERENCE-BASE") {
			if (label != "" && base.Value("SHORT-LABEL") == label) || (label == "" && isTrue(base.Value("IS-DEFAULT"))) {
				if isTrue(base.Value("BASE-IS-THIS-PACKAGE")) {
					return db.paths[e], true
				}
				return base.Value("PACKAGE-REF"), true
			}
		}
	}
	return "", false
}

// Referrers returns the references that name an element by its full
// path, in the order of the files: where the element is used.
func (db *Database) Referrers(e *Element) []*Element {
	path, ok := db.paths[e]
	if !ok {
		return nil
	}
	return append([]*Element(nil), db.refs[path]...)
}

// owner returns the nearest element above e, or e itself, with one of
// the names; nil if there is none.
func owner(e *Element, names ...string) *Element {
	for ; e != nil; e = e.parent {
		for _, name := range names {
			if e.Name == name {
				return e
			}
		}
	}
	return nil
}

// merged returns the children of a name of all parts of an element that
// is split over files: the lists inside them, one after the other.
func (db *Database) merged(e *Element, list string) []*Element {
	parts := db.byPath[db.paths[e]]
	if len(parts) <= 1 {
		return childrenOf(e.Child(list))
	}
	var out []*Element
	for _, part := range parts {
		if part.Name == e.Name {
			out = append(out, childrenOf(part.Child(list))...)
		}
	}
	return out
}

// firstPart returns the part of an element that was read first.
func (db *Database) firstPart(e *Element) *Element {
	for _, part := range db.byPath[db.paths[e]] {
		if part.Name == e.Name {
			return part
		}
	}
	return e
}

// childrenOf returns the elements inside an element, none for no
// element.
func childrenOf(e *Element) []*Element {
	if e == nil {
		return nil
	}
	return e.Children
}
