package provider

import (
	"fmt"
	"strings"
)

const (
	MigrationActionCreate      = "create"
	MigrationActionDuplicate   = "duplicate"
	MigrationActionSkip        = "skip"
	MigrationActionConflict    = "conflict"
	MigrationActionUnsupported = "unsupported"

	MigrationStrategyAppend       = "append"
	MigrationStrategySkipExisting = "skip_existing"
)

// MigrationRequest 描述一次同域名解析记录迁移请求。
// 迁移只复制解析记录到目标域名，不修改 NS，也不删除源记录。
type MigrationRequest struct {
	SourceAccountID  string   `json:"source_account_id"`
	SourceZoneID     string   `json:"source_zone_id"`
	SourceZoneName   string   `json:"source_zone_name"`
	TargetAccountID  string   `json:"target_account_id"`
	TargetZoneID     string   `json:"target_zone_id"`
	TargetZoneName   string   `json:"target_zone_name"`
	SelectedIDs      []string `json:"selected_ids,omitempty"`
	ConflictStrategy string   `json:"conflict_strategy,omitempty"`
}

type MigrationItem struct {
	SourceRecord Record   `json:"source_record"`
	TargetRecord *Record  `json:"target_record,omitempty"`
	Action       string   `json:"action"`
	CanMigrate   bool     `json:"can_migrate"`
	Reason       string   `json:"reason,omitempty"`
	Warnings     []string `json:"warnings,omitempty"`
}

type MigrationSummary struct {
	Total       int `json:"total"`
	Creatable   int `json:"creatable"`
	Duplicate   int `json:"duplicate"`
	Skipped     int `json:"skipped"`
	Unsupported int `json:"unsupported"`
	Conflict    int `json:"conflict"`
}

type MigrationPlan struct {
	Items   []MigrationItem  `json:"items"`
	Summary MigrationSummary `json:"summary"`
}

type MigrationItemResult struct {
	SourceRecordID string `json:"source_record_id"`
	Type           string `json:"type"`
	Name           string `json:"name"`
	Content        string `json:"content"`
	Action         string `json:"action"`
	Success        bool   `json:"success"`
	Message        string `json:"message,omitempty"`
	CreatedID      string `json:"created_id,omitempty"`
}

type MigrationResult struct {
	Items   []MigrationItemResult `json:"items"`
	Created int                   `json:"created"`
	Skipped int                   `json:"skipped"`
	Failed  int                   `json:"failed"`
}

func normalizeMigrationName(name, zoneName string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.TrimSuffix(n, ".")
	z := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(zoneName), "."))
	if n == "" || n == "@" || n == z {
		return "@"
	}
	if z != "" && strings.HasSuffix(n, "."+z) {
		return strings.TrimSuffix(n, "."+z)
	}
	return n
}

func normalizeMigrationContent(typ, content string) string {
	s := strings.TrimSpace(content)
	if typ != "TXT" {
		s = strings.ToLower(s)
	}
	switch typ {
	case "CNAME", "NS", "MX", "SRV", "ALIAS", "PTR", "HTTPS", "SVCB":
		s = strings.TrimSuffix(s, ".")
	}
	return s
}

func normalizeMigrationLine(line string) string {
	v := strings.ToLower(strings.TrimSpace(line))
	switch v {
	case "", "default", "默认", "0", "@":
		return ""
	default:
		return v
	}
}

func isDefaultMigrationLine(line string) bool {
	return normalizeMigrationLine(line) == ""
}

func migrationIdentity(typ, name, content, line string, priority int) string {
	return fmt.Sprintf("%s|%s|%s|%d|%s", typ, name, normalizeMigrationContent(typ, content), priority, normalizeMigrationLine(line))
}

func flattenLineInfos(nodes []LineInfo) []LineInfo {
	var out []LineInfo
	var walk func([]LineInfo)
	walk = func(list []LineInfo) {
		for _, node := range list {
			out = append(out, node)
			if len(node.Children) > 0 {
				walk(node.Children)
			}
		}
	}
	walk(nodes)
	return out
}

func lineValueMatches(value string, line LineInfo) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "" {
		return false
	}
	candidates := []string{line.ID, line.Key, line.Name, line.FullName}
	for _, c := range candidates {
		if v == strings.ToLower(strings.TrimSpace(c)) {
			return true
		}
	}
	return false
}

func findTargetLine(source Record, lines []LineInfo) (LineInfo, bool) {
	for _, value := range []string{source.Line, source.LineName} {
		for _, line := range lines {
			if lineValueMatches(value, line) {
				return line, true
			}
		}
	}
	return LineInfo{}, false
}

