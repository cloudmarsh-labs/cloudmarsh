package mongodb

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"

	"lakehouse-platform/backend/internal/domain"
)

const sampleDocumentLimit int64 = 50

type Probe struct {
	source domain.SourceInstance
}

func NewProbe(source domain.SourceInstance) Probe {
	return Probe{source: source}
}

func (p Probe) Ping(ctx context.Context) error {
	client, err := p.open(ctx)
	if err != nil {
		return err
	}
	defer disconnect(client)

	return client.Ping(ctx, readpref.Primary())
}

func (p Probe) DiscoverDatabases(ctx context.Context) ([]string, error) {
	client, err := p.open(ctx)
	if err != nil {
		return nil, err
	}
	defer disconnect(client)

	names, err := client.ListDatabaseNames(ctx, bson.D{})
	if err != nil {
		return nil, fmt.Errorf("query mongodb databases: %w", err)
	}

	databases := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || name == "admin" || name == "config" || name == "local" {
			continue
		}
		databases = append(databases, name)
	}
	return databases, nil
}

func (p Probe) Discover(ctx context.Context) ([]domain.SourceTable, error) {
	client, err := p.open(ctx)
	if err != nil {
		return nil, err
	}
	defer disconnect(client)

	databaseName := strings.TrimSpace(p.source.DatabaseName)
	if databaseName == "" {
		return nil, fmt.Errorf("MongoDB 数据源缺少探测数据库")
	}
	database := client.Database(databaseName)
	names, err := database.ListCollectionNames(ctx, bson.D{})
	if err != nil {
		return nil, fmt.Errorf("query mongodb collections: %w", err)
	}

	now := time.Now()
	tables := make([]domain.SourceTable, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || strings.HasPrefix(name, "system.") {
			continue
		}
		columns, err := discoverCollectionColumns(ctx, database.Collection(name))
		if err != nil {
			return nil, fmt.Errorf("discover mongodb collection %s: %w", name, err)
		}
		tables = append(tables, domain.SourceTable{
			ID:               stableMongoTableID(p.source.ID, name),
			SourceID:         p.source.ID,
			DatabaseName:     databaseName,
			TableName:        name,
			PrimaryKey:       "_id",
			UpdateColumn:     detectMongoUpdateColumn(columns),
			Columns:          columns,
			Indexes:          mongoCollectionIndexes(),
			LastDiscoveredAt: now,
		})
	}
	return tables, nil
}

func (p Probe) open(ctx context.Context) (*mongodriver.Client, error) {
	uri := BuildConnectionURI(p.source)
	client, err := mongodriver.Connect(ctx, options.Client().ApplyURI(uri).SetConnectTimeout(5*time.Second))
	if err != nil {
		return nil, fmt.Errorf("open mongodb connection: %w", err)
	}
	return client, nil
}

func disconnect(client *mongodriver.Client) {
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = client.Disconnect(ctx)
}

func mongoCollectionIndexes() []domain.SourceIndex {
	return []domain.SourceIndex{
		{
			Name:    "_id_",
			Type:    "PRIMARY",
			Columns: []string{"_id"},
			Unique:  true,
		},
	}
}

func stableMongoTableID(sourceID, collectionName string) string {
	replacer := strings.NewReplacer(".", "-", "`", "", "\"", "", " ", "-")
	id := fmt.Sprintf("%s-%s", sourceID, replacer.Replace(collectionName))
	if len(id) <= 64 {
		return id
	}

	sum := sha1.Sum([]byte(sourceID + ":" + collectionName))
	hash := hex.EncodeToString(sum[:])[:16]
	prefix := sourceID
	if len(prefix) > 40 {
		prefix = prefix[:40]
	}
	return fmt.Sprintf("%s-%s", strings.Trim(prefix, "-"), hash)
}
