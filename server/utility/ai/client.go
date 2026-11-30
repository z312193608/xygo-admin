package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"xygo/internal/library/contexts"
)

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	Reasoning  string     `json:"reasoning_content,omitempty"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type chatRequest struct {
	Model    string           `json:"model"`
	Messages []message        `json:"messages"`
	Tools    []toolDefinition `json:"tools,omitempty"`
}

var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func complete(ctx context.Context, cfg Config, module string, request chatRequest) (out message, err error) {
	start := time.Now()
	var tokens int64
	defer func() {
		g.Log().Infof(ctx, "AI request module=%s admin=%d member=%d ok=%t elapsed_ms=%d total_tokens=%d",
			module, contexts.GetUserId(ctx), contexts.GetMemberId(ctx), err == nil, time.Since(start).Milliseconds(), tokens)
	}()
	request.Model = cfg.Model
	body, err := json.Marshal(request)
	if err != nil {
		return out, errors.New("AI 请求编码失败")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return out, errors.New("AI 服务地址无效")
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, errors.New("无法连接 AI 服务，请检查地址及网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("AI 服务请求失败（HTTP %d）", resp.StatusCode)
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return out, errors.New("AI 服务响应读取失败或超出大小限制")
	}
	var res struct {
		Choices []struct {
			Message message `json:"message"`
			Finish  string  `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			Total int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(data, &res) != nil || len(res.Choices) == 0 || res.Choices[0].Message.Role != "assistant" {
		return out, errors.New("AI 服务返回了无效的对话响应")
	}
	tokens = res.Usage.Total
	first := res.Choices[0]
	switch first.Finish {
	case "", "stop", "tool_calls":
	default:
		return out, errors.New("AI 服务未能完成回答")
	}
	out = first.Message
	if out.ToolCallID != "" || (len(out.ToolCalls) == 0 && strings.TrimSpace(out.Content) == "") {
		return message{}, errors.New("AI 服务未返回有效内容")
	}
	return out, nil
}

func validInput(input string) error {
	if strings.TrimSpace(input) == "" {
		return errors.New("请输入问题或提示词")
	}
	if len(input) > 16000 {
		return errors.New("问题或提示词过长")
	}
	return nil
}

// Generate sends a standalone text prompt using the site's model settings.
func Generate(ctx context.Context, prompt string) (string, error) {
	if err := validInput(prompt); err != nil {
		return "", err
	}
	cfg, err := loadConfig(ctx)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	msg, err := complete(ctx, cfg, "generate", chatRequest{Messages: []message{{Role: "user", Content: prompt}}})
	if err != nil {
		return "", err
	}
	if len(msg.ToolCalls) > 0 {
		return "", errors.New("AI 服务未返回文本回答")
	}
	return strings.TrimSpace(msg.Content), nil
}
