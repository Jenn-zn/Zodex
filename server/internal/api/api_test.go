package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseswitch/internal/config"
	"baseswitch/internal/core"
	"baseswitch/internal/store"
)

// setup 每个用例独立的 CodexHome / DataDir / WebDir
func setup(t *testing.T) (*Server, *store.Store, http.Handler) {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	webDir := filepath.Join(root, "web")
	os.MkdirAll(webDir, 0o755)
	os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html>spa</html>"), 0o644)
	cfg := &config.Config{
		Port: 0, RouterPort: 8421,
		CodexHome: filepath.Join(root, "codex"),
		DataDir:   filepath.Join(root, "data"),
		WebDir:    webDir, RequestTimeout: 3,
	}
	os.MkdirAll(cfg.CodexHome, 0o755)
	s := NewServer(cfg, st)
	return s, st, s.Handler()
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func validProviderJSON() string {
	return `{"name":"Moonshot","providerKey":"moonshot","baseUrl":"https://api.moonshot.cn/v1","modelId":"kimi-k2","apiKey":"demo-test-12345678"}`
}

func createOK(t *testing.T, h http.Handler, body string) map[string]any {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/providers", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("创建供应商失败 %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func TestCreateProviderValidation(t *testing.T) {
	_, _, h := setup(t)
	cases := []struct {
		name string
		body string
	}{
		{"空名称", `{"name":"","providerKey":"abc","baseUrl":"https://x/v1","modelId":"m","apiKey":"demo-12345678"}`},
		{"表名数字开头", `{"name":"A","providerKey":"1abc","baseUrl":"https://x/v1","modelId":"m","apiKey":"demo-12345678"}`},
		{"表名含下划线", `{"name":"A","providerKey":"my_api","baseUrl":"https://x/v1","modelId":"m","apiKey":"demo-12345678"}`},
		{"保留字openai", `{"name":"A","providerKey":"openai","baseUrl":"https://x/v1","modelId":"m","apiKey":"demo-12345678"}`},
		{"保留字router", `{"name":"A","providerKey":"baseswitch-router","baseUrl":"https://x/v1","modelId":"m","apiKey":"demo-12345678"}`},
		{"URL无协议", `{"name":"A","providerKey":"abc","baseUrl":"api.x.com/v1","modelId":"m","apiKey":"demo-12345678"}`},
		{"URL含空格", `{"name":"A","providerKey":"abc","baseUrl":"https://api.x.com /v1","modelId":"m","apiKey":"demo-12345678"}`},
		{"空模型", `{"name":"A","providerKey":"abc","baseUrl":"https://x/v1","modelId":"","apiKey":"demo-12345678"}`},
		{"空Key", `{"name":"A","providerKey":"abc","baseUrl":"https://x/v1","modelId":"m","apiKey":""}`},
		{"弱Key", `{"name":"A","providerKey":"abc","baseUrl":"https://x/v1","modelId":"m","apiKey":"demo-1"}`},
	}
	for _, c := range cases {
		rec := do(t, h, http.MethodPost, "/api/providers", c.body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: 应 422，实际 %d (%s)", c.name, rec.Code, rec.Body.String())
		}
	}
}

func TestCreateProviderDuplicateKey409(t *testing.T) {
	_, _, h := setup(t)
	createOK(t, h, validProviderJSON())
	rec := do(t, h, http.MethodPost, "/api/providers", validProviderJSON())
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复 providerKey 应 409，实际 %d", rec.Code)
	}
}

// 大小写混合表名（如 OpenAI）应放行：TOML 表名区分大小写，与内建 openai 不冲突
func TestCreateProviderMixedCaseKeyOK(t *testing.T) {
	_, _, h := setup(t)
	out := createOK(t, h, `{"name":"OpenAI 官方","providerKey":"OpenAI","baseUrl":"https://api.openai.com/v1","modelId":"gpt-5","apiKey":"demo-openai-12345678"}`)
	if out["providerKey"] != "OpenAI" {
		t.Fatalf("混合大小写表名应原样保存，实际 %v", out["providerKey"])
	}
}

func TestProviderKeyNeverLeaks(t *testing.T) {
	_, _, h := setup(t)
	out := createOK(t, h, validProviderJSON())
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "demo-test-12345678") {
		t.Fatal("创建响应泄漏了明文 Key")
	}
	if !strings.Contains(out["maskedKey"].(string), "····") {
		t.Fatal("maskedKey 应打码")
	}
	// 列表同样不泄漏
	rec := do(t, h, http.MethodGet, "/api/providers", "")
	if strings.Contains(rec.Body.String(), "demo-test-12345678") {
		t.Fatal("列表响应泄漏了明文 Key")
	}
}

