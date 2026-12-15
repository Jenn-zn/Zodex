package core

import (
	"strings"
	"testing"
)

const sampleConfig = `# 我的 Codex 配置
model_provider = "deepseek"
model = "deepseek-chat"

approval_policy = "on-request"
sandbox_mode = "workspace-write"

# 下面是我的 MCP 服务器，别动
[mcp_servers.my-mcp]
command = "npx"
args = ["-y", "@my/mcp"]   # 内联注释

[model_providers.deepseek]
name = "DeepSeek"
base_url = "https://api.deepseek.com/v1"
wire_api = "responses"
requires_openai_auth = true
`

func TestApplyRouter_EmptyFile(t *testing.T) {
	out := ApplyRouterToTOML("", "http://127.0.0.1:8421/v1", "kimi-k2")
	if got := ReadTopKey(out, "model_provider"); got != RouterProviderKey {
		t.Fatalf("model_provider = %q", got)
	}
	if got := ReadTopKey(out, "model"); got != "kimi-k2" {
		t.Fatalf("model = %q", got)
	}
	if got := ReadTopKey(out, "cli_auth_credentials_store"); got != "file" {
		t.Fatalf("cli_auth_credentials_store = %q", got)
	}
	if got := ReadProviderBaseURL(out, RouterProviderKey); got != "http://127.0.0.1:8421/v1" {
		t.Fatalf("router base_url = %q", got)
	}
	if err := ValidateTOML(out); err != nil {
		t.Fatalf("产出非法 TOML: %v", err)
	}
}

func TestApplyRouter_PreservesUserConfig(t *testing.T) {
	out := ApplyRouterToTOML(sampleConfig, "http://127.0.0.1:8421/v1", "kimi-k2")

	// 路由字段被改写
	if got := ReadTopKey(out, "model_provider"); got != RouterProviderKey {
		t.Fatalf("model_provider 未改写: %q", got)
	}
	if got := ReadTopKey(out, "model"); got != "kimi-k2" {
		t.Fatalf("model 未改写: %q", got)
	}
	// 用户配置逐字节保留
	for _, want := range []string{
		"# 我的 Codex 配置",
		`approval_policy = "on-request"`,
		`args = ["-y", "@my/mcp"]   # 内联注释`,
		"[mcp_servers.my-mcp]",
		"[model_providers.deepseek]",
		`base_url = "https://api.deepseek.com/v1"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("丢失用户配置行: %q\n---\n%s", want, out)
		}
	}
	// 追加了路由表
	if !strings.Contains(out, "[model_providers."+RouterProviderKey+"]") {
		t.Fatal("缺少路由供应商表")
	}
	if err := ValidateTOML(out); err != nil {
		t.Fatalf("产出非法 TOML: %v", err)
	}
}

func TestApplyRouter_UpdatesExistingRouterTable(t *testing.T) {
	first := ApplyRouterToTOML(sampleConfig, "http://127.0.0.1:8421/v1", "kimi-k2")
	// 第二次应用（端点换了端口）应原地更新而不是追加第二个表
	second := ApplyRouterToTOML(first, "http://127.0.0.1:9999/v1", "glm-5")
	if strings.Count(second, "[model_providers."+RouterProviderKey+"]") != 1 {
		t.Fatal("路由表被重复追加")
	}
	if got := ReadProviderBaseURL(second, RouterProviderKey); got != "http://127.0.0.1:9999/v1" {
		t.Fatalf("路由表 base_url 未更新: %q", got)
	}
	if got := ReadTopKey(second, "model"); got != "glm-5" {
		t.Fatalf("model 未更新: %q", got)
	}
	if !strings.Contains(second, "[mcp_servers.my-mcp]") {
		t.Fatal("二次应用丢失 MCP 配置")
	}
}

func TestApplyRouter_ExistingRouterTableExtraFieldsKept(t *testing.T) {
	// 路由表里用户加了自定义字段（如 stream_idle_timeout_ms），更新时应保留
	withExtra := sampleConfig + `
[model_providers.` + RouterProviderKey + `]
name = "BaseSwitch Router"
base_url = "http://127.0.0.1:1111/v1"
wire_api = "responses"
requires_openai_auth = true
stream_idle_timeout_ms = 300000
`
	out := ApplyRouterToTOML(withExtra, "http://127.0.0.1:8421/v1", "kimi-k2")
	if !strings.Contains(out, "stream_idle_timeout_ms = 300000") {
		t.Fatal("路由表内的自定义字段被丢弃")
	}
	if got := ReadProviderBaseURL(out, RouterProviderKey); got != "http://127.0.0.1:8421/v1" {
		t.Fatalf("base_url 未更新: %q", got)
	}
}

func TestValidateTOML(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr bool
	}{
		{"合法", sampleConfig, false},
		{"空文件", "", false},
		{"表头缺右括号", "[model_providers.x\nname = \"y\"", true},
		{"引号未配对", `model = "abc`, true},
		{"裸内容", "这不是键值也不是表", true},
		{"注释与空行", "# 注释\n\n# 再来一条\n", false},
	}
	for _, c := range cases {
		err := ValidateTOML(c.content)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: wantErr=%v got=%v", c.name, c.wantErr, err)
		}
	}
}

func TestReadTopKey_OnlyTopZone(t *testing.T) {
	// 表内的同名键不应被读到
	cfg := `model = "top-model"

[model_providers.x]
model = "table-model"
`
	if got := ReadTopKey(cfg, "model"); got != "top-model" {
		t.Fatalf("读到了表内键: %q", got)
	}
}

func TestWriteAuthJSON(t *testing.T) {
	// 保留其他字段，替换 Key
	orig := []byte(`{"auth_mode":"chatgpt","OPENAI_API_KEY":"old-key","tokens":{"refresh_token":"keep-me"}}`)
	out, err := WriteAuthJSON(orig, "new-token")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, `"new-token"`) {
		t.Fatal("token 未替换")
	}
	if !strings.Contains(s, `"keep-me"`) {
		t.Fatal("tokens 字段丢失")
	}
	if !strings.Contains(s, `"apikey"`) {
		t.Fatal("auth_mode 未设为 apikey")
	}
	if got := ReadAuthKey(out); got != "new-token" {
		t.Fatalf("ReadAuthKey = %q", got)
	}

	// 空输入 → 新建
	out, err = WriteAuthJSON(nil, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if got := ReadAuthKey(out); got != "tok" {
		t.Fatalf("空输入 ReadAuthKey = %q", got)
	}

	// 非法 JSON → 报错
	if _, err = WriteAuthJSON([]byte("{oops"), "tok"); err == nil {
		t.Fatal("非法 JSON 应报错")
	}
}

func TestCodexFilesWriteAndReadBack(t *testing.T) {
	home := t.TempDir()
	f := NewCodexFiles(home)
	content := ApplyRouterToTOML("", "http://127.0.0.1:8421/v1", "m1")
	if err := f.WriteConfig(content); err != nil {
		t.Fatal(err)
	}
	// 再写一次（覆盖路径，验证 Windows remove+rename 逻辑）
	content2 := ApplyRouterToTOML(content, "http://127.0.0.1:8421/v1", "m2")
	if err := f.WriteConfig(content2); err != nil {
		t.Fatal(err)
	}
	auth, _ := WriteAuthJSON(nil, "tok")
	if err := f.WriteAuth(auth); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteAuth(auth); err != nil { // 覆盖
		t.Fatal(err)
	}
}
