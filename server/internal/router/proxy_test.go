package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"baseswitch/internal/config"
	"baseswitch/internal/store"
)

func setupStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// addOnline 注册一个在线供应商，Key 加密入库，返回明文 Key 供上游断言
func addOnline(t *testing.T, st *store.Store, key, baseURL, model string) string {
	t.Helper()
	enc, err := st.Encrypt(key)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateProvider(store.Provider{
		Name: model, ProviderKey: model, BaseURL: baseURL,
		ModelID: model, APIKeyEnc: enc, Online: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func newHandler(st *store.Store) http.Handler {
	cfg := &config.Config{RouterPort: 0, RequestTimeout: 5}
	return NewServer(cfg, st).Handler()
}

func authedReq(t *testing.T, st *store.Store, method, path, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+st.RouterToken())
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestUnauthorizedRejected(t *testing.T) {
	st := setupStore(t)
	h := newHandler(st)

	// 无 token
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"x"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无 token 应 401，实际 %d", rec.Code)
	}
	// 错 token
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"x"}`))
	req.Header.Set("Authorization", "Bearer wrong")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("错 token 应 401，实际 %d", rec.Code)
	}
	// x-api-key 兼容形式应放行到下一步（模型不存在 → 404）
	req = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.Header.Set("x-api-key", st.RouterToken())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("x-api-key 鉴权应通过，实际 %d", rec.Code)
	}
}

func TestUnknownModelListsOnline(t *testing.T) {
	st := setupStore(t)
	addOnline(t, st, "demo-a", "http://127.0.0.1:1/v1", "kimi-k2")
	h := newHandler(st)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(t, st, http.MethodPost, "/v1/responses", `{"model":"gpt-5"}`))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("未知模型应 404，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "kimi-k2") {
		t.Fatal("404 响应应列出当前在线模型")
	}
}

func TestMissingModelField(t *testing.T) {
	st := setupStore(t)
	h := newHandler(st)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(t, st, http.MethodPost, "/v1/responses", `{"input":"hi"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺 model 字段应 400，实际 %d", rec.Code)
	}
}

func TestProxyInjectsRealKeyAndStripsV1(t *testing.T) {
	st := setupStore(t)

	var gotAuth, gotPath, gotBody string
	var hits int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		buf := make([]byte, r.ContentLength)
		r.Body.Read(buf)
		gotBody = string(buf)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"resp_1","status":"completed"}`)
	}))
	defer upstream.Close()

	realKey := addOnline(t, st, "demo-real-upstream-key", upstream.URL+"/v1", "kimi-k2")
	h := newHandler(st)

	body := `{"model":"kimi-k2","input":"你好"}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(t, st, http.MethodPost, "/v1/responses", body))

	if atomic.LoadInt32(&hits) != 1 {
		t.Fatal("上游应被调用一次")
	}
	if gotAuth != "Bearer "+realKey {
		t.Fatalf("上游应收到真实 Key，实际 %q", gotAuth)
	}
	// base_url 含 /v1，入站 /v1 前缀剥离后拼接应为 /v1/responses，
	// 而不是重复前缀的 /v1/v1/responses
	if gotPath != "/v1/responses" {
		t.Fatalf("路径拼接错误（出现前缀重复？），实际 %q", gotPath)
	}
	if gotBody != body {
		t.Fatalf("请求体应原样透传，实际 %q", gotBody)
	}
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "resp_1") {
		t.Fatalf("响应应透传，实际 %d %s", rec.Code, rec.Body.String())
	}
}

func TestProxyKeepsPathWhenBaseHasNoV1(t *testing.T) {
	st := setupStore(t)
	var gotPath string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		fmt.Fprint(w, `{}`)
	}))
	defer upstream.Close()
	addOnline(t, st, "demo-x", upstream.URL, "m1") // base 无 /v1

	h := newHandler(st)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(t, st, http.MethodPost, "/v1/responses", `{"model":"m1"}`))
	if gotPath != "/v1/responses" {
		t.Fatalf("base 无 /v1 时路径应保留完整，实际 %q", gotPath)
	}
}

