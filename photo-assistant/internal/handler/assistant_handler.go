package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"photo-assistant/internal/assistant"
	"photo-assistant/internal/repository"
)

// AssistantHandler AI助手Handler
type AssistantHandler struct {
	assistant *assistant.PhotoAssistant
	convRepo  *repository.ConversationRepository
	upgrader  websocket.Upgrader
}

// NewAssistantHandler 创建AssistantHandler
func NewAssistantHandler(assistant *assistant.PhotoAssistant, convRepo *repository.ConversationRepository) *AssistantHandler {
	return &AssistantHandler{
		assistant: assistant,
		convRepo:  convRepo,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true // 允许所有来源（Demo用）
			},
		},
	}
}

// RegisterRoutes 注册路由
func (h *AssistantHandler) RegisterRoutes(r *gin.RouterGroup) {
	ast := r.Group("/assistant")
	{
		ast.POST("/chat", h.Chat)
		ast.POST("/chat/stream", h.ChatStream)
		ast.GET("/sessions", h.ListSessions)
		ast.DELETE("/sessions/:id", h.ClearSession)
	}
}

// RegisterWebSocket 注册WebSocket路由（在根路由组）
func (h *AssistantHandler) RegisterWebSocket(r *gin.Engine) {
	r.GET("/ws/assistant", h.WebSocketChat)
}

// ChatRequest 聊天请求
type ChatRequest struct {
	SessionID string `json:"session_id"` // 会话ID（可选）
	Message   string `json:"message"`    // 用户消息
}

// Chat 对话接口
// @Summary AI助手对话
// @Description 与AI助手进行对话，支持多轮对话
// @Tags assistant
// @Accept json
// @Produce json
// @Param request body ChatRequest true "对话请求"
// @Success 200 {object} assistant.ChatResponse
// @Router /api/v1/assistant/chat [post]
func (h *AssistantHandler) Chat(c *gin.Context) {
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Message == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "message is required"})
		return
	}

	// 调用AI助手
	chatReq := &assistant.ChatRequest{
		SessionID: req.SessionID,
		Message:   req.Message,
	}

	resp, err := h.assistant.Chat(c.Request.Context(), chatReq)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ClearSession 清除会话
// @Summary 清除会话
// @Description 清除指定会话的历史记录
// @Tags assistant
// @Param id path string true "会话ID"
// @Success 200 {object} map[string]string
// @Router /api/v1/assistant/sessions/{id} [delete]
func (h *AssistantHandler) ClearSession(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id is required"})
		return
	}

	h.assistant.ClearConversation(sessionID)
	c.JSON(http.StatusOK, gin.H{"message": "session cleared"})
}

// ChatStream SSE流式对话接口
// @Summary AI助手流式对话
// @Description 与AI助手进行流式对话（SSE）
// @Tags assistant
// @Accept json
// @Produce text/event-stream
// @Param request body ChatRequest true "对话请求"
// @Router /api/v1/assistant/chat/stream [post]
func (h *AssistantHandler) ChatStream(c *gin.Context) {
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Message == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "message is required"})
		return
	}

	// 设置SSE响应头
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	// 创建请求
	chatReq := &assistant.ChatRequest{
		SessionID: req.SessionID,
		Message:   req.Message,
	}

	// 流式调用
	err := h.assistant.ChatStream(c.Request.Context(), chatReq, func(chunk string, done bool) error {
		if done {
			// 发送结束标记
			c.SSEvent("done", "[DONE]")
			c.Writer.Flush()
			return nil
		}

		if chunk != "" {
			c.SSEvent("message", chunk)
			c.Writer.Flush()
		}
		return nil
	})

	if err != nil {
		c.SSEvent("error", err.Error())
		c.Writer.Flush()
	}
}

