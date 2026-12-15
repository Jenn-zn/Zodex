// 持久化存储：JSON 文件 + AES-GCM 加密 Key + 原子写入
// 规模小（几十个供应商、几百条日志），无外部依赖，容器内零配置
package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Provider struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	ProviderKey  string       `json:"providerKey"`
	BaseURL      string       `json:"baseUrl"`
	ModelID      string       `json:"modelId"`
	APIKeyEnc    string       `json:"apiKeyEnc"` // AES-GCM 密文（base64）
	Remark       string       `json:"remark"`
	WireAPI      string       `json:"wireApi"`
	Online       bool         `json:"online"`
	LatencyMs    *int64       `json:"latencyMs"`
	LastTestedAt string       `json:"lastTestedAt,omitempty"`
	CreatedAt    string       `json:"createdAt"`
	Params       *ModelParams `json:"params,omitempty"` // 高级模型参数；nil = 全部跟随目录模板默认值
}

// ModelParams 高级模型参数（对应 Codex 模型目录条目字段，全部指针：
// nil = 不改动该字段，一键应用时只把显式设置的值写进目录）。
type ModelParams struct {
	ToolMode                   *string `json:"toolMode,omitempty"`                   // "null"=标准工具调用 | "code_mode_only"
	UseResponsesLite           *bool   `json:"useResponsesLite,omitempty"`           // 精简响应协议
	ShellType                  *string `json:"shellType,omitempty"`                  // "unified_exec" | "shell_command"
	ApplyPatchToolType         *string `json:"applyPatchToolType,omitempty"`         // "null"=关闭 | "freeform"
	TruncationMode             *string `json:"truncationMode,omitempty"`             // 截断模式，目前为 "bytes"
	TruncationLimit            *int    `json:"truncationLimit,omitempty"`            // 截断阈值（字节），调小省 token
	ContextWindow              *int    `json:"contextWindow,omitempty"`              // 上下文窗口
	MaxContextWindow           *int    `json:"maxContextWindow,omitempty"`           // 最大上下文窗口
	AutoCompactTokenLimit      *int    `json:"autoCompactTokenLimit,omitempty"`      // 自动压缩阈值，经验值=窗口85%
	DefaultReasoningLevel      *string `json:"defaultReasoningLevel,omitempty"`      // low|medium|high|max
	SupportsReasoningSummaries *bool   `json:"supportsReasoningSummaries,omitempty"` // 思考摘要：开了更慢更贵
	SupportsSearchTool         *bool   `json:"supportsSearchTool,omitempty"`         // 联网搜索工具声明
	InputModalities            *string `json:"inputModalities,omitempty"`            // "text" 或 "text,image"
}

// HasAny 是否显式设置了至少一项参数
func (mp *ModelParams) HasAny() bool {
	return mp != nil && *mp != (ModelParams{})
}

// RequestStat 最近一次经过聚合路由的请求统计（内存态，不落盘）
type RequestStat struct {
	Model   string `json:"model"`
	TTFBMs  int64  `json:"ttfbMs"`  // 首字节延迟
	TotalMs int64  `json:"totalMs"` // 全程耗时（流式为整个流）
	At      string `json:"at"`
}

type ActivityLog struct {
	ID           string `json:"id"`
	CreatedAt    string `json:"createdAt"`
	Action       string `json:"action"` // online/offline/apply/restore/test/create/delete
	ProviderName string `json:"providerName"`
	OK           bool   `json:"ok"`
	Detail       string `json:"detail,omitempty"`
	Error        string `json:"error,omitempty"`
}

type BackupMeta struct {
	ID           string `json:"id"`
	CreatedAt    string `json:"createdAt"`
	Reason       string `json:"reason"`
	ProviderName string `json:"providerName"`
	ConfigSize   int64  `json:"configSize"`
	AuthSize     int64  `json:"authSize"`
}

type dataFile struct {
	Providers   []Provider   `json:"providers"`
	Logs        []ActivityLog `json:"logs"`
	Backups     []BackupMeta `json:"backups"`
	RouterToken string        `json:"routerToken"` // Codex → 聚合端点 的鉴权 token
}

type Store struct {
	dir       string
	file      string
	backupDir string
	mu        sync.Mutex
	data      dataFile
	gcm       cipher.AEAD
	lastReq   *RequestStat // 内存态：最近一次路由请求统计
}

func nowISO() string { return time.Now().Format(time.RFC3339) }

