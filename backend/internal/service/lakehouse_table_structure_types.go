package service

import "lakehouse-platform/backend/internal/domain"

type lakehousePartitionField struct {
	Name      string
	SpecName  string
	Transform string
	SourceID  int
}

type LakehouseTableStructure struct {
	Columns               []domain.SourceColumn
	PartitionFields       []lakehousePartitionField
	DefaultDataFileFormat string
}
