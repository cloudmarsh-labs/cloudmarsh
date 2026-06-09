package service

import (
	"sort"
	"strings"
)

type LakehouseCatalogTable struct {
	Catalog  string `json:"catalog"`
	Database string `json:"database"`
	Table    string `json:"table"`
}

func (s *SourceService) ListLakehouseCatalogTables(auth AuthContext) ([]LakehouseCatalogTable, error) {
	client, err := newIcebergRESTCatalogClient(s.cfg)
	if err != nil {
		return nil, err
	}
	tables, err := client.ListTables()
	if err != nil {
		return nil, err
	}
	return normalizeLakehouseCatalogTables(tables), nil
}

func normalizeLakehouseCatalogTables(tables []LakehouseCatalogTable) []LakehouseCatalogTable {
	seen := make(map[string]struct{}, len(tables))
	result := make([]LakehouseCatalogTable, 0, len(tables))
	for _, entry := range tables {
		catalog := strings.TrimSpace(entry.Catalog)
		database := strings.TrimSpace(entry.Database)
		table := strings.TrimSpace(entry.Table)
		if catalog == "" || database == "" || table == "" {
			continue
		}
		key := strings.ToLower(catalog) + "\x00" + strings.ToLower(database) + "\x00" + strings.ToLower(table)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, LakehouseCatalogTable{
			Catalog:  catalog,
			Database: database,
			Table:    table,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		left := strings.ToLower(result[i].Catalog + "\x00" + result[i].Database + "\x00" + result[i].Table)
		right := strings.ToLower(result[j].Catalog + "\x00" + result[j].Database + "\x00" + result[j].Table)
		return left < right
	})
	return result
}
