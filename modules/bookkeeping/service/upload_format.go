package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image/jpeg"
	"image/png"
	"io"
	"net/url"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// Only format/container plausibility is checked here, never bank fields or OCR.
// The input bytes are retained verbatim; no relationship is fetched from a URL.
func uploadType(name string, data []byte) (string, error) {
	if name == "" || len(name) > 512 || !utf8.ValidString(name) || strings.ContainsAny(name, "/\\") {
		return "", ledger.ErrInvalid
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", ledger.ErrInvalid
		}
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".pdf":
		tail := data
		if len(tail) > 1024 {
			tail = tail[len(tail)-1024:]
		}
		if bytes.HasPrefix(data, []byte("%PDF-")) && bytes.Contains(tail, []byte("%%EOF")) {
			return "application/pdf", nil
		}
	case ".png":
		if _, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
			return "image/png", nil
		}
	case ".jpg", ".jpeg":
		if _, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil {
			return "image/jpeg", nil
		}
	case ".xlsx":
		if validWorkbook(data) {
			return xlsxType, nil
		}
	}
	return "", ledger.ErrInvalid
}

type packageRelationship struct {
	ID     string `xml:"Id,attr"`
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
	Mode   string `xml:"TargetMode,attr"`
}

func relationshipType(value, kind string) bool {
	return value == "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"+kind || value == "http://purl.oclc.org/ooxml/officeDocument/relationships/"+kind
}
func packageTarget(base, target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "" || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || strings.Contains(u.Path, "\\") {
		return ""
	}
	if strings.HasPrefix(u.Path, "/") {
		return strings.TrimPrefix(path.Clean(u.Path), "/")
	}
	return strings.TrimPrefix(path.Clean("/"+path.Join(path.Dir(base), u.Path)), "/")
}
func packageXML(files map[string]*zip.File, name string, target any) bool {
	f := files[name]
	if f == nil || f.UncompressedSize64 > 1<<20 {
		return false
	}
	r, err := f.Open()
	if err != nil {
		return false
	}
	defer r.Close()
	raw, err := io.ReadAll(io.LimitReader(r, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return false
	}
	return xml.Unmarshal(raw, target) == nil
}
func validWorkbook(data []byte) bool {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(reader.File) > 10000 {
		return false
	}
	files := map[string]*zip.File{}
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		if files[file.Name] != nil || file.Name != path.Clean(file.Name) || strings.HasPrefix(file.Name, "/") || strings.HasPrefix(file.Name, "../") {
			return false
		}
		files[file.Name] = file
	}
	var root struct {
		XMLName       xml.Name
		Relationships []packageRelationship `xml:"Relationship"`
	}
	if !packageXML(files, "_rels/.rels", &root) || root.XMLName.Local != "Relationships" {
		return false
	}
	workbook := ""
	for _, rel := range root.Relationships {
		if relationshipType(rel.Type, "officeDocument") {
			if workbook != "" || rel.Mode == "External" {
				return false
			}
			workbook = packageTarget("", rel.Target)
		}
	}
	if workbook == "" {
		return false
	}
	var types struct {
		XMLName xml.Name
		Parts   []struct {
			Name string `xml:"PartName,attr"`
			Type string `xml:"ContentType,attr"`
		} `xml:"Override"`
	}
	if !packageXML(files, "[Content_Types].xml", &types) || types.XMLName.Local != "Types" {
		return false
	}
	partTypes := map[string]string{}
	for _, p := range types.Parts {
		key := strings.TrimPrefix(p.Name, "/")
		if partTypes[key] != "" {
			return false
		}
		partTypes[key] = p.Type
	}
	if partTypes[workbook] != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml" {
		return false
	}
	var book struct {
		XMLName xml.Name
		Sheets  []struct {
			ID string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if !packageXML(files, workbook, &book) || book.XMLName.Local != "workbook" || len(book.Sheets) == 0 {
		return false
	}
	var links struct {
		Relationships []packageRelationship `xml:"Relationship"`
	}
	if !packageXML(files, path.Join(path.Dir(workbook), "_rels", path.Base(workbook)+".rels"), &links) {
		return false
	}
	relations := map[string]packageRelationship{}
	for _, rel := range links.Relationships {
		if rel.ID == "" || relations[rel.ID].ID != "" {
			return false
		}
		relations[rel.ID] = rel
	}
	for _, sheet := range book.Sheets {
		rel := relations[sheet.ID]
		target := packageTarget(workbook, rel.Target)
		if !relationshipType(rel.Type, "worksheet") || rel.Mode == "External" || files[target] == nil || partTypes[target] != "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml" {
			return false
		}
	}
	return true
}
