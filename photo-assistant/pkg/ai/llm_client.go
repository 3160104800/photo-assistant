package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Azure OpenAI 配置（写死）
const (
	AzureEndpoint   = "https://gpt4-translate-service.openai.azure.com/openai/responses"
	AzureAPIVersion = "2025-04-01-preview"
	AzureAPIKey     = "c551a066d0f1484da1896bd30f60e938"
	AzureModel      = "gpt-5.2"
)

// LLMClient Azure OpenAI 客户端
type LLMClient struct {
	endpoint   string
	apiKey     string
	apiVersion string
	model      string
	httpClient *http.Client
}

// NewLLMClient 创建LLM客户端
func NewLLMClient() *LLMClient {
	return &LLMClient{
		endpoint:   AzureEndpoint,
		apiKey:     AzureAPIKey,
		apiVersion: AzureAPIVersion,
		model:      AzureModel,
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

// ==================== 消息类型 ====================

// ChatMessage 聊天消息
type ChatMessage struct {
	Role       string      `json:"role"`                  // system, user, assistant, tool
	Content    string      `json:"content,omitempty"`     // 文本内容
	Name       string      `json:"name,omitempty"`        // 工具名称（tool角色时）
	ToolCallID string      `json:"tool_call_id,omitempty"` // 工具调用ID（tool角色时）
	ToolCalls  []ToolCall  `json:"tool_calls,omitempty"`  // 工具调用（assistant角色时）
}

// ToolCall 工具调用
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"` // function
	Function FunctionCall `json:"function"`
}

// FunctionCall 函数调用
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON字符串
}

// ==================== 工具定义 ====================

// Tool 工具定义（内部使用，兼容 Chat Completions API 格式）
type Tool struct {
	Type     string       `json:"type"` // function
	Function ToolFunction `json:"function"`
}

// ToolFunction 工具函数定义
type ToolFunction struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// ResponsesAPITool Responses API 工具格式（name在顶层）
type ResponsesAPITool struct {
	Type        string                 `json:"type"` // function
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// ConvertToResponsesAPITools 转换工具格式
func ConvertToResponsesAPITools(tools []Tool) []ResponsesAPITool {
	result := make([]ResponsesAPITool, len(tools))
	for i, t := range tools {
		result[i] = ResponsesAPITool{
			Type:        t.Type,
			Name:        t.Function.Name,
			Description: t.Function.Description,
			Parameters:  t.Function.Parameters,
		}
	}
	return result
}

// ==================== 请求/响应 ====================

// ResponsesAPIRequest Responses API 请求格式
type ResponsesAPIRequest struct {
	Model              string             `json:"model"`
	Input              []interface{}      `json:"input"`                             // 混合类型：消息或工具结果
	Tools              []ResponsesAPITool `json:"tools,omitempty"`                   // 使用 Responses API 工具格式
	ToolChoice         interface{}        `json:"tool_choice,omitempty"`             // auto, none, required, 或指定工具
	MaxTokens          int                `json:"max_output_tokens,omitempty"`       // Responses API 使用 max_output_tokens
	Temperature        float64            `json:"temperature,omitempty"`
	Stream             bool               `json:"stream,omitempty"`
	PreviousResponseID string             `json:"previous_response_id,omitempty"`    // 关联上一次响应
}

// ResponsesInputMessage Responses API 的消息格式
type ResponsesInputMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ResponsesFunctionCallOutput Responses API 的工具结果格式
type ResponsesFunctionCallOutput struct {
	Type   string `json:"type"` // function_call_output
	CallID string `json:"call_id"`
	Output string `json:"output"`
}

// ConvertMessagesToResponsesInput 转换消息为 Responses API 格式
func ConvertMessagesToResponsesInput(messages []ChatMessage) []interface{} {
	result := make([]interface{}, 0, len(messages))
	for _, msg := range messages {
		if msg.Role == "tool" {
			// 工具结果消息转换为 function_call_output
			result = append(result, ResponsesFunctionCallOutput{
				Type:   "function_call_output",
				CallID: msg.ToolCallID,
				Output: msg.Content,
			})
		} else if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			// 跳过包含ToolCalls的assistant消息，Responses API不需要回传function_call
			// API会自动跟踪其之前返回的function_call
			continue
		} else {
			// 普通消息
			result = append(result, ResponsesInputMessage{
				Role:    msg.Role,
				Content: msg.Content,
			})
		}
	}
	return result
}

// ChatRequest 聊天请求（内部使用，转换为ResponsesAPIRequest）
type ChatRequest struct {
	Model              string        `json:"model"`
	Messages           []ChatMessage `json:"messages"`
	Tools              []Tool        `json:"tools,omitempty"`
	ToolChoice         interface{}   `json:"tool_choice,omitempty"`
	MaxTokens          int           `json:"max_tokens,omitempty"`
	Temperature        float64       `json:"temperature,omitempty"`
	Stream             bool          `json:"stream,omitempty"`
	PreviousResponseID string        `json:"previous_response_id,omitempty"` // 关联上一次响应
}

