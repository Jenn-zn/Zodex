// 模型目录（model_catalog_json）自动同步
//
// 背景：部分 Codex 客户端用 config.toml 里的 model_catalog_json 白名单过滤模型选择器，
// 新上线的基模不会自动出现在选择器里。本模块在「应用聚合端点 / 启用基模」时
// 把在线基模补进目录文件——只增不删，已有条目的全部定制字段原样保留。
package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"baseswitch/internal/store"
)

// CatalogPathFromTOML 从 config.toml 顶层读取 model_catalog_json 路径（处理 TOML 转义）
func CatalogPathFromTOML(content string) string {
	raw := ReadTopKey(content, "model_catalog_json")
	if raw == "" {
		return ""
	}
	// ReadTopKey 返回引号内的原始文本，TOML 基本字符串转义与 Go 字面量兼容
	if unq, err := strconv.Unquote(`"` + raw + `"`); err == nil {
		return unq
	}
	return raw
}

// EnsureModelCatalog configures an app-owned catalog when the Codex config does
// not already point to one. Existing catalogs and explicit user paths are kept.
func EnsureModelCatalog(content, codexHome, dataDir string) (updated, catalogPath string, err error) {
	catalogPath = CatalogPathFromTOML(content)
	if catalogPath != "" {
		return content, ResolveCatalogPath(catalogPath, codexHome), nil
	}

	catalogPath, err = filepath.Abs(filepath.Join(dataDir, "model_catalog.json"))
	if err != nil {
		return content, "", err
	}
	if err := os.MkdirAll(filepath.Dir(catalogPath), 0o755); err != nil {
		return content, "", err
	}
	if !fileExists(catalogPath) {
		seedPath := filepath.Join(codexHome, "models_cache.json")
		raw, readErr := os.ReadFile(seedPath)
		if readErr == nil {
			var doc map[string]any
			if json.Unmarshal(raw, &doc) == nil {
				if _, ok := doc["models"].([]any); !ok {
					doc["models"] = []any{}
				}
				raw, err = json.MarshalIndent(doc, "", "  ")
				if err != nil {
					return content, "", err
				}
			} else {
				raw = []byte(`{"models":[]}`)
			}
		} else if !os.IsNotExist(readErr) {
			return content, "", readErr
		} else {
			raw = []byte(`{"models":[]}`)
		}
		if err := atomicWrite(catalogPath, string(raw)); err != nil {
			return content, "", err
		}
	}

	return SetTopString(content, "model_catalog_json", catalogPath), catalogPath, nil
}

