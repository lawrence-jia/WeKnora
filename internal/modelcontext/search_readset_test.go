package modelcontext

import (
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func TestModelOutputAnnotatesAlreadyReturnedWithHandles(t *testing.T) {
	t.Parallel()
	reg := NewRegistry(true)

	call1 := &types.ToolResult{
		Success: true,
		Output:  "call 1",
		Data: map[string]interface{}{
			"display_type": "search_results",
			"mode":         "hybrid",
			"results": []map[string]interface{}{
				{
					"chunk_id":          "chunk-uuid-1111",
					"knowledge_id":      "doc-uuid-1111",
					"knowledge_base_id": "kb-uuid-1111",
					"knowledge_title":   "Doc 1",
					"content":           "first passage",
				},
			},
		},
	}
	out1 := reg.ModelToolResultForTool("search_knowledge", call1)
	if !strings.Contains(out1, "chunk://1") {
		t.Fatalf("call 1 must register chunk://1 handle: %q", out1)
	}

	call2 := &types.ToolResult{
		Success: true,
		Output:  "call 2",
		Data: map[string]interface{}{
			"display_type":               "search_results",
			"mode":                       "hybrid",
			"already_returned_chunk_ids": []string{"chunk-uuid-1111"},
			"results": []map[string]interface{}{
				{
					"chunk_id":          "chunk-uuid-2222",
					"knowledge_id":      "doc-uuid-2222",
					"knowledge_base_id": "kb-uuid-1111",
					"knowledge_title":   "Doc 2",
					"content":           "second passage",
				},
			},
		},
	}
	out2 := reg.ModelToolResultForTool("search_knowledge", call2)
	if !strings.Contains(out2, `<already_returned count="1" chunks="chunk://1">`) {
		t.Fatalf("call 2 must annotate already_returned with chunk://1 handle: %q", out2)
	}
	if strings.Contains(out2, "chunk-uuid-1111") {
		t.Fatalf("call 2 must not leak raw chunk UUID: %q", out2)
	}

	call3 := &types.ToolResult{
		Success: true,
		Output: "All 1 matching chunk(s) for \"q\" (mode=hybrid) were already returned in earlier search_knowledge calls: " +
			"chunk-uuid-1111. Reuse those passages (or call read_document on their chunk handles) or rephrase with different terms to find new evidence.",
		Data: map[string]interface{}{
			"display_type":               "search_results",
			"mode":                       "hybrid",
			"already_returned_chunk_ids": []string{"chunk-uuid-1111"},
			"results":                    []map[string]interface{}{},
		},
	}
	out3 := reg.ModelToolResultForTool("search_knowledge", call3)
	if !strings.Contains(out3, "chunk://1") || strings.Contains(out3, "chunk-uuid-1111") {
		t.Fatalf("empty call 3 must compact chunk-uuid-1111 to chunk://1: %q", out3)
	}
}
