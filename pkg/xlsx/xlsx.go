// Package xlsx writes small Excel workbooks. Text goes into inline strings,
// which Excel never evaluates, so a company name cannot become a formula.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"time"
)

// Money is shown with two decimals and can be summed.
type Money int64

// Date is a calendar day; the zero value leaves the cell empty.
type Date time.Time

// Sheet cells are string, int, Money or Date. The first row is the heading.
type Sheet struct {
	Name string
	Rows [][]any
}

const (
	xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	mainNS  = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	relNS   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	typeNS  = "application/vnd.openxmlformats-officedocument.spreadsheetml."
)

// Cell styles: plain, money, date, heading.
const styles = xmlHead + `<styleSheet ` + mainNS + `>` +
	`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
	`<borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs>` +
	`<cellXfs count="4"><xf/><xf numFmtId="4" applyNumberFormat="1"/><xf numFmtId="14" applyNumberFormat="1"/><xf fontId="1" applyFont="1"/></cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`

func escape(value string) string {
	var out strings.Builder
	// EscapeText replaces characters XML cannot hold.
	_ = xml.EscapeText(&out, []byte(value))
	return out.String()
}

func column(index int) string {
	name := ""
	for index++; index > 0; index = (index - 1) / 26 {
		name = string(rune('A'+(index-1)%26)) + name
	}
	return name
}

func worksheet(rows [][]any) string {
	var out strings.Builder
	out.WriteString(xmlHead + `<worksheet ` + mainNS + `><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" state="frozen"/></sheetView></sheetViews>`)
	if len(rows) > 0 {
		fmt.Fprintf(&out, `<cols><col min="1" max="%d" width="18" customWidth="1"/></cols>`, len(rows[0]))
	}
	out.WriteString(`<sheetData>`)
	for i, row := range rows {
		fmt.Fprintf(&out, `<row r="%d">`, i+1)
		for j, cell := range row {
			ref := fmt.Sprintf("%s%d", column(j), i+1)
			switch value := cell.(type) {
			case string:
				style := 0
				if i == 0 {
					style = 3
				}
				fmt.Fprintf(&out, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, style, escape(value))
			case int:
				fmt.Fprintf(&out, `<c r="%s"><v>%d</v></c>`, ref, value)
			case Money:
				fmt.Fprintf(&out, `<c r="%s" s="1"><v>%d.%02d</v></c>`, ref, value/100, value%100)
			case Date:
				day := time.Time(value)
				if day.IsZero() {
					continue
				}
				// Excel counts days from 30 December 1899.
				y, m, d := day.Date()
				serial := int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24)
				fmt.Fprintf(&out, `<c r="%s" s="2"><v>%d</v></c>`, ref, serial)
			}
		}
		out.WriteString(`</row>`)
	}
	out.WriteString(`</sheetData></worksheet>`)
	return out.String()
}

// Write returns the workbook file.
func Write(sheets []Sheet) ([]byte, error) {
	var types, list, rels strings.Builder
	files := map[string]string{"xl/styles.xml": styles}
	for i, sheet := range sheets {
		n := i + 1
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="%sworksheet+xml"/>`, n, typeNS)
		fmt.Fprintf(&list, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, escape(sheet.Name), n, n)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="%s/worksheet" Target="worksheets/sheet%d.xml"/>`, n, relNS, n)
		files[fmt.Sprintf("xl/worksheets/sheet%d.xml", n)] = worksheet(sheet.Rows)
	}
	files["[Content_Types].xml"] = xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="` + typeNS + `sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="` + typeNS + `styles+xml"/>` +
		types.String() + `</Types>`
	files["_rels/.rels"] = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + relNS + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`
	files["xl/workbook.xml"] = xmlHead + `<workbook ` + mainNS + ` xmlns:r="` + relNS + `"><sheets>` + list.String() + `</sheets></workbook>`
	files["xl/_rels/workbook.xml.rels"] = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels.String() +
		fmt.Sprintf(`<Relationship Id="rId%d" Type="%s/styles" Target="styles.xml"/>`, len(sheets)+1, relNS) + `</Relationships>`

	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, content := range files {
		file, err := archive.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := file.Write([]byte(content)); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
