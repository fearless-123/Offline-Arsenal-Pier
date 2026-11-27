package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// ModelFetchResult 是从 OpenAI 兼容服务拉取模型列表的结果。
type ModelFetchResult struct {
	Models    []string `json:"models"`
	URL       string   `json:"url"`
	LatencyMS int64    `json:"latency_ms"`
}

// FetchModels 从 baseURL 拉取可用模型列表，兼容 /models 与 /v1/models 两种路径。
func FetchModels(baseURL, apiKey string) (ModelFetchResult, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return ModelFetchResult{}, errors.New("请先填写 baseURL")
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}

	candidates := []string{base + "/models"}
	if !strings.HasSuffix(base, "/v1") {
		candidates = append(candidates, base+"/v1/models")
	}

	var lastErr error
	for _, endpoint := range candidates {
		started := time.Now()
		models, err := requestModels(endpoint, apiKey)
		if err != nil {
			lastErr = err
			continue
		}
		return ModelFetchResult{
			Models:    models,
			URL:       endpoint,
			LatencyMS: time.Since(started).Milliseconds(),
		}, nil
	}
	if lastErr == nil {
		lastErr = errors.New("无法获取模型列表")
	}
	return ModelFetchResult{}, lastErr
}

func requestModels(endpoint, apiKey string) ([]string, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("请求地址无效: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 4*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return nil, fmt.Errorf("%s 返回 HTTP %d: %s", endpoint, response.StatusCode, snippet)
	}

	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("%s 返回内容不是 JSON", endpoint)
	}

	models := collectModelIDs(payload)
	if len(models) == 0 {
		return nil, fmt.Errorf("%s 未返回任何模型", endpoint)
	}
	if len(models) > 500 {
		models = models[:500]
	}
	return models, nil
}

// collectModelIDs 兼容 OpenAI（data[].id）、Ollama（models[].name）、字符串数组等格式。
func collectModelIDs(payload any) []string {
	found := make(map[string]struct{})
	var walk func(value any)
	walk = func(value any) {
		switch node := value.(type) {
		case []any:
			for _, item := range node {
				walk(item)
			}
		case map[string]any:
			for _, key := range []string{"id", "name", "model", "model_id", "modelId"} {
				if raw, ok := node[key].(string); ok {
					addModelID(found, raw)
				}
			}
			for _, key := range []string{"data", "models", "items", "result", "results"} {
				if child, ok := node[key]; ok {
					walk(child)
				}
			}
		case string:
			addModelID(found, node)
		}
	}
	walk(payload)

	models := make([]string, 0, len(found))
	for id := range found {
		models = append(models, id)
	}
	sort.Strings(models)
	return models
}

func addModelID(target map[string]struct{}, raw string) {
	id := strings.TrimSpace(raw)
	if id == "" || len(id) > 200 {
		return
	}
	if strings.HasPrefix(id, "model") && strings.Contains(id, "_") && len(id) > 40 {
		// 过滤部分服务返回的内部对象名
		return
	}
	target[id] = struct{}{}
}
