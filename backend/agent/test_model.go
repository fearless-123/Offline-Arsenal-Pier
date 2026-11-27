package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ModelTestResult 是对模型做一次最小对话请求的结果。
type ModelTestResult struct {
	OK         bool   `json:"ok"`
	Reply      string `json:"reply"`
	Error      string `json:"error"`
	URL        string `json:"url"`
	StatusCode int    `json:"status_code"`
	LatencyMS  int64  `json:"latency_ms"`
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	MaxTokens int           `json:"max_tokens"`
	Stream    bool          `json:"stream"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// TestModel 向 baseURL 发一次最小 chat/completions 请求，验证模型是否真的可用。
func TestModel(baseURL, apiKey, model string) (ModelTestResult, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	model = strings.TrimSpace(model)
	if base == "" {
		return ModelTestResult{}, errors.New("请先填写 baseURL")
	}
	if model == "" {
		return ModelTestResult{}, errors.New("请先选择或填写模型名")
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}

	endpoints := []string{base + "/chat/completions"}
	if !strings.HasSuffix(base, "/v1") {
		endpoints = append(endpoints, base+"/v1/chat/completions")
	}

	var last ModelTestResult
	for _, endpoint := range endpoints {
		result, err := requestChat(endpoint, apiKey, model)
		if err != nil {
			last = ModelTestResult{OK: false, Error: err.Error(), URL: endpoint}
			continue
		}
		return result, nil
	}
	return last, nil
}

func requestChat(endpoint, apiKey, model string) (ModelTestResult, error) {
	payload := chatRequest{
		Model:     model,
		Messages:  []chatMessage{{Role: "user", Content: "ping"}},
		MaxTokens: 128,
		Stream:    false,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return ModelTestResult{}, err
	}

	request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return ModelTestResult{}, fmt.Errorf("请求地址无效: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}

	client := &http.Client{Timeout: 40 * time.Second}
	started := time.Now()
	response, err := client.Do(request)
	if err != nil {
		return ModelTestResult{}, fmt.Errorf("连接失败: %w", err)
	}
	defer response.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(response.Body, 2*1024*1024))
	if err != nil {
		return ModelTestResult{}, fmt.Errorf("读取响应失败: %w", err)
	}
	latency := time.Since(started).Milliseconds()

	var parsed struct {
		Choices []struct {
			Message struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				Reasoning        string `json:"reasoning"`
			} `json:"message"`
			Text string `json:"text"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &parsed)

	result := ModelTestResult{URL: endpoint, StatusCode: response.StatusCode, LatencyMS: latency}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := strings.TrimSpace(string(raw))
		if parsed.Error != nil && parsed.Error.Message != "" {
			message = parsed.Error.Message
		}
		if len(message) > 300 {
			message = message[:300]
		}
		result.Error = fmt.Sprintf("HTTP %d: %s", response.StatusCode, message)
		return result, nil
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		result.Error = parsed.Error.Message
		return result, nil
	}

	reply := ""
	if len(parsed.Choices) > 0 {
		choice := parsed.Choices[0]
		reply = strings.TrimSpace(choice.Message.Content)
		if reply == "" {
			reply = strings.TrimSpace(choice.Message.ReasoningContent)
		}
		if reply == "" {
			reply = strings.TrimSpace(choice.Message.Reasoning)
		}
		if reply == "" {
			reply = strings.TrimSpace(choice.Text)
		}
	}
	if len(parsed.Choices) == 0 {
		result.Error = "服务返回 200，但响应里没有 choices"
		return result, nil
	}
	// 推理型模型在 max_tokens 很小时可能只产出思考内容、正文为空；
	// 只要拿到了 choices 就说明模型存在且可用。
	if reply == "" {
		result.OK = true
		result.Reply = "（模型已响应，但正文为空；推理型模型可能把内容放在 reasoning 字段）"
		return result, nil
	}
	result.OK = true
	result.Reply = reply
	return result, nil
}