// ==================== Responses API 响应结构 ====================

// ResponsesAPIResponse Responses API 响应格式
type ResponsesAPIResponse struct {
	ID     string            `json:"id"`
	Object string            `json:"object"`
	Status string            `json:"status"`
	Output []ResponsesOutput `json:"output"`
	Usage  ResponsesUsage    `json:"usage"`
	Error  *ResponsesError   `json:"error"`
}

// ResponsesOutput 输出项
type ResponsesOutput struct {
	ID        string              `json:"id"`
	Type      string              `json:"type"` // message, function_call
	Status    string              `json:"status"`
	Content   []ResponsesContent  `json:"content,omitempty"`
	Role      string              `json:"role,omitempty"`
	Name      string              `json:"name,omitempty"`       // function name
	CallID    string              `json:"call_id,omitempty"`    // tool call id
	Arguments string              `json:"arguments,omitempty"` // function arguments
}

// ResponsesContent 内容项
type ResponsesContent struct {
	Type string `json:"type"` // output_text, refusal
	Text string `json:"text,omitempty"`
}

// ResponsesUsage 使用统计
type ResponsesUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

// ResponsesError 错误信息
type ResponsesError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

// ==================== Chat Completions API 响应结构（内部使用） ====================

// ChatResponse 聊天响应（统一内部格式）
type ChatResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   Usage    `json:"usage"`
}

// Choice 选择
type Choice struct {
	Index        int          `json:"index"`
	Message      ChatMessage  `json:"message"`
	FinishReason string       `json:"finish_reason"` // stop, tool_calls, length
	Delta        *ChatMessage `json:"delta,omitempty"` // 流式响应时使用
}

// Usage 使用统计
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// StreamChunk 流式响应块
type StreamChunk struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
}

// ==================== API 调用 ====================

// Chat 发送聊天请求
func (c *LLMClient) Chat(ctx context.Context, messages []ChatMessage, tools []Tool) (*ChatResponse, error) {
	return c.ChatWithPreviousResponse(ctx, messages, tools, "")
}

// ChatWithPreviousResponse 发送带上文关联的聊天请求
func (c *LLMClient) ChatWithPreviousResponse(ctx context.Context, messages []ChatMessage, tools []Tool, previousResponseID string) (*ChatResponse, error) {
	req := ChatRequest{
		Model:              c.model,
		Messages:           messages,
		Tools:              tools,
		MaxTokens:          4096,
		Temperature:        0.7,
		Stream:             false,
		PreviousResponseID: previousResponseID,
	}

	// 如果有工具，设置tool_choice为auto
	if len(tools) > 0 {
		req.ToolChoice = "auto"
	}

	return c.sendRequest(ctx, req)
}

// ChatWithOptions 发送带选项的聊天请求
func (c *LLMClient) ChatWithOptions(ctx context.Context, messages []ChatMessage, tools []Tool, maxTokens int, temperature float64) (*ChatResponse, error) {
	req := ChatRequest{
		Model:       c.model,
		Messages:    messages,
		Tools:       tools,
		MaxTokens:   maxTokens,
		Temperature: temperature,
		Stream:      false,
	}

	if len(tools) > 0 {
		req.ToolChoice = "auto"
	}

	return c.sendRequest(ctx, req)
}

// sendRequest 发送HTTP请求
func (c *LLMClient) sendRequest(ctx context.Context, chatReq ChatRequest) (*ChatResponse, error) {
	// 构建URL
	url := fmt.Sprintf("%s?api-version=%s", c.endpoint, c.apiVersion)

	// 转换为 Responses API 格式
	apiReq := ResponsesAPIRequest{
		Model:              chatReq.Model,
		Input:              ConvertMessagesToResponsesInput(chatReq.Messages),
		Tools:              ConvertToResponsesAPITools(chatReq.Tools),
		ToolChoice:         chatReq.ToolChoice,
		MaxTokens:          chatReq.MaxTokens,
		Temperature:        chatReq.Temperature,
		Stream:             chatReq.Stream,
		PreviousResponseID: chatReq.PreviousResponseID,
	}

	// 序列化请求
	body, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	// 创建HTTP请求
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	// 设置请求头
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("api-key", c.apiKey)

	// 发送请求
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	// 检查状态码
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	// 解析 Responses API 响应
	var apiResp ResponsesAPIResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	// 检查API错误
	if apiResp.Error != nil {
		return nil, fmt.Errorf("API error: %s", apiResp.Error.Message)
	}

	// 转换为内部 ChatResponse 格式
	chatResp := c.convertResponsesAPIResponse(&apiResp)

	return chatResp, nil
}

