package arxmlReader

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Database is a set of ARXML files that belong together, for example
// the files of one ECU or of a whole vehicle. What a file says of an
// element of another file is resolved within it.
type Database struct {
	// Files are the files in the order they were given; the files of a
	// folder come in the order of their names.
	Files []*File

	// the elements with a SHORT-NAME by their path: the first of a path,
	// and the further parts of the few that are split over files
	first  map[string]*Element
	more   map[string][]*Element
	paths  map[*Element]string   // the path of each of them
	byKind map[string][]*Element // the same elements by the name of the element
	// all references, and by the path they name once somebody asks who
	// names an element
	refs      []*Element
	users     map[string][]*Element
	usersOnce sync.Once
	fileOf    map[*Element]*File // by the root of a file
	warnings  []Warning
	skipped   int // warnings beyond maxWarnings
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

	_ [0]func() // handed out as a pointer: not compared
}

// A Warning is something in a file that the reader put right, left out or could not resolve.
//
// A warning about elements that may be in several files, a path that
// elements of different kinds share, names no file. Warnings are values
// and may be compared with ==.
type Warning struct {
	File    string   // the file, as File.Name
	Element *Element // the element it is about; nil when it is about the file as a whole
	Message string   // without the file name
}

// String returns the warning as one line: the file, a colon and the
// message, or the message alone if the warning names no file. It is the
// text Database.Warnings returned before version 2.
func (w Warning) String() string {
	if w.File == "" {
		return w.Message
	}
	return w.File + ": " + w.Message
}

// Document is a file that is not on a disk: its name and its bytes.
type Document struct {
	Name string
	Data []byte
}

// maxWarnings is the number of warnings a database keeps. A file that
// is far from what the views expect may give one for every reference.
const maxWarnings = 200

// ReadFile reads one ARXML file.
func ReadFile(name string) (*Database, error) { return ReadFiles(name) }

// ReadFiles reads ARXML files that belong together into one database.
// A name may be a folder; then all files in it and in the folders
// below it whose names end in .arxml are read.
func ReadFiles(names ...string) (*Database, error) {
	docs, err := load(names)
	if err != nil {
		logger().Error("ARXML files could not be read", "files", names, "err", err)
		return nil, err
	}
	return ReadDocuments(docs...)
}

// load reads the files and the ARXML files of the folders that are named.
func load(names []string) ([]Document, error) {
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
	return docs, nil
}

// guarded runs f and turns a panic of it into an error. The files are
// read in goroutines of their own, where no caller could catch one: it
// would end the program.
func guarded(f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the file could not be read (an error of the library): %v", r)
		}
	}()
	return f()
}

// ReadDocuments reads ARXML files that are in memory into one database.
func ReadDocuments(docs ...Document) (*Database, error) {
	start := time.Now()
	db, err := readDocuments(docs)
	if err != nil {
		logger().Error("ARXML files could not be read", "files", len(docs), "err", err)
		return nil, err
	}
	logger().Debug("ARXML files read", "files", len(docs), "warnings", len(db.warnings)+db.skipped, "duration", time.Since(start))
	return db, nil
}

func readDocuments(docs []Document) (*Database, error) {
	if len(docs) == 0 {
		return nil, errors.New("no file given")
	}
	// room for the elements with a SHORT-NAME: about one in 400 bytes
	size := 0
	for i := range docs {
		size += len(docs[i].Data)
	}
	db := &Database{first: make(map[string]*Element, size/400), more: map[string][]*Element{}, paths: make(map[*Element]string, size/400), byKind: map[string][]*Element{}, fileOf: map[*Element]*File{}}
	roots := make([]*Element, len(docs))
	errs := make([]error, len(docs))
	var wg sync.WaitGroup
	// as many files at a time as there are threads for Go code: more
	// would only hold the trees of more files in memory at once
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := range docs {
		wg.Add(1)
		slots <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-slots }()
			errs[i] = guarded(func() (err error) {
				roots[i], err = parseElements(docs[i].Data)
				return err
			})
			if errs[i] == nil {
				logger().Debug("ARXML file parsed", "file", docs[i].Name, "bytes", len(docs[i].Data))
			}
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
		if other, taken := db.first[path]; !taken {
			db.first[path] = e
			db.byKind[e.Name] = append(db.byKind[e.Name], e)
		} else {
			// an element that is split over files is listed once, as its
			// first part
			known := other.Name == e.Name
			for _, part := range db.more[path] {
				known = known || part.Name == e.Name
			}
			if !known {
				db.byKind[e.Name] = append(db.byKind[e.Name], e)
			}
			db.more[path] = append(db.more[path], e)
		}
		db.paths[e] = path
	}
	if e.Text != "" && IsRef(e) {
		db.refs = append(db.refs, e)
	}
	for _, c := range e.Children {
		db.index(c, path)
	}
}

