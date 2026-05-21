package service

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const maxExcelUploadBytes = 8 << 20

type parsedExcelSheet struct {
	Name    string
	Columns []domain.SourceColumn
	Rows    [][]string
}

type workbookSheetRef struct {
	Name string
	Path string
}

func parseExcelWorkbook(filename string, reader io.Reader) ([]parsedExcelSheet, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxExcelUploadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取 Excel 文件失败: %w", err)
	}
	if len(data) > maxExcelUploadBytes {
		return nil, fmt.Errorf("Excel 文件过大，请控制在 %d MB 以内", maxExcelUploadBytes>>20)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("Excel 文件格式不正确，请上传 .xlsx 文件: %w", err)
	}

	sharedStrings, err := readSharedStrings(zr)
	if err != nil {
		return nil, err
	}
	dateStyles, err := readDateStyleIndexes(zr)
	if err != nil {
		return nil, err
	}
	sheetRefs, err := readWorkbookSheetRefs(zr)
	if err != nil {
		return nil, err
	}
	if len(sheetRefs) == 0 {
		return nil, errors.New("Excel 文件没有可读取的 sheet")
	}

	parsed := make([]parsedExcelSheet, 0, len(sheetRefs))
	for _, sheetRef := range sheetRefs {
		rows, err := readWorksheetRows(zr, sheetRef.Path, sharedStrings, dateStyles)
		if err != nil {
			return nil, fmt.Errorf("读取 sheet %q 失败: %w", sheetRef.Name, err)
		}
		sheet := buildParsedExcelSheet(sheetRef.Name, rows)
		if len(sheet.Columns) > 0 {
			parsed = append(parsed, sheet)
		}
	}
	if len(parsed) == 0 {
		return nil, fmt.Errorf("Excel 文件 %q 没有可导入的数据", filename)
	}
	return parsed, nil
}

func readSharedStrings(zr *zip.Reader) ([]string, error) {
	file := findZipFile(zr, "xl/sharedStrings.xml")
	if file == nil {
		return nil, nil
	}
	rc, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("打开 sharedStrings 失败: %w", err)
	}
	defer rc.Close()

	decoder := xml.NewDecoder(rc)
	var values []string
	var current strings.Builder
	inSI := false
	inText := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("解析 sharedStrings 失败: %w", err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Local == "si" {
				inSI = true
				current.Reset()
			}
			if inSI && t.Name.Local == "t" {
				inText = true
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inText = false
			}
			if t.Name.Local == "si" {
				inSI = false
				values = append(values, current.String())
			}
		case xml.CharData:
			if inText {
				current.Write([]byte(t))
			}
		}
	}
	return values, nil
}

func readWorkbookSheetRefs(zr *zip.Reader) ([]workbookSheetRef, error) {
	workbookFile := findZipFile(zr, "xl/workbook.xml")
	if workbookFile == nil {
		return nil, errors.New("缺少 xl/workbook.xml")
	}
	rels, err := readWorkbookRelationships(zr)
	if err != nil {
		return nil, err
	}

	rc, err := workbookFile.Open()
	if err != nil {
		return nil, fmt.Errorf("打开 workbook 失败: %w", err)
	}
	defer rc.Close()

	decoder := xml.NewDecoder(rc)
	var refs []workbookSheetRef
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("解析 workbook 失败: %w", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "sheet" {
			continue
		}
		name := attrValue(start.Attr, "name")
		relID := attrValue(start.Attr, "id")
		if name == "" || relID == "" {
			continue
		}
		target := rels[relID]
		if target == "" {
			continue
		}
		refs = append(refs, workbookSheetRef{Name: name, Path: normalizeWorkbookTarget(target)})
	}
	return refs, nil
}

func readWorkbookRelationships(zr *zip.Reader) (map[string]string, error) {
	file := findZipFile(zr, "xl/_rels/workbook.xml.rels")
	if file == nil {
		return nil, errors.New("缺少 xl/_rels/workbook.xml.rels")
	}
	rc, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("打开 workbook 关系文件失败: %w", err)
	}
	defer rc.Close()

	type relationship struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
	}
	type relationships struct {
		Items []relationship `xml:"Relationship"`
	}
	var parsed relationships
	if err := xml.NewDecoder(rc).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("解析 workbook 关系文件失败: %w", err)
	}
	result := make(map[string]string, len(parsed.Items))
	for _, item := range parsed.Items {
		result[item.ID] = item.Target
	}
	return result, nil
}