// convertResponsesAPIResponse 将 Responses API 响应转换为内部格式
func (c *LLMClient) convertResponsesAPIResponse(apiResp *ResponsesAPIResponse) *ChatResponse {
	chatResp := &ChatResponse{
		ID:     apiResp.ID,
		Object: apiResp.Object,
		Usage: Usage{
			PromptTokens:     apiResp.Usage.InputTokens,
			CompletionTokens: apiResp.Usage.OutputTokens,
			TotalTokens:      apiResp.Usage.TotalTokens,
		},
	}

	// 解析 output 数组
	var content string
	var toolCalls []ToolCall
	finishReason := "stop"

	for _, output := range apiResp.Output {
		switch output.Type {
		case "message":
			// 提取文本内容
			for _, c := range output.Content {
				if c.Type == "output_text" {
					content += c.Text
				}
			}
		case "function_call":
			// 工具调用
			toolCalls = append(toolCalls, ToolCall{
				ID:   output.CallID,
				Type: "function",
				Function: FunctionCall{
					Name:      output.Name,
					Arguments: output.Arguments,
				},
			})
			finishReason = "tool_calls"
		}
	}

	// 构建 Choice
	chatResp.Choices = []Choice{
		{
			Index: 0,
			Message: ChatMessage{
				Role:      "assistant",
				Content:   content,
				ToolCalls: toolCalls,
			},
			FinishReason: finishReason,
		},
	}

	return chatResp
}

// ==================== 流式响应 ====================

// StreamCallback 流式回调函数
type StreamCallback func(chunk *StreamChunk, done bool) error

// ChatStream 发送流式聊天请求
func (c *LLMClient) ChatStream(ctx context.Context, messages []ChatMessage, tools []Tool, callback StreamCallback) error {
	req := ChatRequest{
		Model:       c.model,
		Messages:    messages,
		Tools:       tools,
		MaxTokens:   4096,
		Temperature: 0.7,
		Stream:      true,
	}

	if len(tools) > 0 {
		req.ToolChoice = "auto"
	}

	return c.sendStreamRequest(ctx, req, callback)
}

// sendStreamRequest 发送流式HTTP请求
func (c *LLMClient) sendStreamRequest(ctx context.Context, chatReq ChatRequest, callback StreamCallback) error {
	// 构建URL
	url := fmt.Sprintf("%s?api-version=%s", c.endpoint, c.apiVersion)

	// 转换为 Responses API 格式
	apiReq := ResponsesAPIRequest{
		Model:              chatReq.Model,
		Input:              ConvertMessagesToResponsesInput(chatReq.Messages),
		Tools:              ConvertToResponsesAPITools(chatReq.Tools),
		ToolChoice:         chatReq.ToolChoice,
		MaxTokens:          chatReq.MaxTokens,
		Temperature:        chatReq.Temperature,
		Stream:             chatReq.Stream,
		PreviousResponseID: chatReq.PreviousResponseID,
	}

	// 序列化请求
	body, err := json.Marshal(apiReq)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	// 创建HTTP请求
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	// 设置请求头
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("api-key", c.apiKey)
	req.Header.Set("Accept", "text/event-stream")

	// 发送请求
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	// 检查状态码
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	// 读取SSE流
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()

		// 跳过空行
		if line == "" {
			continue
		}

		// 跳过注释
		if strings.HasPrefix(line, ":") {
			continue
		}

		// 解析data行
		if strings.HasPrefix(line, "data: ") {
			data := strings.TrimPrefix(line, "data: ")

			// 检查是否结束
			if data == "[DONE]" {
				return callback(nil, true)
			}

			// 解析JSON
			var chunk StreamChunk
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue // 忽略解析错误
			}

			// 调用回调
			if err := callback(&chunk, false); err != nil {
				return err
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read stream: %w", err)
	}

	return nil
}

// ==================== 辅助方法 ====================

// NewSystemMessage 创建系统消息
func NewSystemMessage(content string) ChatMessage {
	return ChatMessage{
		Role:    "system",
		Content: content,
	}
}

// NewUserMessage 创建用户消息
func NewUserMessage(content string) ChatMessage {
	return ChatMessage{
		Role:    "user",
		Content: content,
	}
}

// NewAssistantMessage 创建助手消息
func NewAssistantMessage(content string) ChatMessage {
	return ChatMessage{
		Role:    "assistant",
		Content: content,
	}
}

// NewToolResultMessage 创建工具结果消息
func NewToolResultMessage(toolCallID, name, result string) ChatMessage {
	return ChatMessage{
		Role:       "tool",
		Content:    result,
		Name:       name,
		ToolCallID: toolCallID,
	}
}

// HasToolCalls 检查响应是否包含工具调用
func (r *ChatResponse) HasToolCalls() bool {
	if len(r.Choices) == 0 {
		return false
	}
	return len(r.Choices[0].Message.ToolCalls) > 0
}

// GetToolCalls 获取工具调用列表
func (r *ChatResponse) GetToolCalls() []ToolCall {
	if len(r.Choices) == 0 {
		return nil
	}
	return r.Choices[0].Message.ToolCalls
}

// GetContent 获取响应文本内容
func (r *ChatResponse) GetContent() string {
	if len(r.Choices) == 0 {
		return ""
	}
	return r.Choices[0].Message.Content
}

// GetFinishReason 获取结束原因
func (r *ChatResponse) GetFinishReason() string {
	if len(r.Choices) == 0 {
		return ""
	}
	return r.Choices[0].FinishReason
}
