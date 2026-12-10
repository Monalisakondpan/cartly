package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// chatReply wraps model content in a Groq/OpenAI chat-completions envelope.
func chatReply(content string) string {
	b, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{"message": map[string]string{"content": content}}},
	})
	return string(b)
}

// fakeLLM serves the given responses in order (repeating the last one) and
// counts how many requests it received.
func fakeLLM(t *testing.T, responses ...func(w http.ResponseWriter)) (*httptest.Server, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("missing auth header, got %q", got)
		}
		n := int(atomic.AddInt32(&calls, 1)) - 1
		if n >= len(responses) {
			n = len(responses) - 1
		}
		responses[n](w)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func ok(content string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(chatReply(content)))
	}
}

func status(code int) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(code)
		w.Write([]byte(`{"error":"x"}`))
	}
}

func testAgent(url string) *Agent {
	return &Agent{APIKey: "test-key", Endpoint: url, MaxRetries: 2, BaseDelay: time.Millisecond, Timeout: 5 * time.Second}
}

var catalog = []ProductSnapshot{
	{ID: "1", Name: "Mug", Description: "", Price: 12, StockQuantity: 2},
	{ID: "2", Name: "Lamp", Description: "A warm bedside lamp with a linen shade and dimmer.", Price: 0, StockQuantity: 40},
}

const goodOutput = `{"proposals":[
 {"product_id":"1","action_type":"RESTOCK_ALERT","reasoning":"Only 2 left","proposed_payload":{"recommended_add_stock":20}},
 {"product_id":"1","action_type":"UPDATE_DESCRIPTION","reasoning":"Empty description","proposed_payload":{"description":"A sturdy ceramic mug. Holds 350ml of coffee."}},
 {"product_id":"2","action_type":"PRICE_ADJUSTMENT","reasoning":"Price is zero","proposed_payload":{"price":29.99}}
]}`

func TestAudit_AcceptsValidProposals(t *testing.T) {
	srv, calls := fakeLLM(t, ok(goodOutput))
	res, err := testAgent(srv.URL).Audit(context.Background(), "Shop", catalog)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Proposals) != 3 || len(res.Rejected) != 0 {
		t.Fatalf("want 3 accepted 0 rejected, got %d/%d: %+v", len(res.Proposals), len(res.Rejected), res.Rejected)
	}
	if *calls != 1 || res.Attempts != 1 {
		t.Errorf("want 1 call, got %d (attempts %d)", *calls, res.Attempts)
	}
}

func TestAudit_EmptyCatalogSkipsLLM(t *testing.T) {
	srv, calls := fakeLLM(t, ok(goodOutput))
	res, err := testAgent(srv.URL).Audit(context.Background(), "Shop", nil)
	if err != nil || len(res.Proposals) != 0 || *calls != 0 {
		t.Fatalf("want no call and no proposals, got calls=%d res=%+v err=%v", *calls, res, err)
	}
}

func TestAudit_RetriesServerErrorThenSucceeds(t *testing.T) {
	srv, calls := fakeLLM(t, status(503), status(429), ok(goodOutput))
	res, err := testAgent(srv.URL).Audit(context.Background(), "Shop", catalog)
	if err != nil {
		t.Fatalf("expected success after retries, got %v", err)
	}
	if *calls != 3 || res.Attempts != 3 {
		t.Errorf("want 3 attempts, got calls=%d attempts=%d", *calls, res.Attempts)
	}
}

func TestAudit_RetriesMalformedJSON(t *testing.T) {
	srv, calls := fakeLLM(t, ok("Sure! Here are proposals: not json"), ok(goodOutput))
	res, err := testAgent(srv.URL).Audit(context.Background(), "Shop", catalog)
	if err != nil {
		t.Fatalf("expected recovery from malformed JSON, got %v", err)
	}
	if *calls != 2 || len(res.Proposals) != 3 {
		t.Errorf("want 2 calls and 3 proposals, got %d / %d", *calls, len(res.Proposals))
	}
}

func TestAudit_GivesUpAfterMaxRetries(t *testing.T) {
	srv, calls := fakeLLM(t, status(500))
	_, err := testAgent(srv.URL).Audit(context.Background(), "Shop", catalog)
	if err == nil {
		t.Fatal("expected error after exhausting retries")
	}
	if *calls != 3 {
		t.Errorf("want 1 attempt + 2 retries = 3 calls, got %d", *calls)
	}
}

func TestAudit_DoesNotRetryClientError(t *testing.T) {
	srv, calls := fakeLLM(t, status(401))
	_, err := testAgent(srv.URL).Audit(context.Background(), "Shop", catalog)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 error, got %v", err)
	}
	if *calls != 1 {
		t.Errorf("4xx must not be retried, got %d calls", *calls)
	}
}

func TestAudit_FiltersHallucinationsAndReportsThem(t *testing.T) {
	out := `{"proposals":[
	 {"product_id":"999","action_type":"RESTOCK_ALERT","reasoning":"ghost","proposed_payload":{"recommended_add_stock":5}},
	 {"product_id":"2","action_type":"RESTOCK_ALERT","reasoning":"wrong, stock is 40","proposed_payload":{"recommended_add_stock":5}},
	 {"product_id":"1","action_type":"DELETE_PRODUCT","reasoning":"not allowed","proposed_payload":{}},
	 {"product_id":"1","action_type":"RESTOCK_ALERT","reasoning":"ok","proposed_payload":{"recommended_add_stock":10}}
	]}`
	srv, _ := fakeLLM(t, ok(out))
	res, err := testAgent(srv.URL).Audit(context.Background(), "Shop", catalog)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 1 || res.Proposals[0].ProductID != "1" {
		t.Fatalf("want only the valid product-1 restock, got %+v", res.Proposals)
	}
	if len(res.Rejected) != 3 {
		t.Fatalf("want 3 rejections, got %+v", res.Rejected)
	}
}

func TestAudit_SendsJSONModeAndCatalog(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(chatReply(`{"proposals":[]}`)))
	}))
	defer srv.Close()

	if _, err := testAgent(srv.URL).Audit(context.Background(), "Shop", catalog); err != nil {
		t.Fatal(err)
	}
	rf, _ := body["response_format"].(map[string]any)
	if rf["type"] != "json_object" {
		t.Errorf("expected JSON mode, got %v", body["response_format"])
	}
	msgs, _ := body["messages"].([]any)
	if len(msgs) != 2 || !strings.Contains(msgs[1].(map[string]any)["content"].(string), `"Mug"`) {
		t.Errorf("user prompt should contain the catalog, got %v", msgs)
	}
}
