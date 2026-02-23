package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Conversation 对话会话模型
type Conversation struct {
	ID           uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	UserID       string    `gorm:"type:varchar(100);index" json:"user_id"`
	Title        string    `gorm:"type:varchar(255)" json:"title"`
	Summary      string    `gorm:"type:text" json:"summary"`
	MessageCount int       `gorm:"type:int;default:0" json:"message_count"`

	CreatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"created_at"`
	UpdatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"updated_at"`

	// 关联的消息
	Messages []Message `gorm:"foreignKey:ConversationID" json:"messages,omitempty"`
}

// TableName 指定表名
func (Conversation) TableName() string {
	return "conversations"
}

// Message 对话消息模型
type Message struct {
	ID             uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	ConversationID uuid.UUID `gorm:"type:uuid;not null;index" json:"conversation_id"`

	Role    string `gorm:"type:varchar(20);not null" json:"role"` // user, assistant, system, tool
	Content string `gorm:"type:text;not null" json:"content"`

	// Function Calling相关
	ToolCalls  JSONMap `gorm:"type:jsonb" json:"tool_calls,omitempty"`
	ToolCallID string  `gorm:"type:varchar(100)" json:"tool_call_id,omitempty"`

	// 关联的照片
	PhotoIDs pq.StringArray `gorm:"type:uuid[]" json:"photo_ids,omitempty"`

	// Token统计
	PromptTokens     int `gorm:"type:int" json:"prompt_tokens,omitempty"`
	CompletionTokens int `gorm:"type:int" json:"completion_tokens,omitempty"`

	CreatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"created_at"`

	// 关联
	Conversation *Conversation `gorm:"foreignKey:ConversationID" json:"conversation,omitempty"`
}

// TableName 指定表名
func (Message) TableName() string {
	return "messages"
}

// MessageRole 消息角色
type MessageRole string

const (
	MessageRoleUser      MessageRole = "user"
	MessageRoleAssistant MessageRole = "assistant"
	MessageRoleSystem    MessageRole = "system"
	MessageRoleTool      MessageRole = "tool"
)

// ConversationWithLastMessage 带最后一条消息的会话
type ConversationWithLastMessage struct {
	Conversation
	LastMessage     string    `json:"last_message"`
	LastMessageTime time.Time `json:"last_message_time"`
}

// TokenUsage Token使用统计
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ConversationStats 会话统计
type ConversationStats struct {
	TotalConversations int64      `json:"total_conversations"`
	TotalMessages      int64      `json:"total_messages"`
	TotalTokenUsage    TokenUsage `json:"total_token_usage"`
	ByRole             map[string]int64 `json:"by_role"`
}
