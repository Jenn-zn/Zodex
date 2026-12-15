// Codex 配置文件的外科式读写：
// - 只替换路由相关字段，用户手写的 MCP、审批策略等配置逐字节保留
// - 原子写入 + 权限 0600
package core

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// RouterProviderKey 聚合端点在 config.toml 中的供应商表名
const RouterProviderKey = "baseswitch-router"

var (
	reTableHeader = regexp.MustCompile(`^\s*\[`)
	reTopKey      = regexp.MustCompile(`^\s*([A-Za-z0-9_-]+)\s*=`)
)

func isTableHeader(line string) bool { return reTableHeader.MatchString(line) }

func keyOfLine(line string) string {
	m := reTopKey.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	return m[1]
}

func atomicWrite(path string, content string) error {
	tmp := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	// Windows 上 rename 不能覆盖已存在文件，先移除目标（已有外部备份兜底）
	if _, err := os.Stat(path); err == nil {
		if err := os.Remove(path); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	return os.Rename(tmp, path)
}

// ValidateTOML 轻量结构校验：表头括号配对、顶层键在首个表之前、字符串引号配对
func ValidateTOML(content string) error {
	sc := bufio.NewScanner(strings.NewReader(content))
	seenTable := false
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if !strings.Contains(line, "]") {
				return fmt.Errorf("第 %d 行：表头缺少右括号", lineNo)
			}
			seenTable = true
			continue
		}
		if strings.Contains(line, "=") {
			if seenTable {
				// 表内键合法，跳过
			}
			// 粗校验双引号配对
			if strings.Count(line, "\"")%2 != 0 {
				return fmt.Errorf("第 %d 行：双引号未配对", lineNo)
			}
			continue
		}
		return fmt.Errorf("第 %d 行：无法解析的内容 %q", lineNo, line)
	}
	return nil
}

// ApplyRouterToTOML 把 config.toml 指向聚合端点（外科式改写）
// modelName：写入顶层 model 的值（通常为任一在线基模的模型 ID）
func ApplyRouterToTOML(original, routerEndpoint, modelName string) string {
	lines := strings.Split(original, "\n")

	// 顶层要写入的键值
	topKV := map[string]string{
		"model_provider":             fmt.Sprintf("model_provider = \"%s\"", RouterProviderKey),
		"model":                      fmt.Sprintf("model = \"%s\"", modelName),
		"cli_auth_credentials_store": `cli_auth_credentials_store = "file"`,
		"preferred_auth_method":      `preferred_auth_method = "apikey"`,
	}
	// 供应商表字段
	tableKV := map[string]string{
		"name":                 `name = "BaseSwitch Router"`,
		"base_url":             fmt.Sprintf("base_url = \"%s\"", routerEndpoint),
		"wire_api":             `wire_api = "responses"`,
		"requires_openai_auth": `requires_openai_auth = true`,
	}

	// 找到第一个表头的位置（顶层区边界）
	firstTable := len(lines)
	for i, l := range lines {
		if isTableHeader(l) {
			firstTable = i
			break
		}
	}

	// --- 改写顶层区 ---
	top := make([]string, 0, firstTable+len(topKV))
	written := map[string]bool{}
	for _, l := range lines[:firstTable] {
		k := keyOfLine(l)
		if v, ok := topKV[k]; ok {
			top = append(top, v)
			written[k] = true
			continue
		}
		top = append(top, l)
	}
	// 顶层区缺失的键：追加到顶层区末尾（去掉尾部空行后追加）
	for len(top) > 0 && strings.TrimSpace(top[len(top)-1]) == "" {
		top = top[:len(top)-1]
	}
	for _, k := range []string{"model_provider", "model", "cli_auth_credentials_store", "preferred_auth_method"} {
		if !written[k] {
			top = append(top, topKV[k])
		}
	}
	top = append(top, "")

	// --- 改写表区：定位 [model_providers.baseswitch-router] ---
	header := "[" + "model_providers." + RouterProviderKey + "]"
	rest := lines[firstTable:]
	start := -1
	end := len(rest)
	for i, l := range rest {
		if strings.TrimSpace(l) == header {
			start = i
			break
		}
	}
	if start >= 0 {
		for j := start + 1; j < len(rest); j++ {
			if isTableHeader(rest[j]) {
				end = j
				break
			}
		}
	}

	var out []string
	if start == -1 {
		// 表不存在：整体追加到文件末尾
		out = append(out, top...)
		out = append(out, rest...)
		for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			out = out[:len(out)-1]
		}
		out = append(out, "", header,
			tableKV["name"], tableKV["base_url"], tableKV["wire_api"], tableKV["requires_openai_auth"], "")
	} else {
		// 表存在：只替换目标字段，其他行保留
		block := []string{header}
		wroteField := map[string]bool{}
		for _, l := range rest[start+1 : end] {
			k := keyOfLine(l)
			if v, ok := tableKV[k]; ok {
				block = append(block, v)
				wroteField[k] = true
				continue
			}
			block = append(block, l)
		}
		for _, k := range []string{"name", "base_url", "wire_api", "requires_openai_auth"} {
			if !wroteField[k] {
				block = append(block, tableKV[k])
			}
		}
		out = append(out, top...)
		out = append(out, rest[:start]...)
		out = append(out, block...)
		out = append(out, rest[end:]...)
	}
	return strings.Join(out, "\n")
}

