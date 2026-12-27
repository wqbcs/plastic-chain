package model

import "testing"

func point(materials string) *RecoveryPoint {
	return &RecoveryPoint{Name: "p", AcceptedMaterials: materials}
}

func TestAcceptsMaterial(t *testing.T) {
	cases := []struct {
		name      string
		materials string
		material  string
		want      bool
	}{
		{"清单含该材质 → 收", "PET,HDPE,PP", "PP", true},
		{"小写入参也认", "PET,HDPE", "hdpe", true},
		{"清单不含该材质 → 不收", "PET,HDPE", "PP", false},
		{"中文逗号分隔也认", "PET，PP", "PP", true},
		{"带空格分隔也认", "PET PP HDPE", "HDPE", true},
		{"未登记清单 → 放行（未登记不等于不收）", "", "PP", true},
		{"未登记清单 + 任意材质 → 放行", "", "XYZ", true},
		{"材质为空 → 放行（信息不足不判断）", "PET", "", true},
		{"给的是 OTHER → 放行（无法判定）", "PET", "OTHER", true},
		{"给的是 MIXED → 放行（无法判定）", "PET", "MIXED", true},
		{"不在词汇表里 → 放行（不误伤未知新编码）", "PET", "PLA", true},
		{"清单里有但材质是另一确定编码 → 不收", "PS", "LDPE", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := point(c.materials).AcceptsMaterial(c.material); got != c.want {
				t.Fatalf("materials=%q material=%q want %v got %v", c.materials, c.material, c.want, got)
			}
		})
	}
}

func TestAcceptsMaterial_NilReceiver(t *testing.T) {
	var p *RecoveryPoint
	if p.AcceptsMaterial("PET") {
		t.Fatal("nil 点位不能被认为可接收")
	}
}

func TestMaterialKnown(t *testing.T) {
	for _, code := range []string{"PET", "HDPE", "PVC", "LDPE", "PP", "PS", "pet", " pp "} {
		if !MaterialKnown(code) {
			t.Fatalf("%q 应被认作确定材质", code)
		}
	}
	for _, code := range []string{"", "OTHER", "MIXED", "PLA", "塑料瓶"} {
		if MaterialKnown(code) {
			t.Fatalf("%q 不应被认作确定材质", code)
		}
	}
}
