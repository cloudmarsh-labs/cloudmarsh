package com.lakehouse.flink.acceleration;

import org.apache.hadoop.conf.Configuration;
import org.apache.iceberg.CatalogProperties;
import org.apache.iceberg.CatalogUtil;
import org.apache.iceberg.Table;
import org.apache.iceberg.catalog.Catalog;
import org.apache.iceberg.catalog.TableIdentifier;
import org.apache.iceberg.hadoop.Configurable;

import java.util.LinkedHashMap;
import java.util.Map;

final class IcebergTableLoader {
    private final AccelerationConfig.IcebergConfig config;

    IcebergTableLoader(AccelerationConfig.IcebergConfig config) {
        this.config = config;
    }

    Table load() {
        Map<String, String> properties = new LinkedHashMap<>(config.properties);
        properties.putIfAbsent(CatalogProperties.CATALOG_IMPL, config.catalogImpl);
        Configuration hadoopConf = new Configuration();
        Catalog catalog = CatalogUtil.loadCatalog(config.catalogImpl, config.catalogName, properties, hadoopConf);
        if (catalog instanceof Configurable configurable) {
            configurable.setConf(hadoopConf);
        }
        return catalog.loadTable(TableIdentifier.of(config.database, config.table));
    }
}
