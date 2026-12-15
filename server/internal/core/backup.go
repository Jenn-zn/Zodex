// 备份与恢复：切换/应用前自动快照 config.toml + auth.json
package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"baseswitch/internal/store"
)

// BackupFiles 把当前 live 配置快照到 backups/<id>/，并登记元数据
func BackupFiles(st *store.Store, files CodexFiles, reason, providerName string) (store.BackupMeta, error) {
	meta := store.BackupMeta{
		ID:           time.Now().Format("20060102-150405") + "-" + store.NewID(""),
		Reason:       reason,
		ProviderName: providerName,
	}
	dir := filepath.Join(st.BackupDir(), meta.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return meta, err
	}
	if raw, err := os.ReadFile(files.Config); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), raw, 0o600); err != nil {
			return meta, err
		}
		meta.ConfigSize = int64(len(raw))
	}
	if raw, err := os.ReadFile(files.Auth); err == nil {
		// 备份中的 Key 打码，避免明文扩散
		masked := maskAuthJSON(raw)
		if err := os.WriteFile(filepath.Join(dir, "auth.json"), masked, 0o600); err != nil {
			return meta, err
		}
		meta.AuthSize = int64(len(raw))
	}
	st.AddBackup(meta)
	pruneBackups(st, 10)
	return meta, nil
}

// maskAuthJSON 备份文件里的 Key 打码（备份用于看结构，不需要真 Key）
func maskAuthJSON(raw []byte) []byte {
	key := ReadAuthKey(raw)
	if key == "" {
		return raw
	}
	masked, err := WriteAuthJSON(raw, store.MaskKey(key))
	if err != nil {
		return raw
	}
	return masked
}

// pruneBackups 清理超出保留数的备份目录
func pruneBackups(st *store.Store, keep int) {
	metas := st.ListBackups()
	// 注意：AddBackup 已把元数据截到 keep 条，不能靠 len(metas) 判断是否需要清理，
	// 直接按元数据集合清扫目录（不在元数据里的目录一律删除，兼顾孤儿目录）
	entries, err := os.ReadDir(st.BackupDir())
	if err != nil {
		return
	}
	valid := map[string]bool{}
	for _, m := range metas {
		valid[m.ID] = true
	}
	for _, e := range entries {
		if e.IsDir() && !valid[e.Name()] {
			os.RemoveAll(filepath.Join(st.BackupDir(), e.Name()))
		}
	}
}

// safeBackupDir 校验备份 ID 并解析目录，拒绝路径穿越
func safeBackupDir(st *store.Store, backupID string) (string, error) {
	if backupID == "" || backupID != filepath.Base(backupID) ||
		strings.Contains(backupID, "..") || strings.ContainsAny(backupID, `/\`) {
		return "", fmt.Errorf("备份 ID 非法")
	}
	dir := filepath.Join(st.BackupDir(), backupID)
	if _, err := os.Stat(dir); err != nil {
		return "", fmt.Errorf("备份不存在")
	}
	return dir, nil
}

// RestoreBackup 从备份恢复两份文件（调用方需先备份当前配置）
func RestoreBackup(st *store.Store, files CodexFiles, backupID string) error {
	dir, err := safeBackupDir(st, backupID)
	if err != nil {
		return err
	}
	// 注意：备份中的 auth.json Key 是打码的，恢复 config.toml 结构即可；
	// auth.json 恢复为当前 router token（聚合模式下 auth.json 只存 router token）
	if raw, err := os.ReadFile(filepath.Join(dir, "config.toml")); err == nil {
		if err := files.WriteConfig(string(raw)); err != nil {
			return err
		}
	}
	if raw, err := os.ReadFile(files.Auth); err == nil {
		// 保留当前 auth（token 不变），不从未打码备份回写
		_ = raw
	}
	return nil
}

// ListBackupDirs 供 API 预览备份内容
func ReadBackupPreview(st *store.Store, backupID string) (configText, authText string, err error) {
	dir, err := safeBackupDir(st, backupID)
	if err != nil {
		return "", "", err
	}
	if raw, e := os.ReadFile(filepath.Join(dir, "config.toml")); e == nil {
		configText = string(raw)
	}
	if raw, e := os.ReadFile(filepath.Join(dir, "auth.json")); e == nil {
		authText = string(raw)
	}
	return
}

// SortedBackupIDs 工具：按 ID（时间前缀）倒序
func SortedBackupIDs(st *store.Store) []string {
	metas := st.ListBackups()
	ids := make([]string, len(metas))
	for i, m := range metas {
		ids[i] = m.ID
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
	return ids
}