func readDateStyleIndexes(zr *zip.Reader) (map[int]bool, error) {
	file := findZipFile(zr, "xl/styles.xml")
	if file == nil {
		return map[int]bool{}, nil
	}
	rc, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("打开 styles 失败: %w", err)
	}
	defer rc.Close()

	type numFmt struct {
		ID   int    `xml:"numFmtId,attr"`
		Code string `xml:"formatCode,attr"`
	}
	type cellXF struct {
		NumFmtID int `xml:"numFmtId,attr"`
	}
	type stylesheet struct {
		NumFmts []numFmt `xml:"numFmts>numFmt"`
		CellXFs []cellXF `xml:"cellXfs>xf"`
	}
	var parsed stylesheet
	if err := xml.NewDecoder(rc).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("解析 styles 失败: %w", err)
	}

	dateNumFmtIDs := map[int]bool{
		14: true, 15: true, 16: true, 17: true, 18: true, 19: true, 20: true, 21: true, 22: true,
		27: true, 30: true, 36: true, 45: true, 46: true, 47: true, 50: true, 57: true,
	}
	for _, format := range parsed.NumFmts {
		if looksLikeExcelDateFormat(format.Code) {
			dateNumFmtIDs[format.ID] = true
		}
	}

	dateStyles := make(map[int]bool)
	for index, xf := range parsed.CellXFs {
		if dateNumFmtIDs[xf.NumFmtID] {
			dateStyles[index] = true
		}
	}
	return dateStyles, nil
}

func readWorksheetRows(zr *zip.Reader, filePath string, sharedStrings []string, dateStyles map[int]bool) ([][]string, error) {
	file := findZipFile(zr, filePath)
	if file == nil {
		return nil, fmt.Errorf("缺少 sheet 文件 %s", filePath)
	}
	rc, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	decoder := xml.NewDecoder(rc)
	var rows [][]string
	var currentRow []string
	var currentCellRef string
	var currentCellType string
	var currentStyle int
	var currentValue strings.Builder
	inCell := false
	inValue := false
	inInlineText := false

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := token.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				currentRow = nil
			case "c":
				inCell = true
				currentCellRef = attrValue(t.Attr, "r")
				currentCellType = attrValue(t.Attr, "t")
				currentStyle = parseIntAttr(attrValue(t.Attr, "s"), -1)
				currentValue.Reset()
			case "v":
				if inCell {
					inValue = true
				}
			case "t":
				if inCell && currentCellType == "inlineStr" {
					inInlineText = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inValue = false
			case "t":
				inInlineText = false
			case "c":
				cellIndex := excelColumnIndex(currentCellRef)
				if cellIndex >= 0 {
					for len(currentRow) <= cellIndex {
						currentRow = append(currentRow, "")
					}
					currentRow[cellIndex] = decodeExcelCellValue(currentValue.String(), currentCellType, currentStyle, sharedStrings, dateStyles)
				}
				inCell = false
			case "row":
				rows = append(rows, trimTrailingEmptyCells(currentRow))
			}
		case xml.CharData:
			if inValue || inInlineText {
				currentValue.Write([]byte(t))
			}
		}
	}
	return trimEmptyTailRows(rows), nil
}

func buildParsedExcelSheet(sheetName string, rows [][]string) parsedExcelSheet {
	headerIndex := firstNonEmptyRowIndex(rows)
	if headerIndex < 0 {
		return parsedExcelSheet{Name: sheetName}
	}
	headers := normalizeExcelHeaders(rows[headerIndex])
	dataRows := normalizeExcelDataRows(rows[headerIndex+1:], len(headers))
	columns := make([]domain.SourceColumn, 0, len(headers))
	for colIndex, header := range headers {
		values := make([]string, 0, len(dataRows))
		for _, row := range dataRows {
			if colIndex < len(row) {
				values = append(values, row[colIndex])
			}
		}
		columns = append(columns, domain.SourceColumn{
			Name:     header,
			DataType: inferExcelColumnType(values),
			Nullable: excelColumnNullable(values),
		})
	}
	return parsedExcelSheet{Name: sheetName, Columns: columns, Rows: dataRows}
}

func decodeExcelCellValue(raw string, cellType string, style int, sharedStrings []string, dateStyles map[int]bool) string {
	raw = strings.TrimSpace(raw)
	switch cellType {
	case "s":
		index, err := strconv.Atoi(raw)
		if err == nil && index >= 0 && index < len(sharedStrings) {
			return strings.TrimSpace(sharedStrings[index])
		}
		return ""
	case "inlineStr", "str":
		return strings.TrimSpace(raw)
	case "b":
		if raw == "1" {
			return "true"
		}
		if raw == "0" {
			return "false"
		}
		return raw
	default:
		if dateStyles[style] {
			if serial, err := strconv.ParseFloat(raw, 64); err == nil {
				return excelSerialDateTime(serial)
			}
		}
		return raw
	}
}

