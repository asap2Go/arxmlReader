package arxmlReader

import (
	"bytes"
	"fmt"
	"os"
	"testing"
)

// large builds one file with the buses of the test data many times
// over, each copy in a package of its own: about 45 kB a copy.
func large(tb testing.TB, copies int) []byte {
	tb.Helper()
	data, err := os.ReadFile("testdata/Demo_System.arxml")
	if err != nil {
		tb.Fatal(err)
	}
	start := bytes.Index(data, []byte("<AR-PACKAGE>"))
	end := bytes.LastIndex(data, []byte("</AR-PACKAGES>"))
	var b bytes.Buffer
	b.Write(data[:start])
	for i := 0; i < copies; i++ {
		name := fmt.Sprintf("Demo%d", i)
		b.Write(bytes.ReplaceAll(bytes.ReplaceAll(data[start:end], []byte("<SHORT-NAME>Demo</SHORT-NAME>"), []byte("<SHORT-NAME>"+name+"</SHORT-NAME>")), []byte(">/Demo/"), []byte(">/"+name+"/")))
	}
	b.Write(data[end:])
	return b.Bytes()
}

// The file reader: the fast one, and the decoder of the standard
// library it stands in for.
func BenchmarkParse(b *testing.B) {
	data := large(b, 400)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := fastParse(data); !ok {
			b.Fatal("not read by the fast reader")
		}
	}
}

func BenchmarkParseStandard(b *testing.B) {
	data := large(b, 400)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := slowParse(data); err != nil {
			b.Fatal(err)
		}
	}
}

// Reading a file with everything: the tree, the paths, the references.
func BenchmarkRead(b *testing.B) {
	data := large(b, 400)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ReadDocuments(Document{Name: "large.arxml", Data: data}); err != nil {
			b.Fatal(err)
		}
	}
}

// The values of the seven signals of a message.
func BenchmarkDecodeSignals(b *testing.B) {
	db := demo(b)
	signals := db.pdu(db.Find("/Demo/Pdus/EngineData")).Signals()[:7]
	message := []byte{0x10, 0x27, 0x8C, 0xE5, 0xFF, 0xFD, 0x85, 0x09}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, m := range signals {
			if _, err := m.Decode(message); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// Everything the views know of the test files.
func BenchmarkViews(b *testing.B) {
	db := demo(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		askAll(db)
	}
}
