package localapi

import "testing"

// propInt 用 0 表示"该方向不设边界"，不能把 0 写进 JSON Schema 的 maximum：
// 否则 propInt(desc, 0, 1, 0) 会产生 minimum=1 且 maximum=0 的矛盾约束，
// MCP 客户端按 schema 校验时会拒绝所有合法的 ID。
func TestPropIntZeroMeansNoBound(t *testing.T) {
	p := propInt("模板 ID", 0, 1, 0)
	if p["minimum"] != 1 {
		t.Fatalf("minimum should be 1: %#v", p)
	}
	if _, ok := p["maximum"]; ok {
		t.Fatalf("maximum=0 must be omitted: %#v", p)
	}

	p = propInt("每页条数", 20, 1, 100)
	if p["minimum"] != 1 || p["maximum"] != 100 || p["default"] != 20 {
		t.Fatalf("bounded schema wrong: %#v", p)
	}
}
