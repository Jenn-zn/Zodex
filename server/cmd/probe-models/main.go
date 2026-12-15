// 临时诊断工具：读取本地档案，用各供应商真实 Key 拉取其上游模型列表。
// 只打印模型 ID，不打印任何密钥。
// 用法：go run ./cmd/probe-models -data <数据目录>
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"baseswitch/internal/store"
)

func main() {
	dataDir := flag.String("data", "", "数据目录（含 baseswitch.json 与 master.key）")
	flag.Parse()
	if *dataDir == "" {
		fmt.Fprintln(os.Stderr, "缺少 -data 参数")
		os.Exit(2)
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开数据目录失败:", err)
		os.Exit(1)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	for _, p := range st.ListProviders() {
		fmt.Printf("== %s（档案模型ID: %s）\n   %s\n", p.Name, p.ModelID, p.BaseURL)
		key, err := st.Decrypt(p.APIKeyEnc)
		if err != nil {
			fmt.Println("   解密失败:", err)
			continue
		}
		url := strings.TrimRight(p.BaseURL, "/") + "/models"
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := client.Do(req)
		if err != nil {
			fmt.Println("   请求失败:", err)
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			snippet := strings.TrimSpace(string(raw))
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
			fmt.Printf("   上游返回 %d: %s\n", resp.StatusCode, snippet)
			continue
		}
		var payload struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil || len(payload.Data) == 0 {
			fmt.Println("   （模型列表为空或格式未知）")
			continue
		}
		ids := make([]string, 0, len(payload.Data))
		for _, m := range payload.Data {
			ids = append(ids, m.ID)
		}
		fmt.Printf("   上游可用模型（%d 个）: %s\n", len(ids), strings.Join(ids, ", "))
	}
}
