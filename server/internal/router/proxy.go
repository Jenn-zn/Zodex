// 聚合路由：Codex 只需指向本端点一次
// - POST /v1/responses 等：按请求体 model 字段路由到对应在线基模，注入该基模的 Key
// - GET  /v1/models        ：聚合返回全部在线基模的模型列表
// - 鉴权：Authorization: Bearer <routerToken>（auth.json 中写入的就是它）
package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"baseswitch/internal/config"
	"baseswitch/internal/store"
)

type Server struct {
	cfg    *config.Config
	st     *store.Store
	client *http.Client
}

func NewServer(cfg *config.Config, st *store.Store) *Server {
	return &Server{
		cfg: cfg,
		st:  st,
		client: &http.Client{
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				DialContext: (&net.Dialer{
					Timeout:   10 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				ResponseHeaderTimeout: 120 * time.Second,
				MaxIdleConns:          32,
			},
			// 流式响应（SSE）不能设整体超时
		},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/", s.handleV1)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
	return mux
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{"message": msg, "type": "baseswitch_router_error"},
	})
}

func (s *Server) authorized(r *http.Request) bool {
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer ") == s.st.RouterToken()
	}
	// 兼容 x-api-key 形式
	return r.Header.Get("x-api-key") == s.st.RouterToken()
}

func (s *Server) handleV1(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		writeErr(w, http.StatusUnauthorized, "聚合端点鉴权失败：请通过本工具重新应用配置")
		return
	}
	// 模型列表：聚合所有在线基模
	if r.Method == http.MethodGet && (r.URL.Path == "/v1/models" || r.URL.Path == "/v1/models/") {
		s.handleModels(w)
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}

	// 读请求体取 model 字段
	body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "读取请求体失败")
		return
	}
	var probe struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(body, &probe); err != nil || probe.Model == "" {
		writeErr(w, http.StatusBadRequest, "请求体缺少 model 字段")
		return
	}

	// 修复无 call_id 的工具输出项（Codex goals/压缩流程会产生这种项，
	// 上游网关在 HTTP 模式下严格校验并拒绝），转换为普通 user 消息保留内容
	if strings.HasSuffix(r.URL.Path, "/responses") {
		body = sanitizeResponsesBody(body)
	}

	p, ok := s.st.FindOnlineByModel(probe.Model)
	if !ok {
		online := s.st.OnlineProviders()
		models := make([]string, 0, len(online))
		for _, op := range online {
			models = append(models, op.ModelID)
		}
		writeErr(w, http.StatusNotFound,
			fmt.Sprintf("模型 %q 不在在线基模中（当前在线：%s）", probe.Model, strings.Join(models, ", ")))
		return
	}

	apiKey, err := s.st.Decrypt(p.APIKeyEnc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "密钥解密失败")
		return
	}

	// 拼接上游地址：base_url 已含 /v1 时去掉入站路径的 /v1 前缀
	base := strings.TrimRight(p.BaseURL, "/")
	path := r.URL.Path
	if strings.HasSuffix(base, "/v1") {
		path = strings.TrimPrefix(path, "/v1")
	}
	upstream := base + path
	if r.URL.RawQuery != "" {
		upstream += "?" + r.URL.RawQuery
	}

	upReq, err := http.NewRequestWithContext(r.Context(), r.Method, upstream, bytes.NewReader(body))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "构造上游请求失败")
		return
	}
	// 透传必要头，替换鉴权
	for _, h := range []string{"Content-Type", "Accept", "User-Agent", "OpenAI-Beta", "session_id"} {
		if v := r.Header.Get(h); v != "" {
			upReq.Header.Set(h, v)
		}
	}
	upReq.Header.Set("Authorization", "Bearer "+apiKey)
	upReq.Header.Set("Accept-Encoding", "identity") // SSE 不做压缩，直接透传

	reqStart := time.Now()
	resp, err := s.client.Do(upReq)
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Sprintf("上游请求失败：%v", err))
		return
	}
	defer resp.Body.Close()
	// Do 返回即收到响应头：首字节延迟（TTFB）至此确定；
	// 全程耗时在下方流式透传结束后记录（供悬浮窗展示当前基模速度）
	ttfbMs := time.Since(reqStart).Milliseconds()

	// 透传响应头（跳过长连接相关）
	for k, vs := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "connection" || lk == "transfer-encoding" || lk == "content-length" || lk == "content-encoding" {
			continue
		}
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)

	// 流式透传：SSE 逐段 flush
	flusher, canFlush := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if err != nil {
			s.st.RecordRequest(probe.Model, ttfbMs, time.Since(reqStart).Milliseconds())
			return
		}
	}
}

// sanitizeResponsesBody 把缺少 call_id 的 function_call_output /
// custom_tool_call_output 输入项改写成普通 user 消息。
// 背景：Codex 的 goals 特性与压缩续写会在 input 中注入没有 call_id 的
// 工具输出项；Responses 网关在 HTTP 模式下要求每个 function_call_output
// 必须带 call_id 且有对应的 function_call / item_reference，否则整请求被拒。
// 转换为消息后内容完整保留，语义上对模型等价于一段上下文说明。
func sanitizeResponsesBody(body []byte) []byte {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return body
	}
	input, ok := req["input"].([]any)
	if !ok {
		return body
	}
	changed := false
	for i, it := range input {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		t, _ := m["type"].(string)
		if t != "function_call_output" && t != "custom_tool_call_output" {
			continue
		}
		if cid, _ := m["call_id"].(string); cid != "" {
			continue
		}
		var text string
		switch out := m["output"].(type) {
		case string:
			text = out
		default:
			if b, err := json.Marshal(out); err == nil {
				text = string(b)
			}
		}
		if name, _ := m["name"].(string); name != "" {
			text = "[tool output: " + name + "]\n" + text
		}
		input[i] = map[string]any{
			"type": "message",
			"role": "user",
			"content": []any{
				map[string]any{"type": "input_text", "text": text},
			},
		}
		changed = true
	}
	if !changed {
		return body
	}
	fixed, err := json.Marshal(req)
	if err != nil {
		return body
	}
	log.Printf("[router] 已转换 %s 中缺失 call_id 的工具输出项", req["model"])
	return fixed
}

// handleModels 聚合在线基模的模型列表（OpenAI /v1/models 格式）
func (s *Server) handleModels(w http.ResponseWriter) {
	online := s.st.OnlineProviders()
	data := make([]map[string]any, 0, len(online))
	for _, p := range online {
		data = append(data, map[string]any{
			"id":       p.ModelID,
			"object":   "model",
			"created":  time.Now().Unix(),
			"owned_by": p.ProviderKey,
		})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
}

func (s *Server) Start() error {
	addr := fmt.Sprintf(":%d", s.cfg.RouterPort)
	log.Printf("[router] 聚合端点监听 %s（Codex 指向 %s）", addr, s.cfg.RouterEndpoint())
	return http.ListenAndServe(addr, s.Handler())
}
