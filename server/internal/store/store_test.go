package store

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func setup(t *testing.T) *Store {
	t.Helper()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestOpen_GeneratesMasterKeyAndToken(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	// master.key 自动生成
	info, err := os.Stat(filepath.Join(dir, "master.key"))
	if err != nil {
		t.Fatal("master.key 未生成")
	}
	// Windows 无 POSIX 权限位，仅在类 Unix 系统校验 0600
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("master.key 权限应为 0600，实际 %o", info.Mode().Perm())
	}
	// 路由 token 自动生成且稳定（重开不变）
	tok := st.RouterToken()
	if !strings.HasPrefix(tok, "bsk-") {
		t.Fatalf("token 前缀异常: %q", tok)
	}
	st2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st2.RouterToken() != tok {
		t.Fatal("重开后 token 应保持稳定")
	}
}

func TestOpen_BadMasterKeyEnv(t *testing.T) {
	t.Setenv("BASESWITCH_MASTER_KEY", "not-hex")
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("非法 master key 应报错")
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	st := setup(t)
	plain := "demo-test-abcdef123456"
	enc1, err := st.Encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	enc2, _ := st.Encrypt(plain)
	if enc1 == enc2 {
		t.Fatal("同一明文两次加密密文应不同（随机 nonce）")
	}
	got, err := st.Decrypt(enc1)
	if err != nil || got != plain {
		t.Fatalf("解密往返失败: %q %v", got, err)
	}
	// 跨实例（同一数据目录）可解
	st2, err := Open(st.dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err = st2.Decrypt(enc1)
	if err != nil || got != plain {
		t.Fatal("换实例后应能用同一 master.key 解密")
	}
	// 篡改密文应失败
	if _, err := st.Decrypt(enc1[:len(enc1)-4] + "AAAA"); err == nil {
		t.Fatal("篡改密文应解密失败")
	}
}

func TestMaskKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"demo-abcdefghijklmnop", "demo-a····mnop"},
		{"abcdefgh", "ab····"},
		{"ab", "····"},
		{"", "····"},
	}
	for _, c := range cases {
		if got := MaskKey(c.in); got != c.want {
			t.Errorf("MaskKey(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// 打码结果不得包含完整明文
	if strings.Contains(MaskKey("demo-abcdefghijklmnop"), "abcdefghij") {
		t.Error("打码泄漏了明文中段")
	}
}

func TestProviderCRUD(t *testing.T) {
	st := setup(t)
	p, err := st.CreateProvider(Provider{
		Name: "Moonshot", ProviderKey: "moonshot",
		BaseURL: "https://api.moonshot.cn/v1", ModelID: "kimi-k2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID == "" || p.CreatedAt == "" {
		t.Fatal("ID/CreatedAt 应自动填充")
	}
	if p.WireAPI != "responses" {
		t.Fatalf("WireAPI 默认应为 responses，实际 %q", p.WireAPI)
	}
	if !st.ProviderKeyExists("moonshot") {
		t.Fatal("ProviderKeyExists 应命中")
	}
	if _, ok := st.GetProvider(p.ID); !ok {
		t.Fatal("GetProvider 应命中")
	}

	updated, err := st.UpdateProvider(p.ID, func(pp *Provider) { pp.Online = true })
	if err != nil || !updated.Online {
		t.Fatal("UpdateProvider 失败")
	}
	if _, err := st.UpdateProvider("no-such", func(pp *Provider) {}); err == nil {
		t.Fatal("更新不存在供应商应报错")
	}

	if err := st.DeleteProvider(p.ID); err != nil {
		t.Fatal(err)
	}
	if len(st.ListProviders()) != 0 {
		t.Fatal("删除后应为空")
	}
	if err := st.DeleteProvider(p.ID); err == nil {
		t.Fatal("重复删除应报错")
	}
}

func TestProviderPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	st, _ := Open(dir)
	enc, _ := st.Encrypt("demo-persist")
	st.CreateProvider(Provider{Name: "A", ProviderKey: "a", APIKeyEnc: enc})

	st2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	list := st2.ListProviders()
	if len(list) != 1 {
		t.Fatal("重开后供应商丢失")
	}
	plain, err := st2.Decrypt(list[0].APIKeyEnc)
	if err != nil || plain != "demo-persist" {
		t.Fatal("重开后 Key 解密失败")
	}
}

func TestFindOnlineByModel(t *testing.T) {
	st := setup(t)
	on, _ := st.CreateProvider(Provider{Name: "在线", ProviderKey: "on", ModelID: "kimi-k2", Online: true})
	st.CreateProvider(Provider{Name: "离线", ProviderKey: "off", ModelID: "deepseek-v3", Online: false})

	if got, ok := st.FindOnlineByModel("kimi-k2"); !ok || got.ID != on.ID {
		t.Fatal("在线模型应命中")
	}
	if _, ok := st.FindOnlineByModel("deepseek-v3"); ok {
		t.Fatal("离线供应商不应被路由命中")
	}
	if _, ok := st.FindOnlineByModel("gpt-5"); ok {
		t.Fatal("未知模型不应命中")
	}
	if len(st.OnlineProviders()) != 1 {
		t.Fatal("OnlineProviders 只应返回在线者")
	}
}

func TestAddLogCap500(t *testing.T) {
	st := setup(t)
	for i := 0; i < 510; i++ {
		st.AddLog("test", "p", true, "", "")
	}
	logs := st.ListLogs()
	if len(logs) != 500 {
		t.Fatalf("日志应截断到 500 条，实际 %d", len(logs))
	}
	// 最新在前
	if logs[0].CreatedAt < logs[len(logs)-1].CreatedAt {
		t.Fatal("日志应按时间倒序")
	}
}

func TestAddBackupCap10(t *testing.T) {
	st := setup(t)
	for i := 0; i < 12; i++ {
		st.AddBackup(BackupMeta{Reason: "r"})
	}
	if n := len(st.ListBackups()); n != 10 {
		t.Fatalf("备份元数据应截断到 10 条，实际 %d", n)
	}
}
