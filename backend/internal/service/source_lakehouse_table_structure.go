package service

import (
	"net/http"
	"net/url"
	"strings"
)

func (c *icebergRESTCatalogClient) LoadTableStructure(database string, table string) (LakehouseTableStructure, error) {
	defer c.ctxCancel()
	if configuredPrefix, err := c.loadConfiguredPrefix(); err == nil && configuredPrefix != "" {
		c.prefix = configuredPrefix
	}

	namespace := splitNamespaceString(database)
	var firstErr error
	for _, prefix := range catalogPrefixCandidates(c.prefix) {
		c.prefix = prefix
		structure, err := c.loadTableStructureWithCurrentPrefix(namespace, table)
		if err == nil {
			return structure, nil
		}
		if isIcebergNotFound(err) {
			continue
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return LakehouseTableStructure{}, firstErr
	}
	return LakehouseTableStructure{}, icebergRESTError{statusCode: http.StatusNotFound}
}

func (c *icebergRESTCatalogClient) loadTableStructureWithCurrentPrefix(namespace []string, table string) (LakehouseTableStructure, error) {
	metadata, err := c.loadTableMetadataWithCurrentPrefix(namespace, table)
	if err != nil {
		return LakehouseTableStructure{}, err
	}
	defaultDataFileFormat := ""
	if properties, ok := metadata["properties"].(map[string]any); ok {
		defaultDataFileFormat = stringMapValue(properties, "write.format.default")
	}
	return LakehouseTableStructure{
		Columns:               icebergColumns(metadata),
		PartitionFields:       icebergPartitionFields(metadata),
		DefaultDataFileFormat: defaultDataFileFormat,
		FormatVersion:         intValue(metadata["format-version"]),
	}, nil
}

func (c *icebergRESTCatalogClient) loadTableMetadataWithCurrentPrefix(namespace []string, table string) (map[string]any, error) {
	path := c.catalogPath("namespaces", encodeIcebergNamespace(namespace), "tables", url.PathEscape(strings.TrimSpace(table)))
	body, err := c.getJSONWithNumbers(path, nil)
	if err != nil {
		return nil, err
	}
	return tableMetadataBody(body), nil
}

func icebergPartitionFields(metadata map[string]any) []lakehousePartitionField {
	spec := currentIcebergPartitionSpec(metadata)
	if spec == nil {
		return nil
	}
	fields := mapSlice(spec["fields"])
	if len(fields) == 0 {
		return nil
	}
	fieldNames := icebergFieldNamesByID(metadata)
	result := make([]lakehousePartitionField, 0, len(fields))
	for _, field := range fields {
		name := stringMapValue(field, "name")
		sourceName := fieldNames[intValue(field["source-id"])]
		if sourceName == "" {
			sourceName = name
		}
		if sourceName == "" {
			continue
		}
		result = append(result, lakehousePartitionField{
			Name:      sourceName,
			SpecName:  name,
			Transform: strings.ToLower(strings.TrimSpace(stringMapValue(field, "transform"))),
			SourceID:  intValue(field["source-id"]),
		})
	}
	return result
}
