package compact

import (
	"strings"
	"testing"
)

func TestSplitToolMetadataPrefix(t *testing.T) {
	raw := "[as_of=2026-07-04 10:00:00] [tool=GetStockInfo] [status=ok]\n**更新时间**: 2026-07-04\nbody line"
	meta, body := SplitMetadataPrefix(raw)
	if len(meta) != 2 {
		t.Fatalf("expected 2 meta lines, got %d: %v", len(meta), meta)
	}
	if !strings.Contains(body, "body line") {
		t.Fatalf("expected body preserved: %q", body)
	}

	compressed := CompressText(raw, 80)
	if !strings.HasPrefix(compressed, "[as_of=") {
		t.Fatalf("compress should preserve metadata prefix: %q", compressed)
	}
}