// ReadTopKey 从 config.toml 顶层读取一个字符串键（用于状态识别）
func ReadTopKey(content, key string) string {
	sc := bufio.NewScanner(strings.NewReader(content))
	re := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=\s*"([^"]*)"`)
	for sc.Scan() {
		line := sc.Text()
		if isTableHeader(line) {
			break // 只读顶层区
		}
		if m := re.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	return ""
}

// SetTopString sets a quoted string key in the TOML top-level section,
// preserving all unrelated lines and table contents.
func SetTopString(content, key, value string) string {
	lines := strings.Split(content, "\n")
	firstTable := len(lines)
	for i, line := range lines {
		if isTableHeader(line) {
			firstTable = i
			break
		}
	}

	quoted := key + " = " + strconv.Quote(value)
	for i := 0; i < firstTable; i++ {
		if keyOfLine(lines[i]) == key {
			lines[i] = quoted
			return strings.Join(lines, "\n")
		}
	}

	top := append([]string(nil), lines[:firstTable]...)
	for len(top) > 0 && strings.TrimSpace(top[len(top)-1]) == "" {
		top = top[:len(top)-1]
	}
	top = append(top, quoted, "")
	return strings.Join(append(top, lines[firstTable:]...), "\n")
}

// ReadProviderBaseURL 读取指定供应商表的 base_url
func ReadProviderBaseURL(content, providerKey string) string {
	header := "[model_providers." + providerKey + "]"
	sc := bufio.NewScanner(strings.NewReader(content))
	inTable := false
	re := regexp.MustCompile(`^\s*base_url\s*=\s*"([^"]*)"`)
	for sc.Scan() {
		line := sc.Text()
		if isTableHeader(line) {
			inTable = strings.TrimSpace(line) == header
			continue
		}
		if inTable {
			if m := re.FindStringSubmatch(line); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

// WriteAuthJSON 只改 auth.json 的 OPENAI_API_KEY / auth_mode 两个键，其余保留
func WriteAuthJSON(original []byte, token string) ([]byte, error) {
	var obj map[string]any
	if len(strings.TrimSpace(string(original))) > 0 {
		if err := json.Unmarshal(original, &obj); err != nil {
			return nil, fmt.Errorf("auth.json 解析失败：%w", err)
		}
	}
	if obj == nil {
		obj = map[string]any{}
	}
	obj["auth_mode"] = "apikey"
	obj["OPENAI_API_KEY"] = token
	return json.MarshalIndent(obj, "", "  ")
}

// ReadAuthKey 读取 auth.json 中的 OPENAI_API_KEY
func ReadAuthKey(raw []byte) string {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	if v, ok := obj["OPENAI_API_KEY"].(string); ok {
		return v
	}
	return ""
}

// CodexFiles 配置目录下两个文件的路径
type CodexFiles struct {
	Home   string
	Config string
	Auth   string
}

func NewCodexFiles(home string) CodexFiles {
	return CodexFiles{
		Home:   home,
		Config: filepath.Join(home, "config.toml"),
		Auth:   filepath.Join(home, "auth.json"),
	}
}

// WriteConfig 原子写 config.toml
func (f CodexFiles) WriteConfig(content string) error {
	if err := os.MkdirAll(f.Home, 0o755); err != nil {
		return err
	}
	return atomicWrite(f.Config, content)
}

// WriteAuth 原子写 auth.json
func (f CodexFiles) WriteAuth(raw []byte) error {
	if err := os.MkdirAll(f.Home, 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp.%d", f.Auth, os.Getpid())
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if _, err := os.Stat(f.Auth); err == nil {
		if err := os.Remove(f.Auth); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	return os.Rename(tmp, f.Auth)
}