func inferExcelColumnType(values []string) string {
	var nonEmpty []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			nonEmpty = append(nonEmpty, value)
		}
	}
	if len(nonEmpty) == 0 {
		return "STRING"
	}

	allBool, allInteger, allNumber, allTimestamp := true, true, true, true
	for _, value := range nonEmpty {
		if !isExcelBool(value) {
			allBool = false
		}
		if !isExcelInteger(value) {
			allInteger = false
		}
		if !isExcelNumber(value) {
			allNumber = false
		}
		if !isExcelTimestamp(value) {
			allTimestamp = false
		}
	}
	switch {
	case allBool:
		return "BOOLEAN"
	case allInteger:
		return "BIGINT"
	case allNumber:
		return "DOUBLE"
	case allTimestamp:
		return "TIMESTAMP(3)"
	default:
		return "STRING"
	}
}

func normalizeExcelHeaders(row []string) []string {
	headers := make([]string, 0, len(row))
	seen := make(map[string]int)
	for index, value := range row {
		header := strings.TrimSpace(value)
		if header == "" {
			header = fmt.Sprintf("column_%d", index+1)
		}
		header = regexp.MustCompile(`\s+`).ReplaceAllString(header, "_")
		count := seen[strings.ToLower(header)]
		seen[strings.ToLower(header)] = count + 1
		if count > 0 {
			header = fmt.Sprintf("%s_%d", header, count+1)
		}
		headers = append(headers, header)
	}
	return headers
}

func normalizeExcelDataRows(rows [][]string, width int) [][]string {
	normalized := make([][]string, 0, len(rows))
	for _, row := range rows {
		if isEmptyExcelRow(row) {
			continue
		}
		next := make([]string, width)
		for index := 0; index < width && index < len(row); index++ {
			next[index] = strings.TrimSpace(row[index])
		}
		normalized = append(normalized, next)
	}
	return normalized
}

func excelColumnNullable(values []string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}

func excelSerialDateTime(serial float64) string {
	if serial <= 0 || math.IsNaN(serial) || math.IsInf(serial, 0) {
		return ""
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	seconds := int64(math.Round(serial * 86400))
	return base.Add(time.Duration(seconds) * time.Second).Format("2006-01-02 15:04:05")
}

func isExcelBool(value string) bool {
	normalized := strings.ToLower(strings.TrimSpace(value))
	return normalized == "true" || normalized == "false" || normalized == "是" || normalized == "否"
}

func isExcelInteger(value string) bool {
	if strings.ContainsAny(value, ".eE") {
		return false
	}
	_, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return err == nil
}

func isExcelNumber(value string) bool {
	_, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return err == nil
}

func isExcelTimestamp(value string) bool {
	value = strings.TrimSpace(value)
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if _, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return true
		}
	}
	return false
}

func looksLikeExcelDateFormat(code string) bool {
	code = strings.ToLower(code)
	code = regexp.MustCompile(`"[^"]*"`).ReplaceAllString(code, "")
	code = regexp.MustCompile(`\[[^\]]*]`).ReplaceAllString(code, "")
	return strings.ContainsAny(code, "ymdhs")
}

func attrValue(attrs []xml.Attr, local string) string {
	for _, attr := range attrs {
		if attr.Name.Local == local {
			return attr.Value
		}
	}
	return ""
}

func parseIntAttr(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func normalizeWorkbookTarget(target string) string {
	target = strings.TrimPrefix(target, "/")
	if strings.HasPrefix(target, "xl/") {
		return path.Clean(target)
	}
	return path.Clean("xl/" + target)
}

func findZipFile(zr *zip.Reader, name string) *zip.File {
	cleanName := path.Clean(name)
	for _, file := range zr.File {
		if path.Clean(file.Name) == cleanName {
			return file
		}
	}
	return nil
}

func excelColumnIndex(ref string) int {
	letters := regexp.MustCompile(`^[A-Za-z]+`).FindString(ref)
	if letters == "" {
		return -1
	}
	index := 0
	for _, char := range strings.ToUpper(letters) {
		index = index*26 + int(char-'A'+1)
	}
	return index - 1
}

func firstNonEmptyRowIndex(rows [][]string) int {
	for index, row := range rows {
		if !isEmptyExcelRow(row) {
			return index
		}
	}
	return -1
}

func isEmptyExcelRow(row []string) bool {
	for _, value := range row {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

func trimTrailingEmptyCells(row []string) []string {
	end := len(row)
	for end > 0 && strings.TrimSpace(row[end-1]) == "" {
		end--
	}
	return row[:end]
}

func trimEmptyTailRows(rows [][]string) [][]string {
	end := len(rows)
	for end > 0 && isEmptyExcelRow(rows[end-1]) {
		end--
	}
	return rows[:end]
}