func normalizeMigrationTTL(ttl int, targetKey string, warnings *[]string) int {
	if ttl <= 0 {
		if targetKey == "cloudflare" {
			return 1
		}
		return 600
	}
	if ttl == 1 && targetKey != "cloudflare" {
		*warnings = append(*warnings, "自动 TTL 已转换为 600 秒")
		return 600
	}
	if targetKey == "cloudflare" && ttl > 1 && ttl < 60 {
		*warnings = append(*warnings, fmt.Sprintf("TTL %d 小于 Cloudflare 最小值，已调整为 60 秒", ttl))
		return 60
	}
	return ttl
}

func mapMigrationRecord(source Record, targetMeta ProviderMeta, targetLines []LineInfo, zoneName string) (*Record, []string, string) {
	typ := strings.ToUpper(strings.TrimSpace(source.Type))
	warnings := make([]string, 0)

	if typ == "" {
		return nil, warnings, "记录类型为空"
	}
	if typ == "SOA" {
		return nil, warnings, "SOA 记录由厂商自动管理，不迁移"
	}
	name := normalizeMigrationName(source.Name, zoneName)
	if typ == "NS" && name == "@" {
		return nil, warnings, "根域名 NS 记录由厂商自动管理，不迁移"
	}

	targetTypes := make(map[string]bool, len(targetMeta.RecordTypes))
	for _, t := range targetMeta.RecordTypes {
		targetTypes[strings.ToUpper(strings.TrimSpace(t))] = true
	}
	if !targetTypes[typ] {
		return nil, warnings, fmt.Sprintf("目标厂商不支持 %s 记录类型", typ)
	}

	target := &Record{
		Type:     typ,
		Name:     strings.TrimSpace(source.Name),
		Content:  strings.TrimSpace(source.Content),
		TTL:      normalizeMigrationTTL(source.TTL, targetMeta.Key, &warnings),
		Priority: source.Priority,
		Comment:  source.Comment,
	}

	if source.Proxied != nil {
		if *source.Proxied && !targetMeta.SupportsProxied {
			warnings = append(warnings, "目标厂商不支持代理状态，已关闭")
			target.Proxied = nil
		} else if !targetMeta.SupportsProxied {
			target.Proxied = nil
		} else if typ != "A" && typ != "AAAA" && typ != "CNAME" {
			target.Proxied = nil
		} else {
			v := *source.Proxied
			target.Proxied = &v
		}
	}

	if targetMeta.SupportsComments {
		target.Comment = strings.TrimSpace(source.Comment)
	} else if strings.TrimSpace(source.Comment) != "" {
		warnings = append(warnings, "目标厂商不支持备注，已忽略备注")
		target.Comment = ""
	}

	sourceLineLabel := strings.TrimSpace(source.LineName)
	if sourceLineLabel == "" {
		sourceLineLabel = strings.TrimSpace(source.Line)
	}
	if targetMeta.SupportsLines {
		if matched, ok := findTargetLine(source, targetLines); ok {
			target.Line = matched.ID
			target.LineName = matched.Name
		} else if !isDefaultMigrationLine(source.Line) || !isDefaultMigrationLine(source.LineName) {
			warnings = append(warnings, fmt.Sprintf("线路 %s 在目标厂商不存在，已回落到默认线路", sourceLineLabel))
			target.Line = ""
			target.LineName = ""
		} else {
			target.Line = ""
			target.LineName = ""
		}
	} else {
		if (!isDefaultMigrationLine(source.Line) || !isDefaultMigrationLine(source.LineName)) && sourceLineLabel != "" {
			warnings = append(warnings, fmt.Sprintf("目标厂商不支持解析线路，已忽略线路 %s", sourceLineLabel))
		}
		target.Line = ""
		target.LineName = ""
	}

	return target, warnings, ""
}

