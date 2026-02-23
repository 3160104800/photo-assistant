package assistant

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"

	"photo-assistant/internal/model"
	"photo-assistant/internal/repository"
	"photo-assistant/pkg/ai"
)

// 系统提示词
const SystemPrompt = `你是一个专业的照片管理AI助手。你可以帮助用户：
1. 搜索照片 - 根据描述、场景、标签、地点等条件查找照片
2. 统计分析 - 提供照片库的各种统计信息
3. 人物管理 - 查看识别出的人物及其照片
4. 时间线浏览 - 按时间维度查看照片分布

你有以下工具可以使用：
- search_photos: 搜索照片（支持语义搜索和条件筛选）
- get_statistics: 获取统计信息（概览、场景、标签、相机、地点、人物分布）
- get_person_photos: 获取指定人物的照片
- list_persons: 列出所有识别出的人物
- count_photos: 统计照片数量
- get_timeline: 获取时间线分布

回答要求：
1. 使用中文回答
2. 回答要简洁、友好
3. 如果返回照片，提供照片的关键信息（文件名、场景、标签、拍摄时间等）
4. 如果有照片URL，告诉用户可以通过该链接查看照片
5. 当用户询问照片数量时，先使用工具获取准确数据`

// PhotoAssistant 照片AI助手
type PhotoAssistant struct {
	llmClient    *ai.LLMClient
	executor     *ToolExecutor
	convRepo     *repository.ConversationRepository
	tools        []ai.Tool
	conversations sync.Map // sessionID -> []ChatMessage
}

// NewPhotoAssistant 创建照片助手
func NewPhotoAssistant(
	llmClient *ai.LLMClient,
	executor *ToolExecutor,
	convRepo *repository.ConversationRepository,
) *PhotoAssistant {
	return &PhotoAssistant{
		llmClient: llmClient,
		executor:  executor,
		convRepo:  convRepo,
		tools:     GetAllTools(),
	}
}

// ChatRequest 聊天请求
type ChatRequest struct {
	SessionID string `json:"session_id"` // 会话ID（可选，不提供则创建新会话）
	Message   string `json:"message"`    // 用户消息
}

// ChatResponse 聊天响应
type ChatResponse struct {
	SessionID  string                   `json:"session_id"`
	Message    string                   `json:"message"`
	ToolCalls  []ToolCallInfo           `json:"tool_calls,omitempty"`
	Photos     []map[string]interface{} `json:"photos,omitempty"` // 相关照片（如果有）
	Usage      *ai.Usage                `json:"usage,omitempty"`
}

// ToolCallInfo 工具调用信息
type ToolCallInfo struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Result    string `json:"result"`
}

// Chat 处理聊天请求
func (a *PhotoAssistant) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	// 获取或创建会话
	sessionID := req.SessionID
	if sessionID == "" {
		sessionID = uuid.New().String()
	}

	// 获取对话历史
	messages := a.getConversationMessages(sessionID)

	// 添加系统消息（如果是新会话）
	if len(messages) == 0 {
		messages = append(messages, ai.NewSystemMessage(SystemPrompt))
	}

	// 添加用户消息
	messages = append(messages, ai.NewUserMessage(req.Message))

	// 调用LLM
	response, err := a.llmClient.Chat(ctx, messages, a.tools)
	if err != nil {
		return nil, fmt.Errorf("llm chat: %w", err)
	}

	// 处理工具调用
	var toolCalls []ToolCallInfo
	maxIterations := 5 // 最多迭代5次工具调用
	iteration := 0
	previousResponseID := response.ID // 保存响应ID用于下次请求

	for response.HasToolCalls() && iteration < maxIterations {
		iteration++

		// 收集工具调用结果
		var toolResultInputs []ai.ChatMessage

		// 执行所有工具调用
		for _, tc := range response.GetToolCalls() {
			result, err := a.executor.Execute(ctx, tc.Function.Name, tc.Function.Arguments)
			if err != nil {
				result = fmt.Sprintf(`{"error": "%s"}`, err.Error())
			}

			toolCalls = append(toolCalls, ToolCallInfo{
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
				Result:    result,
			})

			// 添加工具结果消息
			toolResultInputs = append(toolResultInputs, ai.NewToolResultMessage(tc.ID, tc.Function.Name, result))
		}

		// 继续调用LLM，使用 previous_response_id 关联上文
		response, err = a.llmClient.ChatWithPreviousResponse(ctx, toolResultInputs, a.tools, previousResponseID)
		if err != nil {
			return nil, fmt.Errorf("llm chat after tools: %w", err)
		}
		previousResponseID = response.ID
	}

	// 获取最终响应内容
	finalContent := response.GetContent()

	// 添加最终助手消息到历史
	messages = append(messages, ai.NewAssistantMessage(finalContent))

	// 保存对话历史
	a.saveConversationMessages(sessionID, messages)

	// 保存到数据库（如果有convRepo）
	if a.convRepo != nil {
		go a.persistConversation(ctx, sessionID, req.Message, finalContent)
	}

	return &ChatResponse{
		SessionID: sessionID,
		Message:   finalContent,
		ToolCalls: toolCalls,
		Usage:     &response.Usage,
	}, nil
}

