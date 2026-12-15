package msgservice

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
	"unicode"
	"unicode/utf8"

	"github.com/sirupsen/logrus"
	"yeji-bot/bot/openapi"
	"yeji-bot/bot/qbot"
	"yeji-bot/bot/scheduler"
	"yeji-bot/config"
	"yeji-bot/pkg/kit"
)

const (
	maxAIInputRunes = 200
	maxAIArgs       = 8
	maxAIArgRunes   = 64
	aiFallbackText  = "诶? 叶姬没太听懂，可以试试「/菜谱 食材-海鲜」或发送 /帮助 查看支持的功能"
)

var defaultAITimeout = 10 * time.Second

type aiCommandSpec struct {
	handler     scheduler.GroupAtMessageHandlerFunc
	requireArgs bool
}

// aiCommandSpecs 是允许 AI 转换出的指令白名单，管理指令不在此列
var aiCommandSpecs = map[string]aiCommandSpec{
	"/帮助": {handler: IntroHelp, requireArgs: false},
	"/厨师": {handler: QueryChef, requireArgs: true},
	"/菜谱": {handler: QueryRecipe, requireArgs: true},
	"/厨具": {handler: QueryEquip, requireArgs: true},
	"/食材": {handler: QueryMaterial, requireArgs: true},
	"/贵客": {handler: QueryGuest, requireArgs: true},
	"/符文": {handler: QueryAntique, requireArgs: true},
	"/任务": {handler: QueryQuest, requireArgs: true},
	"/后厨": {handler: QueryComboRecipe, requireArgs: true},
	"/抽签": {handler: QueryTarot, requireArgs: false},
}

type aiCommandResult struct {
	Cmd  string   `json:"cmd"`
	Args []string `json:"args"`
}

type aiChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiChatRequest struct {
	Model       string          `json:"model"`
	Messages    []aiChatMessage `json:"messages"`
	Temperature float64         `json:"temperature"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Thinking    *aiChatThinking `json:"thinking,omitempty"`
}

type aiChatThinking struct {
	Type string `json:"type"`
}

type aiChatResponse struct {
	Choices []struct {
		Message aiChatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// QueryAI 将自然语言转换为现有查询指令并复用对应查询 handler
func QueryAI(ctx context.Context, api *openapi.Openapi, msg *qbot.WSGroupAtMessageData) error {
	if !config.AppConfig.AI.Enabled {
		return nil
	}
	content := strings.TrimSpace(msg.Content)
	if content == "" {
		return nil
	}
	if strings.HasPrefix(content, "/") {
		return postAIText(ctx, api, msg, "诶? 没找到这个指令哦，发送 /帮助 查看支持的功能")
	}
	if utf8.RuneCountInString(content) > maxAIInputRunes {
		return postAIText(ctx, api, msg, aiFallbackText)
	}

	systemPrompt, promptHash := getAISystemPrompt(ctx)
	cmd, args, err := aiRecognizeCommand(ctx, content, systemPrompt)
	if err != nil {
		logrus.WithContext(ctx).Errorf("[QueryAI] recognize command fail. input: %s, prompt_hash: %s, err: %v", content, promptHash, err)
		return postAIText(ctx, api, msg, aiFallbackText)
	}
	if cmd == "" {
		logrus.WithContext(ctx).Infof("[QueryAI] unrecognized input. input: %s, prompt_hash: %s", content, promptHash)
		return postAIText(ctx, api, msg, aiFallbackText)
	}

	spec := aiCommandSpecs[cmd]
	logrus.WithContext(ctx).Infof("[QueryAI] understood. input: %s, prompt_hash: %s, cmd: %s, args: %v", content, promptHash, cmd, args)
	cmdMsg := *msg
	cmdMsg.CmdName = cmd
	cmdMsg.Content = strings.Join(args, " ")
	return spec.handler(ctx, api, &cmdMsg)
}

func postAIText(ctx context.Context, api *openapi.Openapi, msg *qbot.WSGroupAtMessageData, content string) error {
	_, err := api.PostGroupMessage(ctx, msg.GroupOpenid, &openapi.PostGroupMessageReq{
		Content: content,
		MsgType: openapi.MsgTypeText,
		MsgId:   msg.Id,
		MsgSeq:  kit.Seq(ctx),
	})
	if err != nil {
		logrus.WithContext(ctx).Errorf("post group message fail. err: %v", err)
	}
	return nil
}

func aiRecognizeCommand(ctx context.Context, input, systemPrompt string) (string, []string, error) {
	raw, err := callAI(ctx, input, systemPrompt)
	if err != nil {
		return "", nil, err
	}
	result, err := parseAICommandResult(raw)
	if err != nil {
		logrus.WithContext(ctx).Warnf("[QueryAI] parse ai output fail. raw: %s, err: %v", raw, err)
		return "", nil, nil
	}
	return validateAICommandResult(result)
}

func parseAICommandResult(raw string) (aiCommandResult, error) {
	text := strings.TrimSpace(raw)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return aiCommandResult{}, errors.New("no json object found")
	}
	text = text[start : end+1]

	var result aiCommandResult
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		return aiCommandResult{}, err
	}
	return result, nil
}

func validateAICommandResult(result aiCommandResult) (string, []string, error) {
	cmd := strings.TrimSpace(result.Cmd)
	if cmd == "" {
		return "", nil, nil
	}
	if !strings.HasPrefix(cmd, "/") {
		cmd = "/" + cmd
	}
	spec, ok := aiCommandSpecs[cmd]
	if !ok {
		return "", nil, fmt.Errorf("command %q is not allowed", cmd)
	}

	args := make([]string, 0, len(result.Args))
	for _, rawArg := range result.Args {
		for _, token := range strings.Fields(rawArg) {
			if !isValidAIArg(token) {
				return "", nil, fmt.Errorf("invalid arg %q", token)
			}
			args = append(args, token)
		}
	}
	if len(args) > maxAIArgs {
		return "", nil, fmt.Errorf("too many args: %d", len(args))
	}
	if spec.requireArgs && len(args) == 0 {
		return "", nil, fmt.Errorf("command %s requires args", cmd)
	}
	if !spec.requireArgs {
		args = nil
	}
	return cmd, args, nil
}

func isValidAIArg(arg string) bool {
	if arg == "" || utf8.RuneCountInString(arg) > maxAIArgRunes {
		return false
	}
	for _, r := range arg {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func callAI(ctx context.Context, input, systemPrompt string) (string, error) {
	cfg := config.AppConfig.AI
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return "", errors.New("ai base_url 未配置")
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return "", errors.New("ai model 未配置")
	}

	timeout := defaultAITimeout
	if cfg.TimeoutSeconds > 0 {
		timeout = time.Duration(cfg.TimeoutSeconds) * time.Second
	}

	reqBody := aiChatRequest{
		Model: model,
		Messages: []aiChatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: "<user_input>\n" + input + "\n</user_input>"},
		},
		Temperature: 0,
		MaxTokens:   256,
	}
	if cfg.DisableThinking {
		reqBody.Thinking = &aiChatThinking{Type: "disabled"}
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(callCtx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("ai api status %d: %s", resp.StatusCode, truncateAIText(string(respBody), 300))
	}

	var chatResp aiChatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return "", err
	}
	if chatResp.Error != nil && chatResp.Error.Message != "" {
		return "", fmt.Errorf("ai api error: %s", chatResp.Error.Message)
	}
	if len(chatResp.Choices) == 0 {
		return "", errors.New("ai api returned no choices")
	}
	content := strings.TrimSpace(chatResp.Choices[0].Message.Content)
	if content == "" {
		return "", errors.New("ai api returned empty content")
	}
	return content, nil
}

func truncateAIText(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "..."
}
