package arxmlReader

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"testing"
)

// logged returns a logger that writes lines of key=value pairs from the
// given level on into a buffer.
func logged(level slog.Level) (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: level})), &buf
}

// The library logs nothing on its own and leaves the default logger of
// log/slog alone, whatever happens to the files.
func TestSilentByDefault(t *testing.T) {
	SetLogger(nil)
	old := slog.Default()
	global, written := logged(slog.LevelDebug)
	slog.SetDefault(global)
	defer slog.SetDefault(old)
	demo(t) // files with warnings
	if _, err := ReadFile("testdata/no such file.arxml"); err == nil {
		t.Error("a file that is not there is read")
	}
	if _, err := ReadDocuments(Document{Name: "a.arxml", Data: []byte("<AUTOSAR>")}); err == nil {
		t.Error("a file that is cut off is read")
	}
	if written.Len() != 0 || slog.Default() != global {
		t.Errorf("the default logger was used or replaced: %.200s", written.String())
	}
	// the logger that writes nothing is enabled for no level, also behind attributes and groups
	for _, l := range []*slog.Logger{silent, silent.With("a", 1), silent.WithGroup("g")} {
		if l.Enabled(context.Background(), slog.LevelError+4) {
			t.Error("the silent logger is enabled")
		}
	}
	if err := silent.Handler().Handle(context.Background(), slog.Record{}); err != nil {
		t.Errorf("a record given to the silent handler all the same: %v", err)
	}
}

// With a logger: what was read at debug level, every warning of the
// database at warn level, files that cannot be read at error level.
func TestSetLogger(t *testing.T) {
	defer SetLogger(nil)
	count := func(text, level string) int { return strings.Count(text, "level="+level+" ") }

	logger, buf := logged(slog.LevelDebug)
	SetLogger(logger)
	db := demo(t)
	text, warnings := buf.String(), db.Warnings()
	if count(text, "DEBUG") != len(testFiles)+1 || count(text, "WARN") != len(warnings) || len(warnings) != 3 || count(text, "ERROR")+count(text, "INFO") != 0 ||
		!strings.Contains(text, `msg="ARXML file parsed" file=Demo_System.arxml bytes=`) || !strings.Contains(text, `msg="ARXML files read" files=4 warnings=3 duration=`) {
		t.Errorf("the log of the demo files, which have %d warnings:\n%s", len(warnings), text)
	}
	for _, w := range warnings {
		if !strings.Contains(text, "/Missing") || !strings.Contains(text, "msg="+strconv.Quote(w.String())) {
			t.Errorf("the warning %q is not in the log:\n%s", w, text)
		}
	}
	// warnings beyond those that are kept are logged all the same
	var many strings.Builder
	many.WriteString(`<AUTOSAR><AR-PACKAGES><AR-PACKAGE><SHORT-NAME>P</SHORT-NAME><ELEMENTS>`)
	for i := 0; i < maxWarnings+5; i++ {
		fmt.Fprintf(&many, `<I-SIGNAL><SHORT-NAME>S%d</SHORT-NAME><SYSTEM-SIGNAL-REF DEST="SYSTEM-SIGNAL">/Gone/G%d</SYSTEM-SIGNAL-REF></I-SIGNAL>`, i, i)
	}
	many.WriteString(`</ELEMENTS></AR-PACKAGE></AR-PACKAGES></AUTOSAR>`)
	for _, level := range []slog.Level{slog.LevelWarn, slog.LevelError} {
		logger, buf = logged(level)
		SetLogger(logger)
		db, err := ReadDocuments(Document{Name: "many.arxml", Data: []byte(many.String())})
		if err != nil {
			t.Fatal(err)
		}
		if w := db.Warnings(); len(w) != maxWarnings || db.SkippedWarnings() != 5 {
			t.Fatalf("%d warnings are kept, %d skipped", len(w), db.SkippedWarnings())
		}
		if want := map[slog.Level]int{slog.LevelWarn: maxWarnings + 5, slog.LevelError: 0}[level]; count(buf.String(), "WARN") != want {
			t.Errorf("%d warnings in a log from %v on, want %d", count(buf.String(), "WARN"), level, want)
		}
	}
	// files that cannot be read: one that is not there, one that is cut off
	logger, buf = logged(slog.LevelWarn)
	SetLogger(logger)
	if _, err := ReadFile("testdata/no such file.arxml"); err == nil {
		t.Error("a file that is not there is read")
	}
	if _, err := ReadDocuments(Document{Name: "a.arxml", Data: []byte("<AUTOSAR>")}); err == nil {
		t.Error("a file that is cut off is read")
	}
	if text := buf.String(); count(text, "ERROR") != 2 || strings.Count(text, `msg="ARXML files could not be read"`) != 2 || !strings.Contains(text, "no such file.arxml") || strings.Count(text, "err=") != 2 {
		t.Errorf("the log of two files that cannot be read:\n%s", text)
	}
	// nil switches the log off again
	buf.Reset()
	SetLogger(nil)
	demo(t)
	if _, err := ReadFile("testdata/no such file.arxml"); err == nil || buf.Len() != 0 {
		t.Errorf("after the log was switched off: %v, %.200s", err, buf.String())
	}
}

// A logger may be set while files are read in other goroutines.
func TestSetLoggerWhileReading(t *testing.T) {
	defer SetLogger(nil)
	done := make(chan bool)
	for i := 0; i < 4; i++ {
		go func() {
			demo(t)
			done <- true
		}()
	}
	for i := 0; i < 20; i++ {
		logger, _ := logged(slog.LevelDebug)
		SetLogger(logger)
		SetLogger(nil)
	}
	for i := 0; i < 4; i++ {
		<-done
	}
}