func NewID(prefix string) string {
	b := make([]byte, 6)
	rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

// Open 初始化数据目录、加载或创建数据文件、准备加密器
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "backups"), 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, file: filepath.Join(dir, "baseswitch.json"), backupDir: filepath.Join(dir, "backups")}

	// 加密主密钥：环境变量优先，否则首启生成并落盘（0600）
	keyHex := os.Getenv("BASESWITCH_MASTER_KEY")
	var key []byte
	if keyHex != "" {
		k, err := hex.DecodeString(keyHex)
		if err != nil || len(k) != 32 {
			return nil, fmt.Errorf("BASESWITCH_MASTER_KEY 必须是 64 位十六进制字符串（32 字节）")
		}
		key = k
	} else {
		keyFile := filepath.Join(dir, "master.key")
		if raw, err := os.ReadFile(keyFile); err == nil {
			key, err = hex.DecodeString(string(raw))
			if err != nil || len(key) != 32 {
				return nil, fmt.Errorf("master.key 内容损坏")
			}
		} else {
			key = make([]byte, 32)
			if _, err := rand.Read(key); err != nil {
				return nil, err
			}
			if err := os.WriteFile(keyFile, []byte(hex.EncodeToString(key)), 0o600); err != nil {
				return nil, err
			}
		}
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	s.gcm, err = cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// 加载数据文件（不存在则初始化）
	if raw, err := os.ReadFile(s.file); err == nil {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("数据文件损坏：%w", err)
		}
	} else {
		s.data = dataFile{RouterToken: NewID("bsk")}
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	if s.data.RouterToken == "" {
		s.data.RouterToken = NewID("bsk")
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// 原子写入：临时文件 + rename，避免半写损坏
func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.file)
}

func (s *Store) Encrypt(plain string) (string, error) {
	nonce := make([]byte, s.gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(s.gcm.Seal(nonce, nonce, []byte(plain), nil)), nil
}

func (s *Store) Decrypt(enc string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	ns := s.gcm.NonceSize()
	if len(raw) < ns {
		return "", errors.New("密文过短")
	}
	plain, err := s.gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// RecordRequest 记录一次路由请求统计（内存态，供悬浮窗/状态展示）
func (s *Store) RecordRequest(model string, ttfbMs, totalMs int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastReq = &RequestStat{Model: model, TTFBMs: ttfbMs, TotalMs: totalMs, At: nowISO()}
}

// LastRequest 读取最近一次路由请求统计
func (s *Store) LastRequest() (RequestStat, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastReq == nil {
		return RequestStat{}, false
	}
	return *s.lastReq, true
}

func MaskKey(key string) string {
	if len(key) <= 8 {
		if len(key) <= 2 {
			return "····"
		}
		return key[:2] + "····"
	}
	return key[:6] + "····" + key[len(key)-4:]
}

// ---------------- Providers ----------------

func (s *Store) ListProviders() []Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Provider, len(s.data.Providers))
	copy(out, s.data.Providers)
	return out
}

func (s *Store) GetProvider(id string) (Provider, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.data.Providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

func (s *Store) ProviderKeyExists(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.data.Providers {
		if p.ProviderKey == key {
			return true
		}
	}
	return false
}

func (s *Store) CreateProvider(p Provider) (Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = NewID("p")
	}
	if p.CreatedAt == "" {
		p.CreatedAt = nowISO()
	}
	if p.WireAPI == "" {
		p.WireAPI = "responses"
	}
	s.data.Providers = append(s.data.Providers, p)
	return p, s.saveLocked()
}

func (s *Store) UpdateProvider(id string, fn func(*Provider)) (Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Providers {
		if s.data.Providers[i].ID == id {
			fn(&s.data.Providers[i])
			return s.data.Providers[i], s.saveLocked()
		}
	}
	return Provider{}, errors.New("供应商不存在")
}

func (s *Store) DeleteProvider(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.data.Providers {
		if p.ID == id {
			s.data.Providers = append(s.data.Providers[:i], s.data.Providers[i+1:]...)
			return s.saveLocked()
		}
	}
	return errors.New("供应商不存在")
}

// OnlineProviders 返回全部在线供应商（路由表数据源）
func (s *Store) OnlineProviders() []Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Provider
	for _, p := range s.data.Providers {
		if p.Online {
			out = append(out, p)
		}
	}
	return out
}

// FindOnlineByModel 按模型 ID 在在线基模中路由
func (s *Store) FindOnlineByModel(modelID string) (Provider, bool) {
	for _, p := range s.OnlineProviders() {
		if p.ModelID == modelID {
			return p, true
		}
	}
	return Provider{}, false
}

// ---------------- Logs ----------------

func (s *Store) AddLog(action, providerName string, ok bool, detail, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Logs = append([]ActivityLog{{
		ID: NewID("log"), CreatedAt: nowISO(), Action: action,
		ProviderName: providerName, OK: ok, Detail: detail, Error: errMsg,
	}}, s.data.Logs...)
	if len(s.data.Logs) > 500 {
		s.data.Logs = s.data.Logs[:500]
	}
	s.saveLocked()
}

func (s *Store) ListLogs() []ActivityLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ActivityLog, len(s.data.Logs))
	copy(out, s.data.Logs)
	return out
}

// ---------------- Backups ----------------

func (s *Store) BackupDir() string { return s.backupDir }

func (s *Store) AddBackup(meta BackupMeta) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if meta.ID == "" {
		meta.ID = NewID("bk")
	}
	if meta.CreatedAt == "" {
		meta.CreatedAt = nowISO()
	}
	s.data.Backups = append([]BackupMeta{meta}, s.data.Backups...)
	// 仅保留最近 10 份元数据（目录清理由调用方做）
	if len(s.data.Backups) > 10 {
		s.data.Backups = s.data.Backups[:10]
	}
	s.saveLocked()
}

func (s *Store) ListBackups() []BackupMeta {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]BackupMeta, len(s.data.Backups))
	copy(out, s.data.Backups)
	return out
}

func (s *Store) RouterToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.RouterToken
}
