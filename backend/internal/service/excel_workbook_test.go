package service

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestParseExcelWorkbookBuildsSheetTables(t *testing.T) {
	var buffer bytes.Buffer
	zw := zip.NewWriter(&buffer)
	writeZipFile(t, zw, "[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`)
	writeZipFile(t, zw, "xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="Users Sheet" sheetId="1" r:id="rId1"/>
  </sheets>
</workbook>`)
	writeZipFile(t, zw, "xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
</Relationships>`)
	writeZipFile(t, zw, "xl/sharedStrings.xml", `<?xml version="1.0" encoding="UTF-8"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <si><t>id</t></si>
  <si><t>name</t></si>
  <si><t>created_at</t></si>
  <si><t>Alice</t></si>
</sst>`)
	writeZipFile(t, zw, "xl/styles.xml", `<?xml version="1.0" encoding="UTF-8"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs>
</styleSheet>`)
	writeZipFile(t, zw, "xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c></row>
    <row r="2"><c r="A2"><v>1</v></c><c r="B2" t="s"><v>3</v></c><c r="C2" s="1"><v>45292</v></c></row>
  </sheetData>
</worksheet>`)
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}

	sheets, err := parseExcelWorkbook("users.xlsx", bytes.NewReader(buffer.Bytes()))
	if err != nil {
		t.Fatalf("parseExcelWorkbook() error = %v", err)
	}
	if len(sheets) != 1 {
		t.Fatalf("len(sheets) = %d, want 1", len(sheets))
	}
	sheet := sheets[0]
	if sheet.Name != "Users Sheet" {
		t.Fatalf("sheet.Name = %q", sheet.Name)
	}
	if len(sheet.Columns) != 3 {
		t.Fatalf("len(columns) = %d, want 3", len(sheet.Columns))
	}
	if sheet.Columns[0].Name != "id" || sheet.Columns[0].DataType != "BIGINT" {
		t.Fatalf("id column = %#v", sheet.Columns[0])
	}
	if sheet.Columns[1].Name != "name" || sheet.Columns[1].DataType != "STRING" {
		t.Fatalf("name column = %#v", sheet.Columns[1])
	}
	if sheet.Columns[2].Name != "created_at" || sheet.Columns[2].DataType != "TIMESTAMP(3)" {
		t.Fatalf("created_at column = %#v", sheet.Columns[2])
	}
	if got := sheet.Rows[0][2]; !strings.HasPrefix(got, "2024-01-01") {
		t.Fatalf("created_at row value = %q, want 2024-01-01...", got)
	}
}

func writeZipFile(t *testing.T, zw *zip.Writer, name string, content string) {
	t.Helper()
	writer, err := zw.Create(name)
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	if _, err := writer.Write([]byte(content)); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}
