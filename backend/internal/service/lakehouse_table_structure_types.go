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
	FormatVersion         int
}

type LakehouseTableStructureField struct {
	Name           string `json:"name"`
	DataType       string `json:"dataType"`
	Nullable       bool   `json:"nullable"`
	IsPrimaryKey   bool   `json:"isPrimaryKey"`
	IsPartitionKey bool   `json:"isPartitionKey"`
	PartitionSpec  string `json:"partitionSpec,omitempty"`
}

type LakehouseTableStructureDetail struct {
	Catalog         string                         `json:"catalog"`
	Database        string                         `json:"database"`
	Table           string                         `json:"table"`
	Fields          []LakehouseTableStructureField `json:"fields"`
	IdentifierKeys  []string                       `json:"identifierKeys"`
	PartitionFields []string                       `json:"partitionFields"`
}