// ChatStream 流式聊天
func (a *PhotoAssistant) ChatStream(ctx context.Context, req *ChatRequest, callback func(chunk string, done bool) error) error {
	// 获取或创建会话
	sessionID := req.SessionID
	if sessionID == "" {
		sessionID = uuid.New().String()
	}

	// 获取对话历史
	messages := a.getConversationMessages(sessionID)

	// 添加系统消息（如果是新会话）
	if len(messages) == 0 {
		messages = append(messages, ai.NewSystemMessage(SystemPrompt))
	}

	// 添加用户消息
	messages = append(messages, ai.NewUserMessage(req.Message))

	// 收集完整响应
	var fullContent string

	// 流式调用
	err := a.llmClient.ChatStream(ctx, messages, a.tools, func(chunk *ai.StreamChunk, done bool) error {
		if done {
			return callback("", true)
		}

		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta != nil {
			content := chunk.Choices[0].Delta.Content
			if content != "" {
				fullContent += content
				return callback(content, false)
			}
		}
		return nil
	})

	if err != nil {
		return err
	}

	// 保存对话历史
	messages = append(messages, ai.NewAssistantMessage(fullContent))
	a.saveConversationMessages(sessionID, messages)

	return nil
}

// GetConversationHistory 获取会话历史
func (a *PhotoAssistant) GetConversationHistory(sessionID string) []ai.ChatMessage {
	return a.getConversationMessages(sessionID)
}

// ClearConversation 清除会话
func (a *PhotoAssistant) ClearConversation(sessionID string) {
	a.conversations.Delete(sessionID)
}

// ==================== 内部方法 ====================

// getConversationMessages 获取会话消息
func (a *PhotoAssistant) getConversationMessages(sessionID string) []ai.ChatMessage {
	if v, ok := a.conversations.Load(sessionID); ok {
		return v.([]ai.ChatMessage)
	}
	return nil
}

// saveConversationMessages 保存会话消息
func (a *PhotoAssistant) saveConversationMessages(sessionID string, messages []ai.ChatMessage) {
	// 限制历史长度（保留最近20条消息，但始终保留系统消息）
	maxMessages := 20
	if len(messages) > maxMessages {
		// 保留系统消息
		systemMsg := messages[0]
		messages = append([]ai.ChatMessage{systemMsg}, messages[len(messages)-maxMessages+1:]...)
	}
	a.conversations.Store(sessionID, messages)
}

// persistConversation 持久化会话到数据库
func (a *PhotoAssistant) persistConversation(ctx context.Context, sessionID string, userMsg, assistantMsg string) {
	// 尝试获取或创建会话
	convID, _ := uuid.Parse(sessionID)

	// 检查会话是否存在
	_, err := a.convRepo.GetConversationByID(ctx, convID)
	if err != nil {
		// 创建新会话
		conv := &model.Conversation{
			ID:    convID,
			Title: truncateString(userMsg, 50),
		}
		if err := a.convRepo.CreateConversation(ctx, conv); err != nil {
			return
		}
	}

	// 添加用户消息
	userMessage := &model.Message{
		ID:             uuid.New(),
		ConversationID: convID,
		Role:           "user",
		Content:        userMsg,
	}
	_ = a.convRepo.CreateMessage(ctx, userMessage)

	// 添加助手消息
	assistantMessage := &model.Message{
		ID:             uuid.New(),
		ConversationID: convID,
		Role:           "assistant",
		Content:        assistantMsg,
	}
	_ = a.convRepo.CreateMessage(ctx, assistantMessage)
}

// truncateString 截断字符串
func truncateString(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "..."
}

// estimateTokens 估算token数量（简单估算：4字符≈1 token）
func estimateTokens(s string) int {
	return len([]rune(s)) / 2
}
