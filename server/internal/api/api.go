// REST API：与前端 ApiClient 契约一一对应 + 前端静态托管
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"baseswitch/internal/config"
	"baseswitch/internal/core"
	"baseswitch/internal/store"
)

type Server struct {
	cfg     *config.Config
	st      *store.Store
	files   core.CodexFiles
	http    *http.Client
	presets []Preset
}

func NewServer(cfg *config.Config, st *store.Store) *Server {
	return &Server{
		cfg:     cfg,
		st:      st,
		files:   core.NewCodexFiles(cfg.CodexHome),
		http:    &http.Client{Timeout: time.Duration(cfg.RequestTimeout) * time.Second},
		presets: loadPresets(),
	}
}

// ---------- 工具 ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg, hint string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": msg, "hint": hint},
	})
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// authz 可选访问令牌：设置 BASESWITCH_TOKEN 后所有 /api 需带 Bearer
func (s *Server) authz(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Token != "" && strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Header.Get("Authorization") != "Bearer "+s.cfg.Token {
				writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "缺少或错误的访问令牌", "检查 BASESWITCH_TOKEN 配置")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// providerPublic 出参：Key 只给掩码，密文不出库
func (s *Server) providerPublic(p store.Provider) map[string]any {
	key, err := s.st.Decrypt(p.APIKeyEnc)
	masked := "····"
	if err == nil {
		masked = store.MaskKey(key)
	}
	return map[string]any{
		"id": p.ID, "name": p.Name, "providerKey": p.ProviderKey,
		"baseUrl": p.BaseURL, "modelId": p.ModelID, "maskedKey": masked,
		"remark": p.Remark, "wireApi": p.WireAPI, "online": p.Online,
		"latencyMs": p.LatencyMs, "lastTestedAt": p.LastTestedAt, "createdAt": p.CreatedAt,
		"params": p.Params,
	}
}

// ---------- 状态 ----------

type statusOut struct {
	Health         string `json:"health"`
	CodexHomePath  string `json:"codexHomePath"`
	RouterEndpoint string `json:"routerEndpoint"`
	RouterApplied  bool   `json:"routerApplied"`
	OnlineCount    int    `json:"onlineCount"`
	Unmanaged      bool   `json:"unmanaged"`
}

func (s *Server) getStatus(w http.ResponseWriter, r *http.Request) {
	out := statusOut{
		CodexHomePath:  s.cfg.CodexHome,
		RouterEndpoint: s.cfg.RouterEndpoint(),
		OnlineCount:    len(s.st.OnlineProviders()),
	}
	raw, err := os.ReadFile(s.files.Config)
	switch {
	case os.IsNotExist(err):
		out.Health = "first-run"
	case err != nil:
		out.Health = "unmounted"
	default:
		content := string(raw)
		if verr := core.ValidateTOML(content); verr != nil {
			out.Health = "corrupted"
			break
		}
		out.Health = "ok"
		mp := core.ReadTopKey(content, "model_provider")
		if mp == core.RouterProviderKey {
			out.RouterApplied = true
		} else if mp != "" {
			// 指向了别的供应商：如果是档案里的 key 不算未托管（直连模式），否则未托管
			if !s.st.ProviderKeyExists(mp) {
				out.Unmanaged = true
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// getFloatStatus 悬浮窗状态：当前生效模型 + 最近一次经过路由的请求延迟。
// 模型归属判断：最后一次请求的 model → 找在线基模显示名；
// 还没有请求时回落到 config.toml 的 model 键。
func (s *Server) getFloatStatus(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{
		"onlineCount": len(s.st.OnlineProviders()),
		"hasRequest":  false,
	}
	if raw, err := os.ReadFile(s.files.Config); err == nil {
		content := string(raw)
		out["routerApplied"] = core.ReadTopKey(content, "model_provider") == core.RouterProviderKey
		if m := core.ReadTopKey(content, "model"); m != "" {
			out["configuredModel"] = m
		}
	}
	if stat, ok := s.st.LastRequest(); ok {
		out["hasRequest"] = true
		out["model"] = stat.Model
		out["ttfbMs"] = stat.TTFBMs
		out["totalMs"] = stat.TotalMs
		out["at"] = stat.At
		if p, found := s.st.FindOnlineByModel(stat.Model); found {
			out["displayName"] = p.Name
		}
	} else if m, ok2 := out["configuredModel"].(string); ok2 {
		// 无请求记录时显示配置里的模型名，延迟留空
		out["model"] = m
		if p, found := s.st.FindOnlineByModel(m); found {
			out["displayName"] = p.Name
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- 供应商 CRUD ----------

type providerInput struct {
	Name        string             `json:"name"`
	ProviderKey string             `json:"providerKey"`
	BaseURL     string             `json:"baseUrl"`
	ModelID     string             `json:"modelId"`
	APIKey      string             `json:"apiKey"`
	Remark      string             `json:"remark"`
	Params      *store.ModelParams `json:"params"` // 高级模型参数；null=清空跟随默认
}

// validateParams 校验高级模型参数的取值合法性（nil=未设置，合法）
func validateParams(mp *store.ModelParams) string {
	if mp == nil {
		return ""
	}
	oneOf := func(v *string, allowed ...string) bool {
		if v == nil {
			return true
		}
		for _, a := range allowed {
			if *v == a {
				return true
			}
		}
		return false
	}
	if !oneOf(mp.ToolMode, "null", "code_mode_only") {
		return "工具模式只能是 标准(null) 或 code_mode_only"
	}
	if !oneOf(mp.ShellType, "unified_exec", "shell_command") {
		return "命令执行方式只能是 unified_exec 或 shell_command"
	}
	if !oneOf(mp.ApplyPatchToolType, "null", "freeform") {
		return "补丁工具类型只能是 关闭(null) 或 freeform"
	}
	if !oneOf(mp.TruncationMode, "bytes") {
		return "截断模式目前只支持 bytes"
	}
	if !oneOf(mp.DefaultReasoningLevel, "low", "medium", "high", "max") {
		return "思考深度只能是 low/medium/high/max"
	}
	positive := map[string]*int{
		"截断阈值":     mp.TruncationLimit,
		"上下文窗口":    mp.ContextWindow,
		"最大上下文窗口": mp.MaxContextWindow,
		"自动压缩阈值":   mp.AutoCompactTokenLimit,
	}
	for name, v := range positive {
		if v != nil && *v <= 0 {
			return name + "必须是正整数"
		}
	}
	if mp.InputModalities != nil {
		v := strings.ReplaceAll(*mp.InputModalities, " ", "")
		if v != "text" && v != "text,image" && v != "image,text" {
			return "输入模态只能是 text 或 text,image"
		}
	}
	return ""
}

var reProviderKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

func (in *providerInput) validate(requireKey bool) string {
	if strings.TrimSpace(in.Name) == "" {
		return "名称必填"
	}
	if !reProviderKey.MatchString(in.ProviderKey) {
		return "表名需字母开头，仅含字母/数字/连字符"
	}
	// 保留字按精确匹配拦截：TOML 表名区分大小写，OpenAI 与内建 openai 不冲突，放行
	if in.ProviderKey == "openai" || in.ProviderKey == core.RouterProviderKey {
		return fmt.Sprintf("%q 是保留字，请更换表名", in.ProviderKey)
	}
	if !strings.HasPrefix(in.BaseURL, "http://") && !strings.HasPrefix(in.BaseURL, "https://") {
		return "Base URL 必须以 http(s):// 开头"
	}
	if strings.ContainsAny(in.BaseURL, " \t") {
		return "Base URL 不能含空格"
	}
	if strings.TrimSpace(in.ModelID) == "" {
		return "模型 ID 必填"
	}
	if requireKey && strings.TrimSpace(in.APIKey) == "" {
		return "API Key 必填"
	}
	if strings.TrimSpace(in.APIKey) != "" && len(strings.TrimSpace(in.APIKey)) < 8 {
		return "API Key 长度至少 8 位"
	}
	return ""
}

func (s *Server) listProviders(w http.ResponseWriter, r *http.Request) {
	out := make([]map[string]any, 0)
	for _, p := range s.st.ListProviders() {
		out = append(out, s.providerPublic(p))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createProvider(w http.ResponseWriter, r *http.Request) {
	var in providerInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_JSON", "请求体不是合法 JSON", "")
		return
	}
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	if msg := in.validate(true); msg != "" {
		writeErr(w, http.StatusUnprocessableEntity, "VALIDATION", msg, "")
		return
	}
	if msg := validateParams(in.Params); msg != "" {
		writeErr(w, http.StatusUnprocessableEntity, "VALIDATION", msg, "")
		return
	}
	if s.st.ProviderKeyExists(in.ProviderKey) {
		writeErr(w, http.StatusConflict, "DUPLICATE_KEY", "表名已存在，请更换 providerKey", "")
		return
	}
	enc, err := s.st.Encrypt(strings.TrimSpace(in.APIKey))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "CRYPTO", "密钥加密失败", "")
		return
	}
	p := store.Provider{
		Name: strings.TrimSpace(in.Name), ProviderKey: in.ProviderKey,
		BaseURL: in.BaseURL, ModelID: strings.TrimSpace(in.ModelID),
		APIKeyEnc: enc, Remark: in.Remark, Params: in.Params,
	}
	saved, err := s.st.CreateProvider(p)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "STORE", err.Error(), "")
		return
	}
	s.st.AddLog("create", p.Name, true, "", "")
	writeJSON(w, http.StatusOK, s.providerPublic(saved))
}

func (s *Server) updateProvider(w http.ResponseWriter, r *http.Request, id string) {
	var in providerInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_JSON", "请求体不是合法 JSON", "")
		return
	}
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	existing, ok := s.st.GetProvider(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "供应商不存在", "")
		return
	}
	if msg := in.validate(false); msg != "" {
		writeErr(w, http.StatusUnprocessableEntity, "VALIDATION", msg, "")
		return
	}
	if msg := validateParams(in.Params); msg != "" {
		writeErr(w, http.StatusUnprocessableEntity, "VALIDATION", msg, "")
		return
	}
	// providerKey 允许修改：只与其它供应商判重（聚合路由按模型 ID 转发，不依赖该值）
	if in.ProviderKey != existing.ProviderKey && s.st.ProviderKeyExists(in.ProviderKey) {
		writeErr(w, http.StatusConflict, "DUPLICATE_KEY", "表名已存在，请更换 providerKey", "")
		return
	}
	var enc string
	var err error
	if strings.TrimSpace(in.APIKey) != "" {
		enc, err = s.st.Encrypt(strings.TrimSpace(in.APIKey))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "CRYPTO", "密钥加密失败", "")
			return
		}
	}
	updated, err := s.st.UpdateProvider(id, func(p *store.Provider) {
		p.Name = strings.TrimSpace(in.Name)
		p.ProviderKey = in.ProviderKey
		p.BaseURL = in.BaseURL
		p.ModelID = strings.TrimSpace(in.ModelID)
		p.Remark = in.Remark
		p.Params = in.Params
		if enc != "" {
			p.APIKeyEnc = enc
		}
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "STORE", err.Error(), "")
		return
	}
	writeJSON(w, http.StatusOK, s.providerPublic(updated))
}

func (s *Server) deleteProvider(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := s.st.GetProvider(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "供应商不存在", "")
		return
	}
	if p.Online {
		writeErr(w, http.StatusConflict, "ONLINE", "该基模在线中，请先下线再删除", "")
		return
	}
	if err := s.st.DeleteProvider(id); err != nil {
		writeErr(w, http.StatusInternalServerError, "STORE", err.Error(), "")
		return
	}
	s.st.AddLog("delete", p.Name, true, "", "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setOnline(w http.ResponseWriter, r *http.Request, id string) {
	var body struct {
		Online bool `json:"online"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_JSON", "请求体不是合法 JSON", "")
		return
	}
	p, ok := s.st.GetProvider(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "供应商不存在", "")
		return
	}
	if _, err := s.st.UpdateProvider(id, func(pp *store.Provider) { pp.Online = body.Online }); err != nil {
		writeErr(w, http.StatusInternalServerError, "STORE", err.Error(), "")
		return
	}
	action := "online"
	detail := "加入聚合路由表"
	if !body.Online {
		action = "offline"
		detail = "移出聚合路由表"
	} else {
		// 上线时同步客户端模型目录白名单（若配置了下线不删条目，保留用户定制）
		s.syncCatalog(s.st.OnlineProviders())
	}
	s.st.AddLog(action, p.Name, true, detail, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) launchCommand(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := s.st.GetProvider(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "供应商不存在", "")
		return
	}
	writeJSON(w, http.StatusOK, fmt.Sprintf("codex --model %s", p.ModelID))
}

// ---------- 测速 / 模型列表 ----------

// probeModels 请求上游 /models，返回延迟或错误
func (s *Server) probeModels(baseURL, apiKey string) (latencyMs int64, models []string, err error) {
	url := strings.TrimRight(baseURL, "/") + "/models"
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	t0 := time.Now()
	resp, err := s.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("连接失败：%v", err)
	}
	defer resp.Body.Close()
	latencyMs = time.Since(t0).Milliseconds()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		snippet := strings.TrimSpace(string(raw))
		if len(snippet) > 120 {
			snippet = snippet[:120] + "…"
		}
		return latencyMs, nil, fmt.Errorf("上游返回 %d：%s", resp.StatusCode, snippet)
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &payload) == nil {
		for _, m := range payload.Data {
			models = append(models, m.ID)
		}
	}
	return latencyMs, models, nil
}

// probeInvoke 用最小请求真实调用一次模型。
// /models 能列出不代表能调用——中转站可能在真正调用时才返回 403 no access
// （用户会在会话切换/压缩这种关键时刻才发现）。测速时做一次最小调用，
// 把「Key 无权使用该模型」提前暴露在配置阶段。成本约 1 个输出 token。
func (s *Server) probeInvoke(p store.Provider, apiKey string) error {
	wire := p.WireAPI
	if wire == "" {
		wire = "responses"
	}
	base := strings.TrimRight(p.BaseURL, "/")
	var url string
	var payload []byte
	if wire == "chat" {
		url = base + "/chat/completions"
		payload = []byte(fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"hi"}],"max_tokens":1}`, p.ModelID))
	} else {
		url = base + "/responses"
		payload = []byte(fmt.Sprintf(`{"model":%q,"input":"hi","max_output_tokens":16}`, p.ModelID))
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("连接失败：%v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	snippet := strings.TrimSpace(string(raw))
	if len(snippet) > 120 {
		snippet = snippet[:120] + "…"
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("Key 无权调用模型 %s（上游返回 %d）：%s", p.ModelID, resp.StatusCode, snippet)
	}
	return fmt.Errorf("模型 %s 调用失败（上游返回 %d）：%s", p.ModelID, resp.StatusCode, snippet)
}

func (s *Server) testProvider(w http.ResponseWriter, r *http.Request, id string) {
	p, ok := s.st.GetProvider(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "供应商不存在", "")
		return
	}
	key, err := s.st.Decrypt(p.APIKeyEnc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "CRYPTO", "密钥解密失败", "")
		return
	}
	latency, _, perr := s.probeModels(p.BaseURL, key)
	if perr != nil {
		s.st.AddLog("test", p.Name, false, "", perr.Error())
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": perr.Error()})
		return
	}
	// /models 通了不代表能调用：再做一次最小真实调用，提前暴露 403 无权限
	if ierr := s.probeInvoke(p, key); ierr != nil {
		s.st.AddLog("test", p.Name, false, "", ierr.Error())
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": ierr.Error()})
		return
	}
	s.st.UpdateProvider(id, func(pp *store.Provider) {
		pp.LatencyMs = &latency
		pp.LastTestedAt = time.Now().Format(time.RFC3339)
	})
	s.st.AddLog("test", p.Name, true, fmt.Sprintf("%dms", latency), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "latencyMs": latency})
}

