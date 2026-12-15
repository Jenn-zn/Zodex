package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseswitch/internal/store"
)

const sampleCatalog = `{
  "models": [
    {
      "slug": "demo-model-a",
      "display_name": "DeepSeek V4.1 Flash",
      "description": "example 定制条目，字段不能被改动",
      "priority": 1,
      "context_window": 256000,
      "custom_client_field": {"nested": true}
    }
  ]
}`

func onlinePs(models ...string) []store.Provider {
	out := make([]store.Provider, 0, len(models))
	for _, m := range models {
		out = append(out, store.Provider{Name: m + " 显示名", ModelID: m, Online: true})
	}
	return out
}

func writeCatalog(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSyncCatalog_AddsMissingKeepsExisting(t *testing.T) {
	p := writeCatalog(t, sampleCatalog)
	added, _, _, _, err := SyncModelCatalog(p, onlinePs("demo-model-a", "grok", "gpt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 2 || added[0] != "grok" || added[1] != "gpt" {
		t.Fatalf("应只补登 grok/gpt，实际 %v", added)
	}
	raw, _ := os.ReadFile(p)
	var doc map[string]any
	json.Unmarshal(raw, &doc)
	models := doc["models"].([]any)
	if len(models) != 3 {
		t.Fatalf("应有 3 条，实际 %d", len(models))
	}
	// 已有条目的定制字段原样保留
	first := models[0].(map[string]any)
	if first["description"] != "example 定制条目，字段不能被改动" {
		t.Fatal("已有条目被改动")
	}
	if _, ok := first["custom_client_field"]; !ok {
		t.Fatal("已有条目的客户端私有字段丢失")
	}
	// 新条目继承模板结构并写入 slug/display_name
	grok := models[1].(map[string]any)
	if grok["slug"] != "grok" || grok["display_name"] != "grok 显示名" {
		t.Fatalf("新条目字段错误: %v", grok)
	}
	if grok["context_window"] != float64(256000) {
		t.Fatal("新条目应继承模板的客户端字段")
	}
}

func TestSyncCatalog_RemovesStaleAutoEntries(t *testing.T) {
	catalog := `{
  "models": [
    {
      "slug": "demo-model-a",
      "display_name": "DeepSeek V4.1 Flash",
      "description": "example 定制条目，字段不能被改动",
      "priority": 1
    },
    {
      "slug": "grok",
      "display_name": "Demo-grok",
      "description": "BaseSwitch 自动登记的在线基模（grok）。",
      "priority": 2
    },
    {
      "slug": "gpt",
      "display_name": "Demo-gpt",
      "description": "BaseSwitch 自动登记的在线基模（gpt）。",
      "priority": 3
    }
  ]
}`
	p := writeCatalog(t, catalog)
	// grok/gpt 已不在线（改名 demo-model-b），flash 在线但属用户定制条目
	added, removed, _, _, err := SyncModelCatalog(p, onlinePs("demo-model-a", "demo-model-b"))
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 || removed[0] != "grok" || removed[1] != "gpt" {
		t.Fatalf("应清理 grok/gpt 死条目，实际 removed=%v", removed)
	}
	if len(added) != 1 || added[0] != "demo-model-b" {
		t.Fatalf("应补登 demo-model-b，实际 added=%v", added)
	}
	raw, _ := os.ReadFile(p)
	var doc map[string]any
	json.Unmarshal(raw, &doc)
	models := doc["models"].([]any)
	if len(models) != 2 {
		t.Fatalf("清理+补登后应有 2 条，实际 %d", len(models))
	}
	first := models[0].(map[string]any)
	if first["slug"] != "demo-model-a" || first["description"] != "example 定制条目，字段不能被改动" {
		t.Fatalf("用户定制条目不应被清理或改动: %v", first)
	}
	second := models[1].(map[string]any)
	if second["slug"] != "demo-model-b" {
		t.Fatalf("新条目应为 demo-model-b: %v", second)
	}
}

func TestSyncCatalog_RefreshesDisplayName(t *testing.T) {
	catalog := `{
  "models": [
    {
      "slug": "demo-model-a",
      "display_name": "DeepSeek V4.1 Flash",
      "description": "example 定制条目，字段不能被改动",
      "priority": 1
    },
    {
      "slug": "demo-model-b",
      "display_name": "Demo-grok",
      "description": "BaseSwitch 自动登记的在线基模（demo-model-b）。",
      "priority": 2
    }
  ]
}`
	p := writeCatalog(t, catalog)
	// 供应商删除重建后换了名字（Demo-grok → Demo-demo-model-b），模型 ID 不变
	online := []store.Provider{
		{Name: "Demo-DeepSeek", ModelID: "demo-model-a", Online: true},
		{Name: "Demo-demo-model-b", ModelID: "demo-model-b", Online: true},
	}
	added, removed, renamed, _, err := SyncModelCatalog(p, online)
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 0 || len(removed) != 0 {
		t.Fatalf("不应有增删: added=%v removed=%v", added, removed)
	}
	if len(renamed) != 1 || renamed[0] != "demo-model-b" {
		t.Fatalf("应只改名 demo-model-b，实际 renamed=%v", renamed)
	}
	raw, _ := os.ReadFile(p)
	var doc map[string]any
	json.Unmarshal(raw, &doc)
	models := doc["models"].([]any)
	grok := models[1].(map[string]any)
	if grok["display_name"] != "Demo-demo-model-b" {
		t.Fatalf("显示名应刷新为 Demo-demo-model-b，实际 %v", grok["display_name"])
	}
	// 用户定制条目不受在线供应商同名影响
	first := models[0].(map[string]any)
	if first["display_name"] != "DeepSeek V4.1 Flash" {
		t.Fatalf("定制条目显示名不应被改动: %v", first["display_name"])
	}
}

func TestSyncCatalog_Idempotent(t *testing.T) {
	p := writeCatalog(t, sampleCatalog)
	SyncModelCatalog(p, onlinePs("grok"))
	added, _, _, _, err := SyncModelCatalog(p, onlinePs("grok"))
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 0 {
		t.Fatalf("重复同步不应再补登，实际 %v", added)
	}
}

func TestSyncCatalog_MissingFile(t *testing.T) {
	_, _, _, _, err := SyncModelCatalog(filepath.Join(t.TempDir(), "nope.json"), onlinePs("grok"))
	if err == nil {
		t.Fatal("目录文件不存在应报错（由调用方记日志，不中断主流程）")
	}
}

func TestSyncCatalog_EmptyModels(t *testing.T) {
	p := writeCatalog(t, `{"models": []}`)
	added, _, _, _, err := SyncModelCatalog(p, onlinePs("grok"))
	if err != nil || len(added) != 1 {
		t.Fatalf("空目录应补登成功: added=%v err=%v", added, err)
	}
}

func TestSyncCatalog_UsesVisibleTemplate(t *testing.T) {
	p := writeCatalog(t, `{"models":[
  {"slug":"hidden","visibility":"hide","hidden_field":"kept"},
  {"slug":"visible","visibility":"list","client_field":"copied"}
]}`)
	added, _, _, _, err := SyncModelCatalog(p, onlinePs("custom-model"))
	if err != nil || len(added) != 1 {
		t.Fatalf("同步模型失败: added=%v err=%v", added, err)
	}
	raw, _ := os.ReadFile(p)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	models := doc["models"].([]any)
	created := models[2].(map[string]any)
	if created["visibility"] != "list" || created["client_field"] != "copied" {
		t.Fatalf("新增条目应继承可见模板并保持可见: %v", created)
	}
	if models[0].(map[string]any)["hidden_field"] != "kept" {
		t.Fatal("已有隐藏条目不应被改动")
	}
}

func TestEnsureModelCatalogCreatesDynamicConfigAndSeedsCache(t *testing.T) {
	home := t.TempDir()
	data := t.TempDir()
	cache := `{"client_version":"test","models":[{"slug":"existing","visibility":"list"}]}`
	if err := os.WriteFile(filepath.Join(home, "models_cache.json"), []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	original := "# user config\n[mcp_servers.fs]\ncommand = \"npx\"\n"
	updated, path, err := EnsureModelCatalog(original, home, data)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(path) || CatalogPathFromTOML(updated) != path {
		t.Fatalf("目录路径应动态写入顶层配置: path=%q config=%q", path, updated)
	}
	if !strings.Contains(updated, "# user config") || !strings.Contains(updated, "[mcp_servers.fs]") {
		t.Fatal("设置模型目录时应保留其他配置")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["client_version"] != "test" || len(doc["models"].([]any)) != 1 {
		t.Fatalf("应继承现有模型目录内容: %v", doc)
	}

	if err := os.WriteFile(path, []byte(`{"models":[{"slug":"preserve"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, nextPath, err := EnsureModelCatalog(updated, home, data)
	if err != nil || nextPath != path {
		t.Fatalf("重复初始化应沿用目录: path=%q err=%v", nextPath, err)
	}
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), "preserve") {
		t.Fatal("重复初始化不应覆盖已有目录")
	}
}

func TestResolveCatalogPath(t *testing.T) {
	home := t.TempDir()
	// 相对路径：命中 CodexHome 下文件
	os.WriteFile(filepath.Join(home, "cat.json"), []byte("{}"), 0o600)
	if got := ResolveCatalogPath("cat.json", home); got != filepath.Join(home, "cat.json") {
		t.Fatalf("相对路径解析错误: %q", got)
	}
	// 不存在的绝对路径（模拟容器内看宿主机 Windows 路径）：按文件名回退
	fakeAbs := `C:\Users\someone\.codex\cat.json`
	if got := ResolveCatalogPath(fakeAbs, home); got != filepath.Join(home, "cat.json") {
		t.Fatalf("容器回退解析错误: %q", got)
	}
	// 真实存在的绝对路径：原样返回
	realAbs := filepath.Join(home, "cat.json")
	if got := ResolveCatalogPath(realAbs, home); got != realAbs {
		t.Fatalf("存在的绝对路径应原样返回: %q", got)
	}
	// 都不可达：原样返回（由同步方报错记日志）
	if got := ResolveCatalogPath(`C:\nowhere\missing.json`, home); got != `C:\nowhere\missing.json` {
		t.Fatalf("不可达路径应原样返回: %q", got)
	}
}

func TestBaseNameAny(t *testing.T) {
	if got := baseNameAny(`C:\Users\a\.codex\cat.json`); got != "cat.json" {
		t.Fatalf("反斜杠路径取文件名失败: %q", got)
	}
	if got := baseNameAny("/home/u/cat.json"); got != "cat.json" {
		t.Fatalf("正斜杠路径取文件名失败: %q", got)
	}
}

func TestIsWindowsAbs(t *testing.T) {
	for p, want := range map[string]bool{
		`C:\Users\a\.codex\cat.json`: true,
		`D:/data/cat.json`:           true,
		`/home/u/cat.json`:           false,
		`sub/cat.json`:               false,
		`C:cat.json`:                 false,
		`1:\x`:                       false,
	} {
		if got := isWindowsAbs(p); got != want {
			t.Errorf("isWindowsAbs(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestCatalogPathFromTOML(t *testing.T) {
	cases := []struct{ name, content, want string }{
		{"无配置", "model = \"x\"\n", ""},
		{"普通路径", "model_catalog_json = \"/home/u/catalog.json\"\n", "/home/u/catalog.json"},
		{"Windows转义路径", `model_catalog_json = "C:\\Users\\a\\.codex\\cat.json"` + "\n", `C:\Users\a\.codex\cat.json`},
		{"只读顶层区", "[model_providers.x]\nmodel_catalog_json = \"/wrong\"\n", ""},
	}
	for _, c := range cases {
		if got := CatalogPathFromTOML(c.content); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }
func boolPtr(b bool) *bool    { return &b }

func TestApplyParamsToEntry(t *testing.T) {
	entry := map[string]any{
		"slug":              "m",
		"tool_mode":         "code_mode_only",
		"context_window":    float64(256000),
		"truncation_policy": map[string]any{"mode": "bytes", "limit": float64(10000)},
		"custom_field":      "keep",
	}
	mp := &store.ModelParams{
		ToolMode:                   strPtr("null"), // 显式改回标准模式 → JSON null
		ContextWindow:              intPtr(500000),
		TruncationLimit:            intPtr(3000),   // 只改 limit，mode 应沿原值
		SupportsReasoningSummaries: boolPtr(false),
		InputModalities:            strPtr("text, image"),
	}
	if !ApplyParamsToEntry(entry, mp) {
		t.Fatal("应有改动")
	}
	if entry["tool_mode"] != nil {
		t.Fatalf("tool_mode 应为 JSON null，实际 %v", entry["tool_mode"])
	}
	if entry["context_window"] != float64(500000) {
		t.Fatalf("context_window 未写入: %v", entry["context_window"])
	}
	tp := entry["truncation_policy"].(map[string]any)
	if tp["mode"] != "bytes" || tp["limit"] != float64(3000) {
		t.Fatalf("truncation_policy 合并错误: %v", tp)
	}
	if entry["supports_reasoning_summaries"] != false {
		t.Fatal("bool false 也必须写入（指针非 nil 即显式设置）")
	}
	mods, _ := entry["input_modalities"].([]any)
	if len(mods) != 2 || mods[0] != "text" || mods[1] != "image" {
		t.Fatalf("input_modalities 解析错误: %v", entry["input_modalities"])
	}
	if entry["custom_field"] != "keep" {
		t.Fatal("未设置的字段不得改动")
	}
	// 幂等：再应用一次无改动
	if ApplyParamsToEntry(entry, mp) {
		t.Fatal("重复应用应无改动")
	}
	// 空参数不改动
	if ApplyParamsToEntry(entry, &store.ModelParams{}) {
		t.Fatal("空参数不应改动条目")
	}
}

func TestSyncCatalog_TunesParamsOnManualEntry(t *testing.T) {
	catalog := `{
  "models": [
    {
      "slug": "demo-model-a",
      "display_name": "DeepSeek V4.1 Flash",
      "description": "example 定制条目，字段不能被改动",
      "context_window": 256000,
      "priority": 1
    }
  ]
}`
	p := writeCatalog(t, catalog)
	online := []store.Provider{{
		Name: "deep", ProviderKey: "deep", ModelID: "demo-model-a", Online: true,
		Params: &store.ModelParams{
			ContextWindow:         intPtr(500000),
			AutoCompactTokenLimit: intPtr(425000),
		},
	}}
	_, _, _, tuned, err := SyncModelCatalog(p, online)
	if err != nil {
		t.Fatal(err)
	}
	if len(tuned) != 1 || tuned[0] != "demo-model-a" {
		t.Fatalf("应报告参数调优，实际 %v", tuned)
	}
	raw, _ := os.ReadFile(p)
	var doc map[string]any
	json.Unmarshal(raw, &doc)
	m := doc["models"].([]any)[0].(map[string]any)
	// 参数写入手工条目（显式意图），但描述等其它字段不动
	if m["context_window"] != float64(500000) || m["auto_compact_token_limit"] != float64(425000) {
		t.Fatalf("参数未写入: %v", m)
	}
	if m["description"] != "example 定制条目，字段不能被改动" {
		t.Fatal("参数应用不得改动其它字段")
	}
	// 再同步一次：参数已一致，无 tuned，无写入
	_, _, _, tuned2, err := SyncModelCatalog(p, online)
	if err != nil {
		t.Fatal(err)
	}
	if len(tuned2) != 0 {
		t.Fatalf("幂等同步不应再调优，实际 %v", tuned2)
	}
}