func TestDeleteOnlineProviderConflict(t *testing.T) {
	_, _, h := setup(t)
	out := createOK(t, h, validProviderJSON())
	id := out["id"].(string)

	// 上线后禁止删除
	rec := do(t, h, http.MethodPost, "/api/providers/"+id+"/online", `{"online":true}`)
	if rec.Code != http.StatusOK {
		t.Fatal("上线失败")
	}
	rec = do(t, h, http.MethodDelete, "/api/providers/"+id, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("在线供应商删除应 409，实际 %d", rec.Code)
	}
	// 下线后可删
	do(t, h, http.MethodPost, "/api/providers/"+id+"/online", `{"online":false}`)
	rec = do(t, h, http.MethodDelete, "/api/providers/"+id, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("下线后删除应 204，实际 %d", rec.Code)
	}
}

func TestUpdateProviderKeyRename(t *testing.T) {
	_, _, h := setup(t)
	a := createOK(t, h, validProviderJSON()) // moonshot
	b := createOK(t, h, `{"name":"B","providerKey":"beta","baseUrl":"https://b/v1","modelId":"m2","apiKey":"demo-beta-12345678"}`)
	idA, idB := a["id"].(string), b["id"].(string)

	// 改成不重名的新表名：允许
	rec := do(t, h, http.MethodPut, "/api/providers/"+idA, `{"name":"Moonshot","providerKey":"moonshot-v2","baseUrl":"https://api.moonshot.cn/v1","modelId":"kimi-k2","apiKey":""}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("改表名应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["providerKey"] != "moonshot-v2" {
		t.Fatalf("表名应已更新，实际 %v", out["providerKey"])
	}

	// 改成与其它供应商重名：409
	rec = do(t, h, http.MethodPut, "/api/providers/"+idB, `{"name":"B","providerKey":"moonshot-v2","baseUrl":"https://b/v1","modelId":"m2","apiKey":""}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重名表名应 409，实际 %d", rec.Code)
	}

	// 改成非法格式：422
	rec = do(t, h, http.MethodPut, "/api/providers/"+idB, `{"name":"B","providerKey":"bad_key","baseUrl":"https://b/v1","modelId":"m2","apiKey":""}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("非法表名应 422，实际 %d", rec.Code)
	}
}

func TestApplyRouterEndToEnd(t *testing.T) {
	s, st, h := setup(t)

	// 无在线基模 → 422
	rec := do(t, h, http.MethodPost, "/api/router/apply", "{}")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("无在线基模应 422，实际 %d", rec.Code)
	}

	// 造一个在线基模 + 一份带 MCP 段的既有 config.toml
	out := createOK(t, h, validProviderJSON())
	do(t, h, http.MethodPost, "/api/providers/"+out["id"].(string)+"/online", `{"online":true}`)
	orig := "# 我的配置\n[mcp_servers.fs]\ncommand = \"npx\"\n"
	os.WriteFile(s.files.Config, []byte(orig), 0o600)

	rec = do(t, h, http.MethodPost, "/api/router/apply", "{}")
	if rec.Code != http.StatusOK {
		t.Fatalf("apply 失败 %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["backupId"] == "" {
		t.Fatal("apply 应返回备份 ID")
	}

	// config.toml 被改写且保留原内容
	raw, _ := os.ReadFile(s.files.Config)
	content := string(raw)
	if !strings.Contains(content, "baseswitch-router") || !strings.Contains(content, "mcp_servers.fs") || !strings.Contains(content, "# 我的配置") {
		t.Fatal("改写结果应含 router 表且保留用户配置")
	}
	catalogPath := core.CatalogPathFromTOML(content)
	if catalogPath == "" || !filepath.IsAbs(catalogPath) {
		t.Fatalf("首次应用应自动配置模型目录路径: %q", catalogPath)
	}
	catalogRaw, err := os.ReadFile(catalogPath)
	if err != nil {
		t.Fatalf("模型目录应自动生成: %v", err)
	}
	var catalog map[string]any
	if err := json.Unmarshal(catalogRaw, &catalog); err != nil {
		t.Fatal(err)
	}
	models := catalog["models"].([]any)
	if len(models) != 1 || models[0].(map[string]any)["slug"] != "kimi-k2" || models[0].(map[string]any)["visibility"] != "list" {
		t.Fatalf("在线模型应加入可见目录: %v", models)
	}
	// auth.json 写入 router token
	authRaw, _ := os.ReadFile(s.files.Auth)
	if !strings.Contains(string(authRaw), st.RouterToken()) {
		t.Fatal("auth.json 应写入 router token")
	}
	// status 反映已应用
	rec = do(t, h, http.MethodGet, "/api/status", "")
	var stResp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &stResp)
	if stResp["routerApplied"] != true || stResp["onlineCount"].(float64) != 1 {
		t.Fatalf("status 异常: %v", stResp)
	}
	// 备份可预览且 Key 打码
	rec = do(t, h, http.MethodGet, "/api/backups", "")
	if !strings.Contains(rec.Body.String(), "configPreview") {
		t.Fatal("备份列表应含预览")
	}
}

func TestApplyRouterCorruptedTOML(t *testing.T) {
	s, _, h := setup(t)
	out := createOK(t, h, validProviderJSON())
	do(t, h, http.MethodPost, "/api/providers/"+out["id"].(string)+"/online", `{"online":true}`)
	os.WriteFile(s.files.Config, []byte("[[[ 不是合法 toml"), 0o600)
	rec := do(t, h, http.MethodPost, "/api/router/apply", "{}")
	if rec.Code != http.StatusConflict {
		t.Fatalf("损坏的 TOML 应 409，实际 %d", rec.Code)
	}
}

func TestAuthzToken(t *testing.T) {
	// 构造带访问令牌的 Server：无 token 401，带 token 200
	cfg := &config.Config{Token: "secret-token", RequestTimeout: 3, CodexHome: t.TempDir(), WebDir: t.TempDir()}
	st2, _ := store.Open(t.TempDir())
	h2 := NewServer(cfg, st2).Handler()

	rec := do(t, h2, http.MethodGet, "/api/status", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无 token 应 401，实际 %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	h2.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("带 token 应 200，实际 %d", rec.Code)
	}
}

func TestImportLive(t *testing.T) {
	s, _, h := setup(t)
	os.WriteFile(s.files.Config, []byte(
		"model_provider = \"myapi\"\nmodel = \"my-model\"\n\n[model_providers.myapi]\nbase_url = \"https://api.example.com/v1\"\n"), 0o600)
	os.WriteFile(s.files.Auth, []byte(`{"OPENAI_API_KEY":"demo-live-key-12345"}`), 0o600)

	rec := do(t, h, http.MethodPost, "/api/import-live", `{"name":"live"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("导入失败 %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["providerKey"] != "myapi" || out["baseUrl"] != "https://api.example.com/v1" || out["modelId"] != "my-model" {
		t.Fatalf("导入字段错误: %v", out)
	}
	if strings.Contains(rec.Body.String(), "demo-live-key-12345") {
		t.Fatal("导入响应泄漏了 live Key")
	}
}

func TestSpaFallback(t *testing.T) {
	_, _, h := setup(t)
	rec := do(t, h, http.MethodGet, "/providers", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "spa") {
		t.Fatal("SPA 回退应返回 index.html")
	}
	root := do(t, h, http.MethodGet, "/", "")
	if got := root.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Fatalf("首页必须禁止缓存，避免升级后继续加载旧 JS，实际为 %q", got)
	}
}

func TestActivityLogsRecorded(t *testing.T) {
	_, _, h := setup(t)
	createOK(t, h, validProviderJSON())
	rec := do(t, h, http.MethodGet, "/api/activity-logs", "")
	var logs []map[string]any
	json.Unmarshal(rec.Body.Bytes(), &logs)
	if len(logs) == 0 || logs[0]["action"] != "create" {
		t.Fatalf("应有 create 日志: %v", logs)
	}
}

// 桩上游：/models 返回 200 列出模型，/responses 可配置返回码。
// 覆盖「/models 能列出但真实调用 403 无权限」场景（中转站 Key 无模型调用权限）。
func stubUpstream(t *testing.T, invokeStatus int, invokeBody string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":"m"}]}`))
	})
	mux.HandleFunc("/v1/responses", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(invokeStatus)
		w.Write([]byte(invokeBody))
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(invokeStatus)
		w.Write([]byte(invokeBody))
	})
	up := httptest.NewServer(mux)
	t.Cleanup(up.Close)
	return up
}