// BuildMigrationPlan 生成只读迁移预览；不会调用任何写入 API。
func BuildMigrationPlan(targetMeta ProviderMeta, sourceRecords, targetRecords []Record, targetLines []LineInfo, zoneName string, selectedIDs []string, conflictStrategy string) MigrationPlan {
	plan := MigrationPlan{Items: make([]MigrationItem, 0)}
	if conflictStrategy != MigrationStrategySkipExisting {
		conflictStrategy = MigrationStrategyAppend
	}

	selected := map[string]bool{}
	for _, id := range selectedIDs {
		if id != "" {
			selected[id] = true
		}
	}

	lines := flattenLineInfos(targetLines)
	targetByName := map[string][]Record{}
	targetIdentities := map[string]bool{}
	for _, rec := range targetRecords {
		typ := strings.ToUpper(strings.TrimSpace(rec.Type))
		name := normalizeMigrationName(rec.Name, zoneName)
		targetByName[name] = append(targetByName[name], rec)
		targetIdentities[migrationIdentity(typ, name, rec.Content, rec.Line, rec.Priority)] = true
	}

	plannedByName := map[string][]Record{}
	plannedIdentities := map[string]bool{}

	for _, source := range sourceRecords {
		if len(selected) > 0 && !selected[source.ID] {
			continue
		}
		item := MigrationItem{SourceRecord: source}
		typ := strings.ToUpper(strings.TrimSpace(source.Type))
		name := normalizeMigrationName(source.Name, zoneName)

		target, warnings, mapErr := mapMigrationRecord(source, targetMeta, lines, zoneName)
		if mapErr != "" {
			action := MigrationActionUnsupported
			if typ == "SOA" || (typ == "NS" && name == "@") {
				action = MigrationActionSkip
			}
			item.Action = action
			item.Reason = mapErr
			plan.Items = append(plan.Items, item)
			continue
		}
		item.TargetRecord = target
		item.Warnings = warnings
		if len(warnings) > 0 {
			item.Reason = strings.Join(warnings, "；")
		}

		idKey := migrationIdentity(typ, name, target.Content, target.Line, target.Priority)
		if targetIdentities[idKey] {
			item.Action = MigrationActionDuplicate
			item.Reason = "目标域名已存在相同记录，跳过"
			plan.Items = append(plan.Items, item)
			continue
		}
		if plannedIdentities[idKey] {
			item.Action = MigrationActionDuplicate
			item.Reason = "源记录中存在重复记录，跳过"
			plan.Items = append(plan.Items, item)
			continue
		}

		if conflictStrategy == MigrationStrategySkipExisting {
			existsSameType := false
			for _, existing := range targetByName[name] {
				if strings.ToUpper(strings.TrimSpace(existing.Type)) == typ {
					existsSameType = true
					break
				}
			}
			if existsSameType {
				item.Action = MigrationActionSkip
				item.Reason = "目标域名已存在同名同类型记录，按策略跳过"
				plan.Items = append(plan.Items, item)
				continue
			}
		}

		conflict := ""
		if typ == "CNAME" {
			for _, existing := range targetByName[name] {
				existingType := strings.ToUpper(strings.TrimSpace(existing.Type))
				if existingType != "CNAME" {
					conflict = fmt.Sprintf("目标主机已存在 %s 记录，无法创建 CNAME", existingType)
					break
				}
				existingID := migrationIdentity(existingType, name, existing.Content, existing.Line, existing.Priority)
				if existingID != idKey {
					conflict = "目标已存在不同的 CNAME 记录"
					break
				}
			}
			if conflict == "" {
				for _, planned := range plannedByName[name] {
					if strings.ToUpper(strings.TrimSpace(planned.Type)) != "CNAME" {
						conflict = "源记录中存在同主机其他类型记录，无法创建 CNAME"
						break
					}
				}
			}
		} else {
			for _, existing := range targetByName[name] {
				if strings.ToUpper(strings.TrimSpace(existing.Type)) == "CNAME" {
					conflict = "目标主机已存在 CNAME 记录，无法创建其他类型记录"
					break
				}
			}
			if conflict == "" {
				for _, planned := range plannedByName[name] {
					if strings.ToUpper(strings.TrimSpace(planned.Type)) == "CNAME" {
						conflict = "源记录中存在同主机 CNAME 记录，无法创建其他类型记录"
						break
					}
				}
			}
		}
		if conflict != "" {
			item.Action = MigrationActionConflict
			item.Reason = conflict
			plan.Items = append(plan.Items, item)
			continue
		}

		if conflictStrategy == MigrationStrategyAppend {
			for _, existing := range targetByName[name] {
				if strings.ToUpper(strings.TrimSpace(existing.Type)) == typ {
					item.Warnings = append(item.Warnings, "目标已有同名同类型记录，将追加")
					break
				}
			}
		}

		item.Action = MigrationActionCreate
		item.CanMigrate = true
		if len(item.Warnings) > 0 {
			item.Reason = strings.Join(item.Warnings, "；")
		}
		plannedByName[name] = append(plannedByName[name], *target)
		plannedIdentities[idKey] = true
		plan.Items = append(plan.Items, item)
	}

	for _, item := range plan.Items {
		plan.Summary.Total++
		switch item.Action {
		case MigrationActionCreate:
			plan.Summary.Creatable++
		case MigrationActionDuplicate:
			plan.Summary.Duplicate++
		case MigrationActionSkip:
			plan.Summary.Skipped++
		case MigrationActionConflict:
			plan.Summary.Conflict++
		case MigrationActionUnsupported:
			plan.Summary.Unsupported++
		}
	}
	return plan
}
