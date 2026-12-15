package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func TestBackupAndPreview(t *testing.T) {
	st := setupStore(t)
	home := t.TempDir()
	f := NewCodexFiles(home)

	cfg := ApplyRouterToTOML("", "http://127.0.0.1:8421/v1", "m1")
	if err := f.WriteConfig(cfg); err != nil {
		t.Fatal(err)
	}
	auth, _ := WriteAuthJSON([]byte(`{"tokens":{"x":"y"}}`), "demo-secret-real-key-12345")
	if err := f.WriteAuth(auth); err != nil {
		t.Fatal(err)
	}

	meta, err := BackupFiles(st, f, "测试备份", "")
	if err != nil {
		t.Fatal(err)
	}
	if meta.ConfigSize == 0 || meta.AuthSize == 0 {
		t.Fatal("备份大小未记录")
	}

	cfgText, authText, err := ReadBackupPreview(st, meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfgText, "baseswitch-router") {
		t.Fatal("备份 config 内容不对")
	}
	// 备份中的 Key 必须打码，不得出现明文
	if strings.Contains(authText, "demo-secret-real-key-12345") {
		t.Fatal("备份中泄露了明文 Key")
	}
	if !strings.Contains(authText, "····") {
		t.Fatal("备份中的 Key 未打码")
	}

	// 恢复：config 回滚
	if err := f.WriteConfig("model = \"changed\"\n"); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(st, f, meta.ID); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(f.Config)
	if !strings.Contains(string(raw), "baseswitch-router") {
		t.Fatal("恢复后 config 未回滚")
	}
}

func TestRestoreBackup_NotFound(t *testing.T) {
	st := setupStore(t)
	if err := RestoreBackup(st, NewCodexFiles(t.TempDir()), "no-such-id"); err == nil {
		t.Fatal("不存在的备份应报错")
	}
}

func TestPruneBackupsKeepsTen(t *testing.T) {
	st := setupStore(t)
	f := NewCodexFiles(t.TempDir())
	f.WriteConfig("model = \"x\"\n")
	for i := 0; i < 12; i++ {
		if _, err := BackupFiles(st, f, "批量", ""); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(st.ListBackups()); n > 10 {
		t.Fatalf("备份元数据超限: %d", n)
	}
	entries, _ := os.ReadDir(st.BackupDir())
	if len(entries) > 10 {
		t.Fatalf("备份目录未清理: %d", len(entries))
	}
	// 目录名不能穿越
	if _, _, err := ReadBackupPreview(st, "../.."); err == nil {
		// Clean 后仍在 backups 下，读到的是不存在目录 → 报错
		t.Fatal("路径穿越应报错")
	}
	_ = filepath.Join
}
