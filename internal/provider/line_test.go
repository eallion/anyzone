package provider

import "testing"

func TestConvertTencentLineCategoryTree(t *testing.T) {
	nodes := convertTencentLineCategory([]tcLineCategoryItem{
		{Grade: "DP_FREE", LineId: "0", LineName: "默认", Useful: true},
		{Grade: "DP_ULTRA", LineId: "10=0", LineName: "电信", Useful: true, SubGroup: []tcLineCategoryItem{
			{Grade: "DP_ULTRA", LineId: "10=0", LineName: "电信", Useful: true},
			{Grade: "DP_ULTRA", LineId: "20=2", LineName: "北京电信", Useful: true},
			{Grade: "DP_ULTRA", LineId: "20=3", LineName: "北京联通", Useful: false},
		}},
		{Grade: "DP_ULTRA", LineId: "", LineName: "线路分组", Useful: true},
	}, "")
	if len(nodes) != 2 {
		t.Fatalf("expected 2 roots, got %d: %+v", len(nodes), nodes)
	}
	telecom := nodes[1]
	if telecom.ID != "电信" || telecom.Name != "电信" {
		t.Fatalf("unexpected telecom node: %+v", telecom)
	}
	if len(telecom.Children) != 1 || telecom.Children[0].ID != "北京电信" {
		t.Fatalf("unexpected telecom children: %+v", telecom.Children)
	}
	if nodes[0].ID != "默认" {
		t.Fatalf("unexpected default node: %+v", nodes[0])
	}
}

func TestConvertDNSPodLineCategoryTree(t *testing.T) {
	nodes := convertDNSPodLineCategory([]dpLineCategoryItem{
		{LineName: "默认", LineID: "0", Useful: true},
		{LineName: "电信", LineID: "10=0", Useful: true, SubGroup: []dpLineCategoryItem{
			{LineName: "电信", LineID: "10=0", Useful: true},
			{LineName: "北京电信", LineID: "20=2", Useful: false},
			{LineName: "上海电信", LineID: "20=4", Useful: true},
		}},
		{LineName: "线路分组", LineID: "", Useful: true},
	}, "")
	if len(nodes) != 2 {
		t.Fatalf("expected 2 roots, got %d: %+v", len(nodes), nodes)
	}
	children := nodes[1].Children
	if len(children) != 1 || children[0].ID != "上海电信" {
		t.Fatalf("expected only useful Shanghai telecom child, got %+v", children)
	}
}
