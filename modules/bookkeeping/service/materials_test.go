package main

// TEST_CASES: BOOK-T-006, BOOK-T-007

import (
	"archive/zip"
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

func uploadFixtures(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string]string{
		"[Content_Types].xml":        `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
		"_rels/.rels":                `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":            `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Statement" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData/></worksheet>`,
	}
	var workbook, pngFile, jpegFile bytes.Buffer
	z := zip.NewWriter(&workbook)
	for name, body := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	if err := png.Encode(&pngFile, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegFile, img, nil); err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"statement.xlsx": workbook.Bytes(), "receipt.pdf": []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n"), "receipt.png": pngFile.Bytes(), "receipt.jpeg": jpegFile.Bytes()}
}

func multipartFixture(t *testing.T, name string, data []byte, csrf string) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	if err := w.WriteField("csrf", csrf); err != nil {
		t.Fatal(err)
	}
	p, err := w.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), w.FormDataContentType()
}

func TestUploadFormats(t *testing.T) {
	fixtures := uploadFixtures(t)
	for name, data := range fixtures {
		if _, err := uploadType(name, data); err != nil {
			t.Fatal("valid format rejected", name, err)
		}
	}
	bad := map[string][]byte{"receipt.pdf": []byte("<html>renamed</html>"), "receipt.png": fixtures["receipt.jpeg"], "statement.xlsx": []byte("PK\x03\x04"), "receipt.exe": fixtures["receipt.pdf"], "../receipt.pdf": fixtures["receipt.pdf"], "bad\n.pdf": fixtures["receipt.pdf"]}
	for name, data := range bad {
		if _, err := uploadType(name, data); err == nil {
			t.Fatal("invalid format accepted", name)
		}
	}
	// A ZIP renamed XLSX is not a spreadsheet; external and macro workbooks fail.
	for _, badType := range []string{"empty", "external", "macro"} {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		if badType != "empty" {
			reader, err := zip.NewReader(bytes.NewReader(fixtures["statement.xlsx"]), int64(len(fixtures["statement.xlsx"])))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range reader.File {
				r, _ := f.Open()
				data, _ := io.ReadAll(r)
				r.Close()
				if badType == "external" && f.Name == "_rels/.rels" {
					data = bytes.ReplaceAll(data, []byte(`Target="xl/workbook.xml"`), []byte(`Target="https://unreachable.invalid/book.xml" TargetMode="External"`))
				}
				if badType == "macro" {
					data = bytes.ReplaceAll(data, []byte("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"), []byte("application/vnd.ms-excel.sheet.macroEnabled.main+xml"))
				}
				p, _ := w.Create(f.Name)
				p.Write(data)
			}
		}
		w.Close()
		if _, err := uploadType("bad.xlsx", b.Bytes()); err == nil {
			t.Fatal("unsafe workbook accepted", badType)
		}
	}
}

func TestMultipartBoundsAndCompleteness(t *testing.T) {
	token := ledger.Secret()
	file := uploadFixtures(t)["receipt.pdf"]
	body, typ := multipartFixture(t, "receipt.pdf", file, ledger.CSRF(token))
	for _, tc := range []struct {
		name  string
		body  []byte
		limit int64
		valid bool
	}{
		{"exact", body, int64(len(file)), true}, {"one-over", body, int64(len(file)) - 1, false}, {"interrupted", body[:len(body)-20], 1000, false}, {"empty", nil, 1000, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/materials", bytes.NewReader(tc.body))
			r.Header.Set("Content-Type", typ)
			_, got, err := readUpload(httptest.NewRecorder(), r, token, tc.limit)
			if tc.valid {
				if err != nil || !bytes.Equal(got, file) {
					t.Fatal("roundtrip failed", err)
				}
			} else if err == nil {
				t.Fatal("incomplete or oversized upload accepted")
			}
		})
	}
	wrong, typ := multipartFixture(t, "receipt.pdf", file, "wrong-token")
	r := httptest.NewRequest("POST", "/api/materials", bytes.NewReader(wrong))
	r.Header.Set("Content-Type", typ)
	if _, _, err := readUpload(httptest.NewRecorder(), r, token, 1000); err == nil {
		t.Fatal("CSRF ignored")
	}
}

func TestOriginalLimitConfig(t *testing.T) {
	c := Config{Listen: "127.0.0.1:8080", URL: "https://bookkeeping.example", Issuer: "https://iam.example", DatabaseURL: "fixture", ClientID: "bookkeeping", TokenAuthMethod: "none"}
	if c.validate() != nil || c.originalLimit() != 20<<20 {
		t.Fatal("wrong default limit")
	}
	c.MaxOriginalBytes = 4096
	if c.validate() != nil || c.originalLimit() != 4096 {
		t.Fatal("configured limit ignored")
	}
	for _, limit := range []int64{-1, ledger.OriginalByteaLimit + 1} {
		c.MaxOriginalBytes = limit
		if c.validate() == nil {
			t.Fatal("invalid limit accepted")
		}
	}
	if sameOrigin(httptest.NewRequest("POST", "https://bookkeeping.example", strings.NewReader("")), c.URL) {
		t.Fatal("missing Origin accepted")
	}
}