func (s *Server) listModels(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BaseURL    string `json:"baseUrl"`
		APIKey     string `json:"apiKey"`
		ProviderID string `json:"providerId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.BaseURL == "" {
		writeErr(w, http.StatusBadRequest, "BAD_JSON", "缺少 baseUrl", "")
		return
	}
	// 鉴权优先级：表单里新填的 Key > 已存供应商的 Key（多数网关 /models 需鉴权）
	key := strings.TrimSpace(body.APIKey)
	if key == "" && body.ProviderID != "" {
		if p, ok := s.st.GetProvider(body.ProviderID); ok {
			if dk, err := s.st.Decrypt(p.APIKeyEnc); err == nil {
				key = dk
			}
		}
	}
	_, models, err := s.probeModels(body.BaseURL, key)
	if err != nil && len(models) == 0 {
		if key == "" {
			writeErr(w, http.StatusBadGateway, "PROBE_FAILED", "拉取失败：未提供 API Key，上游拒绝匿名访问", "请先填写 API Key 再拉取，或直接手动填写模型 ID")
			return
		}
		writeErr(w, http.StatusBadGateway, "PROBE_FAILED", "拉取失败："+err.Error(), "可直接手动填写模型 ID")
		return
	}
	writeJSON(w, http.StatusOK, models)
}

// syncCatalog 把在线基模同步到 config.toml 指向的模型目录。
// 用户自定义目录中的手工条目保持不变；同步失败只记日志，不影响聚合端点应用。
func (s *Server) syncCatalog(online []store.Provider) error {
	raw, err := os.ReadFile(s.files.Config)
	if err != nil {
		return err
	}
	p := core.CatalogPathFromTOML(string(raw))
	if p == "" {
		return nil
	}
	// Docker 容器内解析宿主机路径（目录文件通常在 Codex 配置目录下）
	p = core.ResolveCatalogPath(p, s.cfg.CodexHome)
	added, removed, renamed, tuned, err := core.SyncModelCatalog(p, online)
	if err != nil {
		s.st.AddLog("catalog", "", false, "", "模型目录同步失败："+err.Error())
		return err
	}
	var parts []string
	if len(added) > 0 {
		parts = append(parts, "模型目录已登记："+strings.Join(added, ", "))
	}
	if len(removed) > 0 {
		parts = append(parts, "已清理失效条目："+strings.Join(removed, ", "))
	}
	if len(renamed) > 0 {
		parts = append(parts, "已刷新显示名："+strings.Join(renamed, ", "))
	}
	if len(tuned) > 0 {
		parts = append(parts, "已应用模型参数："+strings.Join(tuned, ", "))
	}
	if len(parts) > 0 {
		s.st.AddLog("catalog", "", true, strings.Join(parts, "；"), "")
	}
	return nil
}

// ---------- 应用聚合端点 ----------

func (s *Server) applyRouter(w http.ResponseWriter, r *http.Request) {
	t0 := time.Now()
	online := s.st.OnlineProviders()
	if len(online) == 0 {
		writeErr(w, http.StatusUnprocessableEntity, "NO_ONLINE", "没有在线基模", "先启用至少一个基模")
		return
	}

	// 1. 备份
	backup, err := core.BackupFiles(s.st, s.files, "应用聚合端点前备份", "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "BACKUP_FAILED", "备份失败："+err.Error(), "检查数据目录权限")
		return
	}

	// 2. 读取并改写 config.toml
	raw, _ := os.ReadFile(s.files.Config) // 不存在则按空白处理
	content := string(raw)
	if strings.TrimSpace(content) != "" {
		if verr := core.ValidateTOML(content); verr != nil {
			writeErr(w, http.StatusConflict, "TOML_PARSE_FAILED",
				"config.toml 解析失败："+verr.Error(), "修复语法或在设置页使用「备份并重建」")
			return
		}
	}
	newContent, _, err := core.EnsureModelCatalog(content, s.cfg.CodexHome, s.cfg.DataDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "CATALOG_INIT_FAILED", "初始化模型目录失败："+err.Error(), "检查 Codex 配置目录和数据目录权限")
		return
	}
	newContent = core.ApplyRouterToTOML(newContent, s.cfg.RouterEndpoint(), online[0].ModelID)
	if err := s.files.WriteConfig(newContent); err != nil {
		writeErr(w, http.StatusInternalServerError, "WRITE_FAILED", "写入 config.toml 失败："+err.Error(), "")
		return
	}

	// 3. auth.json 写入 router token
	authRaw, _ := os.ReadFile(s.files.Auth)
	newAuth, err := core.WriteAuthJSON(authRaw, s.st.RouterToken())
	if err != nil {
		writeErr(w, http.StatusConflict, "AUTH_PARSE_FAILED", err.Error(), "修复 auth.json 后重试")
		return
	}
	if err := s.files.WriteAuth(newAuth); err != nil {
		writeErr(w, http.StatusInternalServerError, "WRITE_FAILED", "写入 auth.json 失败："+err.Error(), "")
		return
	}

	// 4. 回读校验
	verifyRaw, _ := os.ReadFile(s.files.Config)
	if core.ReadTopKey(string(verifyRaw), "model_provider") != core.RouterProviderKey {
		writeErr(w, http.StatusInternalServerError, "VERIFY_FAILED", "回读校验失败", "查看操作日志")
		return
	}

	// 5. 同步在线模型到配置的目录
	catalogErr := s.syncCatalog(online)

	duration := time.Since(t0).Milliseconds()
	s.st.AddLog("apply", "", true, "Codex 已指向聚合端点 "+s.cfg.RouterEndpoint(), "")
	response := map[string]any{
		"ok": true, "backupId": backup.ID, "durationMs": duration,
	}
	if catalogErr != nil {
		response["catalogError"] = catalogErr.Error()
	}
	writeJSON(w, http.StatusOK, response)
}

// ---------- 导入 live 配置 ----------

func (s *Server) importLive(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	if strings.TrimSpace(body.Name) == "" {
		body.Name = "导入的配置"
	}
	raw, err := os.ReadFile(s.files.Config)
	if err != nil {
		writeErr(w, http.StatusNotFound, "NO_LIVE", "未找到 live 配置", "")
		return
	}
	content := string(raw)
	providerKey := core.ReadTopKey(content, "model_provider")
	model := core.ReadTopKey(content, "model")
	baseURL := core.ReadProviderBaseURL(content, providerKey)
	if providerKey == "" || baseURL == "" {
		writeErr(w, http.StatusUnprocessableEntity, "INCOMPLETE", "live 配置缺少 model_provider 或 base_url", "")
		return
	}
	authRaw, _ := os.ReadFile(s.files.Auth)
	key := core.ReadAuthKey(authRaw)
	if key == "" {
		key = "pending-" + store.NewID("")
	}
	if s.st.ProviderKeyExists(providerKey) {
		providerKey = providerKey + "-" + store.NewID("")[2:6]
	}
	enc, _ := s.st.Encrypt(key)
	p := store.Provider{
		Name: body.Name, ProviderKey: providerKey, BaseURL: baseURL,
		ModelID: model, APIKeyEnc: enc, Remark: "从 live 配置导入",
	}
	saved, err := s.st.CreateProvider(p)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "STORE", err.Error(), "")
		return
	}
	s.st.AddLog("create", p.Name, true, "从 live 配置导入", "")
	writeJSON(w, http.StatusOK, s.providerPublic(saved))
}

// ---------- 备份 ----------

func (s *Server) listBackups(w http.ResponseWriter, r *http.Request) {
	out := make([]map[string]any, 0)
	for _, b := range s.st.ListBackups() {
		cfgText, authText, _ := core.ReadBackupPreview(s.st, b.ID)
		out = append(out, map[string]any{
			"id": b.ID, "createdAt": b.CreatedAt, "reason": b.Reason,
			"providerName": b.ProviderName, "configSize": b.ConfigSize, "authSize": b.AuthSize,
			"configPreview": cfgText, "authPreview": authText,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) backupNow(w http.ResponseWriter, r *http.Request) {
	meta, err := core.BackupFiles(s.st, s.files, "手动备份", "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "BACKUP_FAILED", err.Error(), "")
		return
	}
	cfgText, authText, _ := core.ReadBackupPreview(s.st, meta.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"id": meta.ID, "createdAt": meta.CreatedAt, "reason": meta.Reason,
		"providerName": meta.ProviderName, "configSize": meta.ConfigSize, "authSize": meta.AuthSize,
		"configPreview": cfgText, "authPreview": authText,
	})
}

func (s *Server) restoreBackup(w http.ResponseWriter, r *http.Request, id string) {
	if _, err := core.BackupFiles(s.st, s.files, "恢复前自动备份", ""); err != nil {
		writeErr(w, http.StatusInternalServerError, "BACKUP_FAILED", err.Error(), "")
		return
	}
	if err := core.RestoreBackup(s.st, s.files, id); err != nil {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", err.Error(), "")
		return
	}
	s.st.AddLog("restore", "", true, "恢复到备份 "+id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------- 路由表 ----------

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", s.getStatus)
	mux.HandleFunc("GET /api/float-status", s.getFloatStatus)
	mux.HandleFunc("GET /api/providers", s.listProviders)
	mux.HandleFunc("POST /api/providers", s.createProvider)
	mux.HandleFunc("PUT /api/providers/{id}", func(w http.ResponseWriter, r *http.Request) { s.updateProvider(w, r, r.PathValue("id")) })
	mux.HandleFunc("DELETE /api/providers/{id}", func(w http.ResponseWriter, r *http.Request) { s.deleteProvider(w, r, r.PathValue("id")) })
	mux.HandleFunc("POST /api/providers/{id}/online", func(w http.ResponseWriter, r *http.Request) { s.setOnline(w, r, r.PathValue("id")) })
	mux.HandleFunc("GET /api/providers/{id}/launch-command", func(w http.ResponseWriter, r *http.Request) { s.launchCommand(w, r, r.PathValue("id")) })
	mux.HandleFunc("POST /api/providers/{id}/test", func(w http.ResponseWriter, r *http.Request) { s.testProvider(w, r, r.PathValue("id")) })
	mux.HandleFunc("POST /api/router/apply", s.applyRouter)
	mux.HandleFunc("POST /api/models/lookup", s.listModels)
	mux.HandleFunc("POST /api/import-live", s.importLive)
	mux.HandleFunc("GET /api/presets", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, s.presets) })
	mux.HandleFunc("GET /api/backups", s.listBackups)
	mux.HandleFunc("POST /api/backups", s.backupNow)
	mux.HandleFunc("POST /api/backups/{id}/restore", func(w http.ResponseWriter, r *http.Request) { s.restoreBackup(w, r, r.PathValue("id")) })
	mux.HandleFunc("GET /api/activity-logs", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, s.st.ListLogs()) })

	// 前端静态托管（SPA fallback）
	mux.Handle("/", spaHandler(s.cfg.WebDir))
	return cors(s.authz(mux))
}

// spaHandler 静态文件 + SPA 回退到 index.html
func spaHandler(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		// 首页可能直接命中 FileServer，也必须禁用缓存；否则升级后浏览器会继续运行旧 JS。
		if path == "" || path == "index.html" {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
		}
		if path != "" {
			if info, err := os.Stat(dir + "/" + path); err == nil && !info.IsDir() {
				fs.ServeHTTP(w, r)
				return
			}
		}
		if _, err := os.Stat(dir + "/index.html"); err != nil {
			writeErr(w, http.StatusNotFound, "NO_FRONTEND", "前端产物不存在："+dir, "先执行 npm run build，或用 BASESWITCH_WEB_DIR 指定目录")
			return
		}
		// index.html 不缓存：保证发新版后浏览器立刻拿到新入口，
		// 避免旧 JS 调用已升级的接口（带 hash 的静态资源仍可长期缓存）
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		http.ServeFile(w, r, dir+"/index.html")
	})
}

func (s *Server) Start() error {
	addr := fmt.Sprintf(":%d", s.cfg.Port)
	log.Printf("[api] 管理后台监听 %s（前端入口 http://127.0.0.1:%d/）", addr, s.cfg.Port)
	return http.ListenAndServe(addr, s.Handler())
}
