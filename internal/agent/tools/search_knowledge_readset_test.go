package tools

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

func newReadSetTestTool(results []*types.SearchResult) *SearchKnowledgeTool {
	svc := &stubKnowledgeBaseService{results: results}
	targets := types.SearchTargets{{
		Type:            types.SearchTargetTypeKnowledgeBase,
		KnowledgeBaseID: "kb-1",
		TenantID:        1,
	}}
	return NewSearchKnowledgeTool(svc, nil, nil, targets, nil, nil)
}

func resultChunkIDs(t *testing.T, res *types.ToolResult) []string {
	t.Helper()
	rows, _ := res.Data["results"].([]map[string]interface{})
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if id, _ := row["chunk_id"].(string); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func TestSearchKnowledgeReadSetDeduplicatesPartialOverlapAcrossRounds(t *testing.T) {
	t.Parallel()
	svc := &stubKnowledgeBaseService{
		results: []*types.SearchResult{
			{ID: "chunk-1", Content: "alpha body", KnowledgeID: "doc-1", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 1", Score: 0.9},
			{ID: "chunk-2", Content: "beta body", KnowledgeID: "doc-2", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 2", Score: 0.8},
		},
	}
	targets := types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "kb-1", TenantID: 1}}
	tool := NewSearchKnowledgeTool(svc, nil, nil, targets, nil, nil)

	res1, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"first query","mode":"semantic"}`))
	if err != nil || !res1.Success {
		t.Fatalf("call 1 failed: res=%+v err=%v", res1, err)
	}
	if ids := resultChunkIDs(t, res1); len(ids) != 2 || ids[0] != "chunk-1" || ids[1] != "chunk-2" {
		t.Fatalf("call 1 chunk IDs = %v, want [chunk-1 chunk-2]", ids)
	}
	if _, exists := res1.Data["already_returned_chunk_ids"]; exists {
		t.Fatalf("call 1 must not report already_returned_chunk_ids: %+v", res1.Data)
	}

	svc.results = []*types.SearchResult{
		{ID: "chunk-1", Content: "alpha body", KnowledgeID: "doc-1", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 1", Score: 0.95},
		{ID: "chunk-2", Content: "beta body", KnowledgeID: "doc-2", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 2", Score: 0.85},
		{ID: "chunk-3", Content: "gamma body", KnowledgeID: "doc-3", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 3", Score: 0.75},
	}

	res2, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"second query","mode":"semantic"}`))
	if err != nil || !res2.Success {
		t.Fatalf("call 2 failed: res=%+v err=%v", res2, err)
	}
	if ids := resultChunkIDs(t, res2); len(ids) != 1 || ids[0] != "chunk-3" {
		t.Fatalf("call 2 chunk IDs = %v, want [chunk-3]", ids)
	}
	already, _ := res2.Data["already_returned_chunk_ids"].([]string)
	if len(already) != 2 || already[0] != "chunk-1" || already[1] != "chunk-2" {
		t.Fatalf("already_returned_chunk_ids = %v, want [chunk-1 chunk-2]", already)
	}
	if got := res2.Data["already_returned_count"]; got != 2 {
		t.Fatalf("already_returned_count = %v, want 2", got)
	}
}

func TestSearchKnowledgeReadSetReportsAllAlreadyReturned(t *testing.T) {
	t.Parallel()
	tool := newReadSetTestTool([]*types.SearchResult{
		{ID: "chunk-1", Content: "alpha body", KnowledgeID: "doc-1", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 1", Score: 0.9},
		{ID: "chunk-2", Content: "beta body", KnowledgeID: "doc-2", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 2", Score: 0.8},
	})

	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"first query","mode":"semantic"}`)); err != nil {
		t.Fatalf("call 1 error: %v", err)
	}

	res2, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"rephrased query","mode":"semantic"}`))
	if err != nil || !res2.Success {
		t.Fatalf("call 2 failed: res=%+v err=%v", res2, err)
	}
	if got := res2.Data["count"]; got != 0 {
		t.Fatalf("count = %v, want 0", got)
	}
	if strings.Contains(res2.Output, "No matching chunks") {
		t.Fatalf("empty statement must not claim no matching chunks when all were already returned: %q", res2.Output)
	}
	for _, want := range []string{"already returned in earlier search_knowledge calls", "chunk-1", "chunk-2"} {
		if !strings.Contains(res2.Output, want) {
			t.Fatalf("call 2 output missing %q: %q", want, res2.Output)
		}
	}
}

func TestSearchKnowledgeReadSetDoesNotMarkBudgetOmittedChunks(t *testing.T) {
	t.Parallel()
	longBody := strings.Repeat("word ", 600)
	tool := newReadSetTestTool([]*types.SearchResult{
		{ID: "chunk-1", Content: "short first chunk", KnowledgeID: "doc-1", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 1", Score: 0.9},
		{ID: "chunk-2", Content: longBody, KnowledgeID: "doc-2", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 2", Score: 0.8},
	})

	tightCtx := WithOutputBudget(context.Background(), 1200)
	res1, err := tool.Execute(tightCtx, json.RawMessage(`{"query":"query one","mode":"semantic"}`))
	if err != nil || !res1.Success {
		t.Fatalf("call 1 failed: res=%+v err=%v", res1, err)
	}
	if omitted, _ := res1.Data["omitted_for_budget"].(int); omitted != 1 {
		t.Fatalf("expected 1 omitted chunk in call 1, got %v", res1.Data["omitted_for_budget"])
	}

	wideCtx := WithOutputBudget(context.Background(), 50000)
	res2, err := tool.Execute(wideCtx, json.RawMessage(`{"query":"query two","mode":"semantic"}`))
	if err != nil || !res2.Success {
		t.Fatalf("call 2 failed: res=%+v err=%v", res2, err)
	}
	if ids := resultChunkIDs(t, res2); len(ids) != 1 || ids[0] != "chunk-2" {
		t.Fatalf("budget-omitted chunk-2 must still be returned in call 2, got %v", ids)
	}
}

func TestSearchKnowledgePatternFilterSkipsReadSet(t *testing.T) {
	t.Parallel()
	tool := newReadSetTestTool([]*types.SearchResult{
		{ID: "chunk-1", Content: "needle in alpha", KnowledgeID: "doc-1", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 1", Score: 0.9},
	}).WithPatternFilter(regexp.MustCompile(`needle`))

	res1, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"needle","mode":"keyword"}`))
	if err != nil || !res1.Success || len(resultChunkIDs(t, res1)) != 1 {
		t.Fatalf("call 1 unexpected: res=%+v err=%v", res1, err)
	}
	res2, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"needle","mode":"keyword"}`))
	if err != nil || !res2.Success || len(resultChunkIDs(t, res2)) != 1 {
		t.Fatalf("patternFilter must not suppress repeats in call 2: res=%+v err=%v", res2, err)
	}
}

func TestSearchKnowledgeReadSetConcurrentExecute(t *testing.T) {
	t.Parallel()
	tool := newReadSetTestTool([]*types.SearchResult{
		{ID: "chunk-1", Content: "alpha", KnowledgeID: "doc-1", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 1", Score: 0.9},
		{ID: "chunk-2", Content: "beta", KnowledgeID: "doc-2", KnowledgeBaseID: "kb-1", KnowledgeTitle: "Doc 2", Score: 0.8},
	})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"concurrent","mode":"semantic"}`))
			if err != nil || !res.Success {
				t.Errorf("concurrent Execute failed: res=%+v err=%v", res, err)
			}
		}()
	}
	wg.Wait()
}
