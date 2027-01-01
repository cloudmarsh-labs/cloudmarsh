package service

import (
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

// postgreSQLCDCSourceIdentity is the part of a PostgreSQL CDC release that must
// stay stable across restarts: the replication slot and the source
// database/schema/table it was created for. Changing any of them while reusing
// a checkpoint or an existing slot would silently lose or duplicate rows.
type postgreSQLCDCSourceIdentity struct {
	SlotName        string
	PublicationName string
	Database        string
	Schema          string
	Table           string
}

func postgreSQLCDCSQLOption(sql string, option string) string {
	pattern := regexp.MustCompile(`'` + regexp.QuoteMeta(option) + `'\s*=\s*'([^']*)'`)
	match := pattern.FindStringSubmatch(sql)
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(match[1])
}

func parsePostgreSQLCDCReleaseIdentity(sql string) (postgreSQLCDCSourceIdentity, bool) {
	identity := postgreSQLCDCSourceIdentity{
		SlotName:        postgreSQLCDCSQLOption(sql, "slot.name"),
		PublicationName: postgreSQLCDCSQLOption(sql, "debezium.publication.name"),
		Database:        postgreSQLCDCSQLOption(sql, "database-name"),
		Schema:          postgreSQLCDCSQLOption(sql, "schema-name"),
		Table:           postgreSQLCDCSQLOption(sql, "table-name"),
	}
	if identity.SlotName == "" || identity.Database == "" || identity.Schema == "" || identity.Table == "" {
		return identity, false
	}
	return identity, true
}

func postgreSQLCDCJobIdentity(job domain.SyncJob, source domain.SourceInstance) postgreSQLCDCSourceIdentity {
	database := strings.TrimSpace(job.SourceDatabase)
	if database == "" {
		database = strings.TrimSpace(source.DatabaseName)
	}
	identity := postgreSQLCDCSourceIdentity{
		SlotName:        strings.TrimSpace(job.CDC.SlotName),
		PublicationName: strings.TrimSpace(job.CDC.PublicationName),
		Database:        database,
	}
	if strings.TrimSpace(job.SourceTable) != "" {
		identity.Schema, identity.Table = splitPostgreSQLTableName(job.SourceTable)
	}
	return identity
}

func (identity postgreSQLCDCSourceIdentity) ownsSlots(slotName string, database string, schema string, table string) bool {
	return strings.TrimSpace(identity.SlotName) == strings.TrimSpace(slotName) &&
		strings.EqualFold(strings.TrimSpace(identity.Database), strings.TrimSpace(database)) &&
		strings.EqualFold(strings.TrimSpace(identity.Schema), strings.TrimSpace(schema)) &&
		strings.EqualFold(strings.TrimSpace(identity.Table), strings.TrimSpace(table))
}

func (s *JobService) postgreSQLCDCPriorReleaseIdentity(auth AuthContext, jobID string) (postgreSQLCDCSourceIdentity, bool, error) {
	releases, err := s.store.ListReleases(auth.CurrentTenantID, jobID)
	if err != nil {
		return postgreSQLCDCSourceIdentity{}, false, err
	}
	if len(releases) == 0 {
		return postgreSQLCDCSourceIdentity{}, false, nil
	}
	release, err := s.store.GetRelease(auth.CurrentTenantID, jobID, releases[0].ID)
	if err != nil {
		return postgreSQLCDCSourceIdentity{}, false, err
	}
	identity, ok := parsePostgreSQLCDCReleaseIdentity(release.SQL)
	return identity, ok, nil
}

// ensurePostgreSQLCDCReleaseIdentity blocks changing the slot or source
// table/database after the first release. Recovery reuses the previous slot, so
// an unnoticed identity change would resume with a different slot and lose data.
func (s *JobService) ensurePostgreSQLCDCReleaseIdentity(auth AuthContext, job domain.SyncJob, source domain.SourceInstance) error {
	prior, found, err := s.postgreSQLCDCPriorReleaseIdentity(auth, job.ID)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	current := postgreSQLCDCJobIdentity(job, source)
	if strings.TrimSpace(current.SlotName) != strings.TrimSpace(prior.SlotName) {
		return fmt.Errorf("PostgreSQL CDC 任务已发布，不能更换复制槽（原槽 %q，新槽 %q）；恢复必须复用原槽，如需更换请新建任务", prior.SlotName, current.SlotName)
	}
	if current.Database != "" && !strings.EqualFold(current.Database, prior.Database) {
		return fmt.Errorf("PostgreSQL CDC 任务已发布，不能更换源库（原库 %q，新库 %q）；恢复会从原库的复制槽继续，换库会丢失数据", prior.Database, current.Database)
	}
	if current.Table != "" && (!strings.EqualFold(current.Schema, prior.Schema) || !strings.EqualFold(current.Table, prior.Table)) {
		return fmt.Errorf("PostgreSQL CDC 任务已发布，不能更换源表（原表 %q.%q，新表 %q.%q）；恢复会按原表继续，换表会丢失数据", prior.Schema, prior.Table, current.Schema, current.Table)
	}
	return nil
}
