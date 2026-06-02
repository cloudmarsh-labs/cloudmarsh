package service

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type ExcelUploadResult struct {
	Source domain.SourceInstance `json:"source"`
	Tables []domain.SourceTable  `json:"tables"`
}

func (s *SourceService) UploadExcel(auth AuthContext, fileName string, reader io.Reader) (ExcelUploadResult, error) {
	if !canManageSources(auth) {
		return ExcelUploadResult{}, sourceManagePermissionError()
	}
	if !looksLikeExcelFileName(fileName) {
		return ExcelUploadResult{}, fmt.Errorf("请上传 .xlsx 文件")
	}

	sheets, err := parseExcelWorkbook(fileName, reader)
	if err != nil {
		return ExcelUploadResult{}, err
	}

	now := time.Now()
	tenantID, scope := auth.TenantScope()
	sourceID := store.NewID("src")
	sourceName := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	if strings.TrimSpace(sourceName) == "" {
		sourceName = "excel-upload"
	}
	source := domain.SourceInstance{
		ID:            sourceID,
		TenantID:      tenantID,
		ResourceScope: scope,
		CreatedBy:     auth.User.ID,
		Name:          sourceName,
		Type:          domain.SourceTypeExcel,
		Host:          "uploaded-excel",
		Port:          0,
		DatabaseName:  sqlIdentifier(sourceName),
		Username:      auth.User.Username,
		Password:      "",
		Status:        "ready",
		LastTestedAt:  &now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	tables := make([]domain.SourceTable, 0, len(sheets))
	sheetData := make([]domain.ExcelSheetData, 0, len(sheets))
	for _, sheet := range sheets {
		tableName := sqlIdentifier(sheet.Name)
		tableID := stableTableID(sourceID, tableName)
		stagingURI, err := stageExcelSheetData(context.Background(), s.cfg, tenantID, sourceID, tableID, sheet.Columns, sheet.Rows)
		if err != nil {
			return ExcelUploadResult{}, err
		}
		table := domain.SourceTable{
			ID:                 tableID,
			SourceID:           sourceID,
			TenantID:           tenantID,
			ResourceScope:      scope,
			CreatedBy:          auth.User.ID,
			DatabaseName:       source.DatabaseName,
			TableName:          tableName,
			Columns:            sheet.Columns,
			Indexes:            []domain.SourceIndex{},
			LastDiscoveredAt:   now,
			ExcelStagingURI:    stagingURI,
			ExcelStagingFormat: excelStagingFormatParquet,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		tables = append(tables, table)
		sheetData = append(sheetData, domain.ExcelSheetData{
			ID:            store.NewID("xls"),
			SourceID:      sourceID,
			TableID:       tableID,
			TenantID:      tenantID,
			ResourceScope: scope,
			CreatedBy:     auth.User.ID,
			FileName:      filepath.Base(fileName),
			SheetName:     sheet.Name,
			Rows:          sheet.Rows,
			StagingURI:    stagingURI,
			StagingFormat: excelStagingFormatParquet,
			CreatedAt:     now,
			UpdatedAt:     now,
		})
	}

	created, err := s.store.CreateExcelSource(source, tables, sheetData)
	if err != nil {
		return ExcelUploadResult{}, err
	}
	return ExcelUploadResult{Source: created, Tables: tables}, nil
}

func looksLikeExcelFileName(fileName string) bool {
	return strings.EqualFold(filepath.Ext(fileName), ".xlsx")
}