// warn notes what is wrong with an element without keeping it from
// being read. file is "" for a warning about the files together.
func (db *Database) warn(file string, e *Element, format string, args ...any) {
	log := logger()
	if len(db.warnings) < maxWarnings {
		w := Warning{File: file, Element: e, Message: fmt.Sprintf(format, args...)}
		db.warnings = append(db.warnings, w)
		log.Warn(w.String())
		return
	}
	db.skipped++
	// beyond those that are kept the text is of use to the log only
	if log.Enabled(context.Background(), slog.LevelWarn) {
		log.Warn(Warning{File: file, Message: fmt.Sprintf(format, args...)}.String())
	}
}

// check looks for what is wrong with the data: paths that two elements
// of different kinds have, and references that lead nowhere.
func (db *Database) check() {
	dead := map[string]*Element{} // the first reference to every path that is not there
	for _, ref := range db.refs {
		path, ok := db.absolute(ref)
		switch {
		case !ok:
			db.warn(db.fileName(ref), ref, "%s: the %s names %s, and no package above it says where such a path starts (REFERENCE-BASE)", db.Path(ref), ref.Name, ref.Text)
		case db.first[path] == nil && dead[path] == nil:
			dead[path] = ref
		}
	}
	// a package and many other elements may be split over files; two
	// elements of different kinds under one path are something else
	paths := make([]string, 0, len(db.more))
	for path, list := range db.more {
		for _, e := range list {
			if e.Name != db.first[path].Name {
				paths = append(paths, path)
				break
			}
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		for _, e := range db.more[path] {
			if e.Name != db.first[path].Name {
				db.warn("", e, "%s is the path of a %s and of a %s", path, db.first[path].Name, e.Name)
				break
			}
		}
	}
	paths = paths[:0]
	for path := range dead {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		ref := dead[path]
		db.warn(db.fileName(ref), ref, "%s: the %s names %s, which is in none of the files", db.Path(ref), ref.Name, path)
	}
}

// parts returns the elements of a path: one, or the parts of an element
// that is split over files.
func (db *Database) parts(path string) []*Element {
	e := db.first[path]
	if e == nil {
		return nil
	}
	return append([]*Element{e}, db.more[path]...)
}

// usersOf returns the references that name a path. The list of all of
// them is made when it is first asked for.
func (db *Database) usersOf(path string) []*Element {
	db.usersOnce.Do(func() {
		db.users = make(map[string][]*Element, len(db.refs)/2)
		for _, ref := range db.refs {
			if path, ok := db.absolute(ref); ok {
				db.users[path] = append(db.users[path], ref)
			}
		}
	})
	return db.users[path]
}

// fileName returns the name of the file an element is in, "" for an
// element that is in none.
func (db *Database) fileName(e *Element) string {
	if f := db.FileOf(e); f != nil {
		return f.Name
	}
	return ""
}

// Warnings returns what is wrong with the data without keeping it from
// being read: references that lead nowhere, and paths that elements of
// different kinds share. At most 200 are kept; SkippedWarnings says how
// many more there were.
func (db *Database) Warnings() []Warning { return append([]Warning(nil), db.warnings...) }

// SkippedWarnings returns the number of warnings beyond the 200 that
// Warnings returns. They were logged all the same (SetLogger).
func (db *Database) SkippedWarnings() int { return db.skipped }

// Find returns the element with a path of SHORT-NAMEs like
// /Signals/EngineSpeed, nil if there is none. If the element is split
// over several files, it is the part that was read first; FindAll
// returns all parts.
func (db *Database) Find(path string) *Element {
	return db.first[path]
}

// FindAll returns the elements with a path. A package, and what else
// may be split over files, is one element in every file it is in.
func (db *Database) FindAll(path string) []*Element {
	return db.parts(path)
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

// View is what all views have in common: the element a view shows, its
// SHORT-NAME and with them its path. Every view embeds it.
//
// Views are made when they are asked for and belong to the caller: what
// a program changes in the fields of one changes nothing else, so that a
// Database can be shared between goroutines. (The elements are the trees
// of the files, which all views share.) Views are handed out as pointers
// and cannot be compared with ==: two views of one element are two
// values with the same Element.
type View struct {
	_ [0]func() // no ==, see above

	// Element is the element the view shows.
	Element *Element
	// ShortName is the SHORT-NAME of the element, "" if it has none.
	ShortName string

	db *Database
}

// Path returns the path of the element of the view (Database.Path). It
// is "" for a view that was not read from a database and for a nil
// *View. Go reaches the View inside a view through its pointer, so a nil
// *Signal, for example, still panics.
func (v *View) Path() string {
	if v == nil || v.db == nil {
		return ""
	}
	return v.db.Path(v.Element)
}

// view makes the part every view has of an element.
func (db *Database) view(e *Element) View { return View{Element: e, ShortName: e.ShortName(), db: db} }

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
	target := db.first[path]
	if target == nil {
		return nil
	}
	if parts := db.more[path]; parts != nil {
		if dest := ref.Attr("DEST"); target.Name != dest {
			for _, e := range parts {
				if e.Name == dest {
					return e
				}
			}
		}
	}
	return target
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
	return append([]*Element(nil), db.usersOf(path)...)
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
	path := db.paths[e]
	if db.more[path] == nil {
		return childrenOf(e.Child(list))
	}
	parts := db.parts(path)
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
	for _, part := range db.parts(db.paths[e]) {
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