func TestProxyForwardsUpstreamError(t *testing.T) {
	st := setupStore(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"bad key"}}`)
	}))
	defer upstream.Close()
	addOnline(t, st, "demo-bad", upstream.URL+"/v1", "m2")

	h := newHandler(st)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(t, st, http.MethodPost, "/v1/responses", `{"model":"m2"}`))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("上游 401 应透传，实际 %d", rec.Code)
	}
}

func TestModelsAggregatesOnlineOnly(t *testing.T) {
	st := setupStore(t)
	addOnline(t, st, "demo-a", "http://x/v1", "kimi-k2")
	addOnline(t, st, "demo-b", "http://y/v1", "deepseek-v3")
	// 一个离线供应商不应出现在列表
	enc, _ := st.Encrypt("demo-c")
	st.CreateProvider(store.Provider{Name: "off", ProviderKey: "off", ModelID: "off-model", APIKeyEnc: enc, Online: false})

	h := newHandler(st)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(t, st, http.MethodGet, "/v1/models", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("实际 %d", rec.Code)
	}
	var out struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Data) != 2 {
		t.Fatalf("应聚合 2 个在线模型，实际 %d", len(out.Data))
	}
	for _, m := range out.Data {
		if m.ID == "off-model" {
			t.Fatal("离线模型不应出现在聚合列表")
		}
	}
}

func TestOfflineProviderNotRouted(t *testing.T) {
	st := setupStore(t)
	enc, _ := st.Encrypt("demo-z")
	st.CreateProvider(store.Provider{
		Name: "off", ProviderKey: "off", BaseURL: "http://127.0.0.1:1/v1",
		ModelID: "m-off", APIKeyEnc: enc, Online: false,
	})
	h := newHandler(st)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(t, st, http.MethodPost, "/v1/responses", `{"model":"m-off"}`))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("离线供应商不应被路由，实际 %d", rec.Code)
	}
}

func TestHealthzNoAuth(t *testing.T) {
	st := setupStore(t)
	rec := httptest.NewRecorder()
	newHandler(st).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatal("healthz 无需鉴权")
	}
}

func TestSanitizeResponsesBody(t *testing.T) {
	// 无 call_id 的 function_call_output 应被转换为 user 消息，内容保留
	in := `{"model":"m","input":[` +
		`{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]},` +
		`{"type":"function_call_output","id":"fco_1","name":"goal_objective","namespace":"agent","output":"目标内容"},` +
		`{"type":"function_call","id":"fc_1","call_id":"call_1","name":"shell","arguments":"{}"},` +
		`{"type":"function_call_output","call_id":"call_1","output":"ok"}` +
		`]}`
	out := sanitizeResponsesBody([]byte(in))
	var req map[string]any
	if err := json.Unmarshal(out, &req); err != nil {
		t.Fatal(err)
	}
	items := req["input"].([]any)
	if len(items) != 4 {
		t.Fatalf("条目数变化: %d", len(items))
	}
	// 第 2 项被转换为消息
	m1 := items[1].(map[string]any)
	if m1["type"] != "message" || m1["role"] != "user" {
		t.Fatalf("未转换: %v", m1)
	}
	content := m1["content"].([]any)[0].(map[string]any)
	text := content["text"].(string)
	if !strings.Contains(text, "目标内容") || !strings.Contains(text, "goal_objective") {
		t.Fatalf("内容未保留: %q", text)
	}
	// 有 call_id 的项保持原样
	m3 := items[3].(map[string]any)
	if m3["type"] != "function_call_output" || m3["call_id"] != "call_1" {
		t.Fatalf("误改正常项: %v", m3)
	}
	// 无问题时原样返回
	same := `{"model":"m","input":[{"type":"message","role":"user","content":[]}]}`
	if string(sanitizeResponsesBody([]byte(same))) != same {
		t.Fatal("无问题请求被改动")
	}
	// 非法 JSON 原样返回
	bad := []byte("not json")
	if string(sanitizeResponsesBody(bad)) != "not json" {
		t.Fatal("非法 JSON 被改动")
	}
}
