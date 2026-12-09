package vle

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func officeFixture(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, value := range parts {
		f, e := w.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := f.Write([]byte(value)); e != nil {
			t.Fatal(e)
		}
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

func readOpts() ReadOptions { return ReadOptions{From: 1, MaxChars: 16000} }

func TestDOCXParagraphTableSearchAndContinuation(t *testing.T) {
	b := officeFixture(t, map[string]string{"word/document.xml": `<w:document xmlns:w="urn:word"><w:body><w:p><w:r><w:t>体育</w:t></w:r><w:r><w:t>政策课</w:t></w:r><w:del><w:r><w:delText>removed</w:delText></w:r></w:del></w:p><w:tbl><w:tr><w:tc><w:p><w:r><w:t>Assignment 1</w:t><w:tab/><w:t>1200 words</w:t></w:r></w:p></w:tc></w:tr></w:tbl><w:p><w:r><w:t>References excluded</w:t></w:r></w:p></w:body></w:document>`})
	o := readOpts()
	o.MaxChars = 3
	d, e := ReadDocument(b, "guide.docx", "source", "final", o)
	if e != nil || d.TotalUnits != 3 || !d.HasMore || d.NextUnit != 1 || d.NextOffset != 3 || !utf8.ValidString(d.Units[0].Text) {
		t.Fatalf("%+v %v", d, e)
	}
	o.From, o.Offset, o.MaxChars = d.NextUnit, d.NextOffset, 100
	next, e := ReadDocument(b, "guide.docx", "source", "final", o)
	if e != nil || d.Units[0].Text+next.Units[0].Text != "体育政策课" || next.HasMore {
		t.Fatalf("continuation: %+v %v", next, e)
	}
	o = readOpts()
	o.Search, o.Context = "assignment", 1
	d, e = ReadDocument(b, "guide.docx", "source", "final", o)
	if e != nil || len(d.Units) != 3 || d.MatchedUnits != 1 || !strings.Contains(d.Units[1].Text, "1\t1200") || d.Units[0].Matched || !d.Units[1].Matched || d.Units[2].Matched {
		t.Fatalf("search: %+v %v", d, e)
	}
	o.From, o.To = 2, 2
	d, e = ReadDocument(b, "guide.docx", "source", "final", o)
	if e != nil || len(d.Units) != 1 || d.Units[0].Number != 2 || d.HasMore {
		t.Fatalf("range: %+v %v", d, e)
	}
}

func TestPPTXUsesRelationshipOrder(t *testing.T) {
	b := officeFixture(t, map[string]string{
		"ppt/presentation.xml":            `<p:presentation xmlns:p="urn:p" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldIdLst><p:sldId id="90" r:id="second"/><p:sldId id="80" r:id="first"/></p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships><Relationship Id="first" Target="slides/slide1.xml" Type="urn:relationships/slide"/><Relationship Id="second" Target="slides/slide2.xml" Type="urn:relationships/slide"/></Relationships>`,
		"ppt/slides/slide1.xml":           `<slide><p><t>Assignment 2</t></p></slide>`,
		"ppt/slides/slide2.xml":           `<slide><p><t>Assignment 1</t></p><p><t>Both VLE and Canvas</t></p></slide>`,
	})
	d, e := ReadDocument(b, "guide.pptx", "", "", readOpts())
	if e != nil || len(d.Units) != 2 || d.Units[0].Number != 1 || d.Units[0].Text != "Assignment 1\nBoth VLE and Canvas" || d.Units[1].Text != "Assignment 2" {
		t.Fatalf("%+v %v", d, e)
	}
}

func pdfFixture(texts ...string) []byte {
	objects := []string{`<< /Type /Catalog /Pages 2 0 R >>`, "", `<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>`}
	kids := []string{}
	for i, text := range texts {
		page, stream := 4+i*2, 5+i*2
		kids = append(kids, fmt.Sprintf("%d 0 R", page))
		objects = append(objects, fmt.Sprintf(`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>`, stream))
		content := fmt.Sprintf("BT /F1 12 Tf 20 750 Td (%s) Tj ET\n", text)
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(texts))
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	for i, o := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, n := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return b.Bytes()
}

func TestPDFPageLocatorsAndMissingText(t *testing.T) {
	o := readOpts()
	o.Search = "analysis"
	d, e := ReadDocument(pdfFixture("Policy analysis", "Referencing"), "test.pdf", "", "", o)
	if e != nil || d.TotalUnits != 2 || len(d.Units) != 1 || d.Units[0].Kind != "page" || d.Units[0].Number != 1 || !strings.Contains(d.Units[0].Text, "Policy analysis") {
		t.Fatalf("%+v %v", d, e)
	}
	d, e = ReadDocument(pdfFixture(""), "empty.pdf", "", "", readOpts())
	if e != nil || len(d.Warnings) != 2 || !strings.Contains(d.Warnings[1], "No extractable") {
		t.Fatalf("%+v %v", d, e)
	}
}

func TestDocumentErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		b    []byte
		opts ReadOptions
		code string
	}{
		{"broken.docx", []byte("oops"), readOpts(), "parse"},
		{"broken.docx", officeFixture(t, map[string]string{"word/document.xml": `<document><p><t>unclosed`}), readOpts(), "parse"},
		{"unknown.xlsx", nil, readOpts(), "unsupported_format"},
		{"nonutf8.txt", []byte{255}, readOpts(), "encoding"},
		{"file.txt", []byte("ok"), ReadOptions{From: -1, MaxChars: 10}, "usage"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, e := ReadDocument(tt.b, tt.name, "", "", tt.opts)
			if e == nil || Code(e) != tt.code {
				t.Fatalf("%v", e)
			}
		})
	}
}