func TestTestProviderInvokeForbidden(t *testing.T) {
	_, _, h := setup(t)
	up := stubUpstream(t, http.StatusForbidden, `{"error":{"msg":"This token has no access to model m"}}`)
	body := `{"name":"Stub","providerKey":"stub","baseUrl":"` + up.URL + `/v1","modelId":"m","apiKey":"demo-test-12345678"}`
	out := createOK(t, h, body)
	id, _ := out["id"].(string)
	if id == "" {
		t.Fatalf("创建返回无 id: %v", out)
	}
	rec := do(t, h, http.MethodPost, "/api/providers/"+id+"/test", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("测速接口状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["ok"] != false {
		t.Fatalf("期望 ok=false，实际 %v", resp)
	}
	errMsg, _ := resp["error"].(string)
	if !strings.Contains(errMsg, "无权调用") {
		t.Fatalf("期望错误含「无权调用」，实际: %s", errMsg)
	}
}

func TestTestProviderInvokeOK(t *testing.T) {
	_, _, h := setup(t)
	up := stubUpstream(t, http.StatusOK, `{}`)
	body := `{"name":"Stub","providerKey":"stub","baseUrl":"` + up.URL + `/v1","modelId":"m","apiKey":"demo-test-12345678"}`
	out := createOK(t, h, body)
	id, _ := out["id"].(string)
	rec := do(t, h, http.MethodPost, "/api/providers/"+id+"/test", "")
	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["ok"] != true {
		t.Fatalf("期望 ok=true，实际 %v", resp)
	}
	if _, has := resp["latencyMs"]; !has {
		t.Fatalf("期望返回 latencyMs: %v", resp)
	}
}