// ListSessions 获取会话列表
// @Summary 获取会话列表
// @Description 获取所有对话会话列表
// @Tags assistant
// @Produce json
// @Param limit query int false "返回数量限制" default(20)
// @Param offset query int false "偏移量" default(0)
// @Success 200 {object} SessionListResponse
// @Router /api/v1/assistant/sessions [get]
func (h *AssistantHandler) ListSessions(c *gin.Context) {
	limit := 20
	offset := 0

	if l := c.Query("limit"); l != "" {
		fmt.Sscanf(l, "%d", &limit)
	}
	if o := c.Query("offset"); o != "" {
		fmt.Sscanf(o, "%d", &offset)
	}

	// 从Repository获取会话列表
	conversations, total, err := h.convRepo.ListConversations(c.Request.Context(), limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 转换为响应格式
	items := make([]SessionItem, len(conversations))
	for i, conv := range conversations {
		items[i] = SessionItem{
			ID:        conv.ID.String(),
			Title:     conv.Title,
			CreatedAt: conv.CreatedAt.Format("2006-01-02 15:04:05"),
			UpdatedAt: conv.UpdatedAt.Format("2006-01-02 15:04:05"),
		}
	}

	c.JSON(http.StatusOK, SessionListResponse{
		Total:    total,
		Sessions: items,
	})
}

// SessionListResponse 会话列表响应
type SessionListResponse struct {
	Total    int64         `json:"total"`
	Sessions []SessionItem `json:"sessions"`
}

// SessionItem 会话项
type SessionItem struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ==================== WebSocket ====================

// WebSocketChat WebSocket实时对话
// @Summary WebSocket实时对话
// @Description 通过WebSocket与AI助手进行实时对话
// @Tags assistant
// @Router /ws/assistant [get]
func (h *AssistantHandler) WebSocketChat(c *gin.Context) {
	// 升级为WebSocket连接
	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer conn.Close()

	// 创建会话上下文
	var sessionID string
	var mu sync.Mutex

	for {
		// 读取消息
		_, message, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				return
			}
			return
		}

		// 解析消息
		var wsReq WebSocketRequest
		if err := json.Unmarshal(message, &wsReq); err != nil {
			h.sendWSError(conn, &mu, "invalid message format")
			continue
		}

		// 处理不同类型的消息
		switch wsReq.Type {
		case "chat":
			if wsReq.SessionID != "" {
				sessionID = wsReq.SessionID
			}

			// 流式响应
			chatReq := &assistant.ChatRequest{
				SessionID: sessionID,
				Message:   wsReq.Message,
			}

			// 使用非流式Chat（简化实现）
			resp, err := h.assistant.Chat(c.Request.Context(), chatReq)
			if err != nil {
				h.sendWSError(conn, &mu, err.Error())
				continue
			}

			// 更新sessionID
			if sessionID == "" {
				sessionID = resp.SessionID
			}

			// 发送响应
			h.sendWSResponse(conn, &mu, &WebSocketResponse{
				Type:      "message",
				SessionID: resp.SessionID,
				Content:   resp.Message,
				ToolCalls: resp.ToolCalls,
			})

		case "clear":
			if sessionID != "" {
				h.assistant.ClearConversation(sessionID)
				sessionID = ""
			}
			h.sendWSResponse(conn, &mu, &WebSocketResponse{
				Type:    "cleared",
				Content: "session cleared",
			})

		default:
			h.sendWSError(conn, &mu, "unknown message type")
		}
	}
}

// WebSocketRequest WebSocket请求
type WebSocketRequest struct {
	Type      string `json:"type"`       // chat, clear
	SessionID string `json:"session_id"` // 会话ID
	Message   string `json:"message"`    // 消息内容
}

// WebSocketResponse WebSocket响应
type WebSocketResponse struct {
	Type      string                   `json:"type"`                 // message, error, cleared
	SessionID string                   `json:"session_id,omitempty"` // 会话ID
	Content   string                   `json:"content,omitempty"`    // 消息内容
	ToolCalls []assistant.ToolCallInfo `json:"tool_calls,omitempty"` // 工具调用信息
	Error     string                   `json:"error,omitempty"`      // 错误信息
}

func (h *AssistantHandler) sendWSResponse(conn *websocket.Conn, mu *sync.Mutex, resp *WebSocketResponse) {
	mu.Lock()
	defer mu.Unlock()
	_ = conn.WriteJSON(resp)
}

func (h *AssistantHandler) sendWSError(conn *websocket.Conn, mu *sync.Mutex, errMsg string) {
	mu.Lock()
	defer mu.Unlock()
	_ = conn.WriteJSON(&WebSocketResponse{
		Type:  "error",
		Error: errMsg,
	})
}

// 消除未使用的import警告
var _ = io.EOF
