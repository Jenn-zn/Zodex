// 内置供应商预设
package api

import "encoding/json"

type Preset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Group       string `json:"group"`
	ProviderKey string `json:"providerKey"`
	BaseURL     string `json:"baseUrl"`
	ModelID     string `json:"modelId"`
	Remark      string `json:"remark"`
}

var presetsJSON = `[
  {"id":"ps-openai","name":"OpenAI 官方","group":"官方","providerKey":"openai-official","baseUrl":"https://api.openai.com/v1","modelId":"gpt-5.1","remark":"官方 API Key 接入"},
  {"id":"ps-deepseek","name":"DeepSeek","group":"国内厂商","providerKey":"deepseek","baseUrl":"https://api.deepseek.com/v1","modelId":"deepseek-chat","remark":"深度求索官方平台"},
  {"id":"ps-kimi","name":"Kimi","group":"国内厂商","providerKey":"kimi","baseUrl":"https://api.moonshot.cn/v1","modelId":"kimi-k2-0905-preview","remark":"月之暗面开放平台"},
  {"id":"ps-glm","name":"GLM 智谱","group":"国内厂商","providerKey":"glm","baseUrl":"https://open.bigmodel.cn/api/paas/v4","modelId":"glm-4.6","remark":"智谱开放平台"},
  {"id":"ps-qwen","name":"通义千问","group":"国内厂商","providerKey":"qwen","baseUrl":"https://dashscope.aliyuncs.com/compatible-mode/v1","modelId":"qwen3-coder-plus","remark":"阿里云百炼"},
  {"id":"ps-custom","name":"自定义中转站","group":"中转站","providerKey":"custom","baseUrl":"","modelId":"","remark":"手动填写网关地址与模型"}
]`

func loadPresets() []Preset {
	var out []Preset
	if err := json.Unmarshal([]byte(presetsJSON), &out); err != nil {
		return nil
	}
	return out
}
