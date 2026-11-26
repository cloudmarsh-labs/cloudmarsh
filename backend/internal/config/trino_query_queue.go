package config

import (
	"encoding/json"
	"strings"
)

const DefaultTrinoQueryResourceGroups = `[{"id":"adhoc","name":"即席分析","description":"交互分析、临时取数和明细核对","concurrency":2,"maxRuntimeSeconds":1800,"cpuCores":16,"memoryGb":64,"tags":["交互查询","30 分钟"]},{"id":"batch","name":"批量计算","description":"跨分区汇总、月95与业务贡献","concurrency":1,"maxRuntimeSeconds":7200,"cpuCores":32,"memoryGb":128,"tags":["重查询","2 小时"]},{"id":"business","name":"业务专项","description":"节点、机房及特殊算法专项核查","concurrency":1,"maxRuntimeSeconds":3600,"cpuCores":8,"memoryGb":48,"tags":["业务口径","1 小时"]}]`

type TrinoQueryResourceGroupConfig struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	Concurrency       int      `json:"concurrency"`
	MaxRuntimeSeconds int      `json:"maxRuntimeSeconds"`
	CPUCores          int      `json:"cpuCores"`
	MemoryGB          int      `json:"memoryGb"`
	Tags              []string `json:"tags"`
}

func (c *Config) NormalizeTrinoQueryQueue() {
	if strings.TrimSpace(c.TrinoQueryResourceGroupsJSON) == "" {
		c.TrinoQueryResourceGroupsJSON = DefaultTrinoQueryResourceGroups
	}
	groups, ok := parseTrinoQueryResourceGroups(c.TrinoQueryResourceGroupsJSON)
	if !ok {
		groups = parseDefaultTrinoQueryResourceGroups()
	}
	if len(groups) == 0 {
		groups = parseDefaultTrinoQueryResourceGroups()
	}
	c.TrinoQueryResourceGroups = groups
	if strings.TrimSpace(c.TrinoQueryQueueDefaultGroup) == "" ||
		!hasTrinoQueryResourceGroup(groups, c.TrinoQueryQueueDefaultGroup) {
		c.TrinoQueryQueueDefaultGroup = groups[0].ID
	}
	if c.TrinoQueryQueueHistoryLimit <= 0 {
		c.TrinoQueryQueueHistoryLimit = 200
	}
}

func parseTrinoQueryResourceGroups(raw string) ([]TrinoQueryResourceGroupConfig, bool) {
	var groups []TrinoQueryResourceGroupConfig
	if err := json.Unmarshal([]byte(raw), &groups); err != nil {
		return nil, false
	}
	parsed := make([]TrinoQueryResourceGroupConfig, 0, len(groups))
	seen := map[string]struct{}{}
	for _, group := range groups {
		group.ID = strings.TrimSpace(group.ID)
		group.Name = strings.TrimSpace(group.Name)
		if group.ID == "" || group.Name == "" || group.Concurrency <= 0 {
			return nil, false
		}
		if _, exists := seen[group.ID]; exists {
			return nil, false
		}
		seen[group.ID] = struct{}{}
		if group.MaxRuntimeSeconds <= 0 {
			group.MaxRuntimeSeconds = 1800
		}
		parsed = append(parsed, group)
	}
	return parsed, true
}

func parseDefaultTrinoQueryResourceGroups() []TrinoQueryResourceGroupConfig {
	groups, _ := parseTrinoQueryResourceGroups(DefaultTrinoQueryResourceGroups)
	return groups
}

func hasTrinoQueryResourceGroup(groups []TrinoQueryResourceGroupConfig, id string) bool {
	for _, group := range groups {
		if group.ID == id {
			return true
		}
	}
	return false
}