func TestOfficeArchiveRejectsOversizedAndDuplicateParts(t *testing.T) {
	for _, oversized := range []bool{true, false} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		if oversized {
			f, e := z.CreateRaw(&zip.FileHeader{Name: "word/document.xml", Method: zip.Store, CompressedSize64: 1, UncompressedSize64: 128 << 20})
			if e != nil {
				t.Fatal(e)
			}
			if _, e := f.Write([]byte("x")); e != nil {
				t.Fatal(e)
			}
		} else {
			for i := 0; i < 2; i++ {
				f, e := z.Create("word/document.xml")
				if e != nil {
					t.Fatal(e)
				}
				if _, e := f.Write([]byte("<document/>")); e != nil {
					t.Fatal(e)
				}
			}
		}
		if e := z.Close(); e != nil {
			t.Fatal(e)
		}
		_, e := ReadDocument(b.Bytes(), "test.docx", "", "", readOpts())
		want := "parse"
		if oversized {
			want = "response_size"
		}
		if Code(e) != want {
			t.Fatalf("oversized=%v: %v", oversized, e)
		}
	}
}

func TestNormalizePDFTextAndSummaryHelpers(t *testing.T) {
	got := normalizePDFText("CSCU9X5\n \nHCI \n–\n \nUI\n \n \nAssignment 1\nBrief")
	want := "CSCU9X5 HCI – UI\n\nAssignment 1 Brief"
	if got != want {
		t.Fatalf("normalizePDFText = %q, want %q", got, want)
	}

	p := CompactPage(Page{
		Title:      "Demo",
		Navigation: []Link{{Text: "Home", URL: "/"}},
		Forms: []Form{
			{ID: "search-block-form"},
			{ID: "user-profile-form"},
		},
	})
	if len(p.Navigation) != 0 || len(p.Forms) != 1 || p.Forms[0].ID != "user-profile-form" {
		t.Fatalf("CompactPage: %+v", p)
	}

	tt := NormalizeTimetable(map[string]any{
		"2": map[string]any{"teachingsessionID": "2", "start": "2026-12-11 14:00:00"},
		"1": map[string]any{"teachingsessionID": "1", "start": "2026-12-11 08:30:00"},
	}).(TimetableSessions)
	if tt.Count != 2 || tt.Items[0].(map[string]any)["teachingsessionID"] != "1" {
		t.Fatalf("NormalizeTimetable: %+v", tt)
	}

	qr := EnrichQuizResults(Records{
		Rows: []Record{{
			Values: map[string]string{"Score": "100"},
			Links:  map[string][]Link{"Operations": {{Text: "View", URL: "https://vle.zycdu.net/node/8381/quiz-results/15721/view"}}},
		}},
	})
	if qr.Rows[0].Values["Quiz ID"] != "8381" {
		t.Fatalf("EnrichQuizResults: %+v", qr)
	}
}
