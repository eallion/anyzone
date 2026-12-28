package provider

import "testing"

func boolPtr(v bool) *bool { return &v }

func TestBuildMigrationPlanMappingConflictsAndSelection(t *testing.T) {
	targetMeta, ok := GetProviderMeta("aliyun")
	if !ok {
		t.Fatal("missing aliyun meta")
	}
	sourceRecords := []Record{
		{ID: "1", Type: "A", Name: "@", Content: "1.1.1.1", TTL: 1, Comment: "apex", Proxied: boolPtr(true)},
		{ID: "2", Type: "A", Name: "www", Content: "2.2.2.2", TTL: 600, Line: "default", LineName: "默认"},
		{ID: "3", Type: "HTTPS", Name: "secure", Content: "1.1.1.1", TTL: 600},
		{ID: "4", Type: "NS", Name: "@", Content: "ns1.cloudflare.com", TTL: 86400},
		{ID: "5", Type: "CNAME", Name: "blog", Content: "target.example.com", TTL: 600},
		{ID: "6", Type: "CNAME", Name: "conflict", Content: "target.example.com", TTL: 600},
	}
	targetRecords := []Record{
		{ID: "t1", Type: "A", Name: "www", Content: "2.2.2.2", TTL: 600, Line: "default"},
		{ID: "t2", Type: "A", Name: "conflict", Content: "9.9.9.9", TTL: 600},
	}
	targetLines := []LineInfo{{ID: "default", Name: "默认"}}

	plan := BuildMigrationPlan(targetMeta, sourceRecords, targetRecords, targetLines, "example.com", nil, MigrationStrategyAppend)
	byID := map[string]MigrationItem{}
	for _, item := range plan.Items {
		byID[item.SourceRecord.ID] = item
	}

	apex := byID["1"]
	if apex.Action != MigrationActionCreate || !apex.CanMigrate {
		t.Fatalf("apex action = %s, want create", apex.Action)
	}
	if apex.TargetRecord == nil || apex.TargetRecord.TTL != 600 {
		t.Fatalf("apex TTL mapping wrong: %+v", apex.TargetRecord)
	}
	if apex.TargetRecord.Proxied != nil {
		t.Fatal("proxied should be cleared for target without proxied support")
	}
	if apex.TargetRecord.Comment != "apex" {
		t.Fatalf("comment should be preserved, got %q", apex.TargetRecord.Comment)
	}
	if byID["2"].Action != MigrationActionDuplicate {
		t.Fatalf("www action = %s, want duplicate", byID["2"].Action)
	}
	if byID["3"].Action != MigrationActionUnsupported {
		t.Fatalf("HTTPS action = %s, want unsupported", byID["3"].Action)
	}
	if byID["4"].Action != MigrationActionSkip {
		t.Fatalf("apex NS action = %s, want skip", byID["4"].Action)
	}
	if byID["5"].Action != MigrationActionCreate {
		t.Fatalf("blog CNAME action = %s, want create", byID["5"].Action)
	}
	if byID["6"].Action != MigrationActionConflict {
		t.Fatalf("conflict CNAME action = %s, want conflict", byID["6"].Action)
	}
	if plan.Summary.Total != 6 || plan.Summary.Creatable != 2 || plan.Summary.Duplicate != 1 || plan.Summary.Unsupported != 1 || plan.Summary.Skipped != 1 || plan.Summary.Conflict != 1 {
		t.Fatalf("unexpected summary: %+v", plan.Summary)
	}

	selected := BuildMigrationPlan(targetMeta, sourceRecords, targetRecords, targetLines, "example.com", []string{"1", "3"}, MigrationStrategyAppend)
	if len(selected.Items) != 2 || selected.Summary.Creatable != 1 || selected.Summary.Unsupported != 1 {
		t.Fatalf("selected plan wrong: %+v", selected.Summary)
	}
}

func TestBuildMigrationPlanSkipExistingAndLineFallback(t *testing.T) {
	targetMeta, ok := GetProviderMeta("cloudflare")
	if !ok {
		t.Fatal("missing cloudflare meta")
	}
	sourceRecords := []Record{
		{ID: "1", Type: "A", Name: "www", Content: "1.1.1.1", TTL: 600, Line: "telecom", LineName: "电信"},
		{ID: "2", Type: "A", Name: "api", Content: "2.2.2.2", TTL: 600, Line: "default", LineName: "默认"},
	}
	targetRecords := []Record{
		{ID: "t1", Type: "A", Name: "api", Content: "9.9.9.9", TTL: 600},
	}

	plan := BuildMigrationPlan(targetMeta, sourceRecords, targetRecords, nil, "example.com", nil, MigrationStrategySkipExisting)
	byID := map[string]MigrationItem{}
	for _, item := range plan.Items {
		byID[item.SourceRecord.ID] = item
	}
	if byID["1"].Action != MigrationActionCreate {
		t.Fatalf("www action = %s, want create", byID["1"].Action)
	}
	if len(byID["1"].Warnings) == 0 {
		t.Fatal("expected warning for dropped source line")
	}
	if byID["2"].Action != MigrationActionSkip {
		t.Fatalf("api action = %s, want skip", byID["2"].Action)
	}
}