// isWindowsAbs 识别 Windows 绝对路径（C:\... / C:/...），
// 因为在 Linux 容器内 filepath.IsAbs 对它们返回 false
func isWindowsAbs(p string) bool {
	if len(p) < 3 || p[1] != ':' || (p[2] != '\\' && p[2] != '/') {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// ResolveCatalogPath 把 config.toml 里的目录路径解析成本进程可访问的路径：
// Docker 场景下 config 里写的是宿主机的 Windows 绝对路径（C:\...），容器内不存在，
// 但目录文件通常就在 Codex 配置目录下，按文件名回退到 CodexHome 查找。
func ResolveCatalogPath(catalogPath, codexHome string) string {
	if catalogPath == "" {
		return ""
	}
	if _, err := os.Stat(catalogPath); err == nil {
		return catalogPath
	}
	if !filepath.IsAbs(catalogPath) && !isWindowsAbs(catalogPath) {
		// 相对路径：保留子目录结构，相对 CodexHome 解析
		if candidate := filepath.Join(codexHome, catalogPath); fileExists(candidate) {
			return candidate
		}
		return catalogPath
	}
	// 绝对路径（含 Windows 盘符路径）不可达：按文件名在 CodexHome 下找。
	// 注意统一分隔符：Linux 下 filepath.Base 不认反斜杠
	if candidate := filepath.Join(codexHome, baseNameAny(catalogPath)); fileExists(candidate) {
		return candidate
	}
	return catalogPath
}

// baseNameAny 取文件名，兼容 Windows/Unix 两种分隔符
func baseNameAny(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// autoEntryPrefix 自动登记条目的描述前缀（用于识别并清理已下线的自动条目）
const autoEntryPrefix = "BaseSwitch 自动登记"

// ApplyParamsToEntry 把供应商的高级模型参数写入目录条目（camelCase 结构 → snake_case 字段）。
// 只写显式设置的字段（指针非 nil），其余字段保持条目原值；返回是否有改动。
// 与增删改名不同：参数应用不受「自动登记」前缀限制——用户在 Zodex 里显式配置了参数，
// 就是要写到这个模型的条目上，包括手工定制条目。
func ApplyParamsToEntry(entry map[string]any, mp *store.ModelParams) bool {
	if mp == nil {
		return false
	}
	changed := false
	set := func(key string, val any) {
		if !reflect.DeepEqual(entry[key], val) {
			entry[key] = val
			changed = true
		}
	}
	// nullableString：约定 "null" 写 JSON null，其余写字符串
	nullableString := func(key string, v *string) {
		if v == nil {
			return
		}
		if *v == "null" {
			set(key, nil)
		} else {
			set(key, *v)
		}
	}
	nullableString("tool_mode", mp.ToolMode)
	nullableString("apply_patch_tool_type", mp.ApplyPatchToolType)
	if mp.UseResponsesLite != nil {
		set("use_responses_lite", *mp.UseResponsesLite)
	}
	if mp.ShellType != nil {
		set("shell_type", *mp.ShellType)
	}
	if mp.ContextWindow != nil {
		set("context_window", float64(*mp.ContextWindow))
	}
	if mp.MaxContextWindow != nil {
		set("max_context_window", float64(*mp.MaxContextWindow))
	}
	if mp.AutoCompactTokenLimit != nil {
		set("auto_compact_token_limit", float64(*mp.AutoCompactTokenLimit))
	}
	if mp.DefaultReasoningLevel != nil {
		set("default_reasoning_level", *mp.DefaultReasoningLevel)
	}
	if mp.SupportsReasoningSummaries != nil {
		set("supports_reasoning_summaries", *mp.SupportsReasoningSummaries)
	}
	if mp.SupportsSearchTool != nil {
		set("supports_search_tool", *mp.SupportsSearchTool)
	}
	if mp.InputModalities != nil {
		parts := strings.Split(strings.ReplaceAll(*mp.InputModalities, " ", ""), ",")
		mods := make([]any, 0, len(parts))
		for _, p := range parts {
			if p != "" {
				mods = append(mods, p)
			}
		}
		set("input_modalities", mods)
	}
	// 截断策略是对象：mode/limit 可单独设置，未设置的一侧沿条目原值
	if mp.TruncationMode != nil || mp.TruncationLimit != nil {
		mode, limit := "bytes", float64(10000)
		if cur, ok := entry["truncation_policy"].(map[string]any); ok {
			if m, _ := cur["mode"].(string); m != "" {
				mode = m
			}
			if l, ok2 := cur["limit"].(float64); ok2 {
				limit = l
			}
		}
		if mp.TruncationMode != nil {
			mode = *mp.TruncationMode
		}
		if mp.TruncationLimit != nil {
			limit = float64(*mp.TruncationLimit)
		}
		set("truncation_policy", map[string]any{"mode": mode, "limit": limit})
	}
	return changed
}

// SyncModelCatalog 把在线基模补登到目录文件，返回新登记、移除、改名与参数调优的模型 ID。
// 规则：增删改名只动「自动登记」条目——在线的补登，不再在线的自动条目移除，
// 仍在线但供应商改了名的自动条目刷新显示名（选择器里看到的名字始终跟着供应商走）；
// 用户手工定制的条目（描述无前缀）不做增删改名。
// 例外：显式配置的高级模型参数会写到任何同模型条目上（含手工条目），这是用户的显式意图。
// 目录文件不存在时返回错误（不替用户创建客户端私有格式的文件）。
func SyncModelCatalog(catalogPath string, online []store.Provider) (added, removed, renamed, tuned []string, err error) {
	raw, err := os.ReadFile(catalogPath)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("读取模型目录失败：%w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("模型目录不是合法 JSON：%w", err)
	}
	models, _ := doc["models"].([]any)

	// 在线 slug → 供应商
	onlineSet := map[string]store.Provider{}
	for _, p := range online {
		if p.ModelID != "" {
			onlineSet[p.ModelID] = p
		}
	}

	// 清理与改名：剔除不再在线的「自动登记」条目（描述带 autoEntryPrefix 前缀）；
	// 仍在线的自动条目把显示名刷新为当前供应商名（供应商可能被删除重建，
	// 同模型 ID 换了名字，选择器里不能继续显示旧名字）；
	// 用户手工定制的条目（无前缀）无论是否在线都原样保留
	kept := make([]any, 0, len(models))
	for _, m := range models {
		obj, ok := m.(map[string]any)
		if !ok {
			kept = append(kept, m)
			continue
		}
		slug, _ := obj["slug"].(string)
		desc, _ := obj["description"].(string)
		if slug == "" || !strings.HasPrefix(desc, autoEntryPrefix) {
			kept = append(kept, m)
			continue
		}
		p, isOnline := onlineSet[slug]
		if !isOnline {
			removed = append(removed, slug)
			continue
		}
		display := strings.TrimSpace(p.Name)
		if display == "" {
			display = slug
		}
		if cur, _ := obj["display_name"].(string); cur != display {
			obj["display_name"] = display
			renamed = append(renamed, slug)
		}
		kept = append(kept, m)
	}
	models = kept

	// 已有 slug 集合
	existing := map[string]bool{}
	for _, m := range models {
		if obj, ok := m.(map[string]any); ok {
			if slug, _ := obj["slug"].(string); slug != "" {
				existing[slug] = true
			}
		}
	}

	// 模板：优先深拷贝一个可见条目（保留客户端私有字段结构）；
	// 没有条目时只能用最小结构（尽力而为，客户端不识别时用户可手动补全）
	var template map[string]any
	for _, m := range models {
		if obj, ok := m.(map[string]any); ok && obj["visibility"] == "list" {
			buf, _ := json.Marshal(obj)
			_ = json.Unmarshal(buf, &template)
			break
		}
	}
	if template == nil && len(models) > 0 {
		if first, ok := models[0].(map[string]any); ok {
			buf, _ := json.Marshal(first)
			_ = json.Unmarshal(buf, &template)
		}
	}
	if template == nil {
		template = map[string]any{
			"visibility":              "list",
			"supported_in_api":        true,
			"input_modalities":        []string{"text"},
			"service_tiers":           []any{},
			"default_reasoning_level": "max",
		}
	}

	for _, p := range online {
		if p.ModelID == "" || existing[p.ModelID] {
			continue
		}
		buf, _ := json.Marshal(template)
		var entry map[string]any
		_ = json.Unmarshal(buf, &entry)
		entry["slug"] = p.ModelID
		entry["visibility"] = "list"
		display := strings.TrimSpace(p.Name)
		if display == "" {
			display = p.ModelID
		}
		entry["display_name"] = display
		entry["description"] = fmt.Sprintf("BaseSwitch 自动登记的在线基模（%s）。", p.ModelID)
		entry["priority"] = len(models) + 1
		models = append(models, entry)
		existing[p.ModelID] = true
		added = append(added, p.ModelID)
	}

	// 参数调优：把显式配置的高级模型参数写到同 slug 条目上（含手工定制条目）
	tunedSet := map[string]bool{}
	for _, m := range models {
		obj, ok := m.(map[string]any)
		if !ok {
			continue
		}
		slug, _ := obj["slug"].(string)
		p, isOnline := onlineSet[slug]
		if slug == "" || !isOnline || !p.Params.HasAny() {
			continue
		}
		if ApplyParamsToEntry(obj, p.Params) && !tunedSet[slug] {
			tuned = append(tuned, slug)
			tunedSet[slug] = true
		}
	}

	if len(added) == 0 && len(removed) == 0 && len(renamed) == 0 && len(tuned) == 0 {
		return nil, nil, nil, nil, nil
	}
	doc["models"] = models
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if err := atomicWrite(catalogPath, string(append(out, '\n'))); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("写入模型目录失败：%w", err)
	}
	return added, removed, renamed, tuned, nil
}
