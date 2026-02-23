package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"photo-assistant/internal/model"
)

// ConversationRepository 对话数据访问层
type ConversationRepository struct {
	db *gorm.DB
}

// NewConversationRepository 创建ConversationRepository实例
func NewConversationRepository(db *gorm.DB) *ConversationRepository {
	return &ConversationRepository{db: db}
}

// ==================== Conversation CRUD ====================

// CreateConversation 创建会话
func (r *ConversationRepository) CreateConversation(ctx context.Context, conv *model.Conversation) error {
	return r.db.WithContext(ctx).Create(conv).Error
}

// GetConversationByID 根据ID获取会话
func (r *ConversationRepository) GetConversationByID(ctx context.Context, id uuid.UUID) (*model.Conversation, error) {
	var conv model.Conversation
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&conv).Error
	if err != nil {
		return nil, err
	}
	return &conv, nil
}

// GetConversationWithMessages 获取会话及其所有消息
func (r *ConversationRepository) GetConversationWithMessages(ctx context.Context, id uuid.UUID) (*model.Conversation, error) {
	var conv model.Conversation
	err := r.db.WithContext(ctx).
		Preload("Messages", func(db *gorm.DB) *gorm.DB {
			return db.Order("created_at ASC")
		}).
		Where("id = ?", id).First(&conv).Error
	if err != nil {
		return nil, err
	}
	return &conv, nil
}

// UpdateConversation 更新会话
func (r *ConversationRepository) UpdateConversation(ctx context.Context, conv *model.Conversation) error {
	return r.db.WithContext(ctx).Save(conv).Error
}

// DeleteConversation 删除会话（级联删除消息）
func (r *ConversationRepository) DeleteConversation(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Conversation{}).Error
}

// ==================== Conversation 查询 ====================

// ListConversationsByUserID 获取用户的会话列表
func (r *ConversationRepository) ListConversationsByUserID(ctx context.Context, userID string, offset, limit int) ([]*model.Conversation, error) {
	var convs []*model.Conversation
	query := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("updated_at DESC")

	if limit > 0 {
		query = query.Offset(offset).Limit(limit)
	}

	err := query.Find(&convs).Error
	return convs, err
}

// ListRecentConversations 获取最近的会话列表
func (r *ConversationRepository) ListRecentConversations(ctx context.Context, limit int) ([]*model.Conversation, error) {
	var convs []*model.Conversation
	query := r.db.WithContext(ctx).Order("updated_at DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	err := query.Find(&convs).Error
	return convs, err
}

// ListConversations 获取会话列表（带分页）
func (r *ConversationRepository) ListConversations(ctx context.Context, limit, offset int) ([]*model.Conversation, int64, error) {
	var convs []*model.Conversation
	var total int64

	// 获取总数
	if err := r.db.WithContext(ctx).Model(&model.Conversation{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 获取列表
	query := r.db.WithContext(ctx).Order("updated_at DESC")
	if limit > 0 {
		query = query.Limit(limit).Offset(offset)
	}

	err := query.Find(&convs).Error
	return convs, total, err
}

// SearchConversationsByTitle 根据标题搜索会话
func (r *ConversationRepository) SearchConversationsByTitle(ctx context.Context, keyword string) ([]*model.Conversation, error) {
	var convs []*model.Conversation
	err := r.db.WithContext(ctx).
		Where("title ILIKE ?", "%"+keyword+"%").
		Order("updated_at DESC").
		Find(&convs).Error
	return convs, err
}

// ==================== Conversation 更新 ====================

// UpdateTitle 更新会话标题
func (r *ConversationRepository) UpdateTitle(ctx context.Context, id uuid.UUID, title string) error {
	return r.db.WithContext(ctx).
		Model(&model.Conversation{}).
		Where("id = ?", id).
		Update("title", title).Error
}

// UpdateSummary 更新会话摘要
func (r *ConversationRepository) UpdateSummary(ctx context.Context, id uuid.UUID, summary string) error {
	return r.db.WithContext(ctx).
		Model(&model.Conversation{}).
		Where("id = ?", id).
		Update("summary", summary).Error
}

// IncrementMessageCount 增加消息计数
func (r *ConversationRepository) IncrementMessageCount(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).
		Model(&model.Conversation{}).
		Where("id = ?", id).
		UpdateColumn("message_count", gorm.Expr("message_count + 1")).Error
}

// ==================== Message CRUD ====================

// CreateMessage 创建消息
func (r *ConversationRepository) CreateMessage(ctx context.Context, msg *model.Message) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 创建消息
		if err := tx.Create(msg).Error; err != nil {
			return err
		}

		// 更新会话的消息计数和更新时间
		if err := tx.Model(&model.Conversation{}).
			Where("id = ?", msg.ConversationID).
			Updates(map[string]interface{}{
				"message_count": gorm.Expr("message_count + 1"),
				"updated_at":    msg.CreatedAt,
			}).Error; err != nil {
			return err
		}

		return nil
	})
}

// GetMessageByID 根据ID获取消息
func (r *ConversationRepository) GetMessageByID(ctx context.Context, id uuid.UUID) (*model.Message, error) {
	var msg model.Message
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&msg).Error
	if err != nil {
		return nil, err
	}
	return &msg, nil
}

// DeleteMessage 删除消息
func (r *ConversationRepository) DeleteMessage(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Message{}).Error
}

// BatchCreateMessages 批量创建消息
func (r *ConversationRepository) BatchCreateMessages(ctx context.Context, msgs []*model.Message) error {
	if len(msgs) == 0 {
		return nil
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 批量创建消息
		if err := tx.CreateInBatches(msgs, 100).Error; err != nil {
			return err
		}

		// 更新会话的消息计数
		convID := msgs[0].ConversationID
		if err := tx.Model(&model.Conversation{}).
			Where("id = ?", convID).
			UpdateColumn("message_count", gorm.Expr("message_count + ?", len(msgs))).Error; err != nil {
			return err
		}

		return nil
	})
}

// ==================== Message 查询 ====================

// GetMessagesByConversationID 获取会话的所有消息
func (r *ConversationRepository) GetMessagesByConversationID(ctx context.Context, convID uuid.UUID) ([]*model.Message, error) {
	var msgs []*model.Message
	err := r.db.WithContext(ctx).
		Where("conversation_id = ?", convID).
		Order("created_at ASC").
		Find(&msgs).Error
	return msgs, err
}

// GetRecentMessages 获取会话的最近N条消息
func (r *ConversationRepository) GetRecentMessages(ctx context.Context, convID uuid.UUID, limit int) ([]*model.Message, error) {
	var msgs []*model.Message
	err := r.db.WithContext(ctx).
		Where("conversation_id = ?", convID).
		Order("created_at DESC").
		Limit(limit).
		Find(&msgs).Error

	// 反转顺序，按时间正序返回
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}

	return msgs, err
}

// GetMessagesByRole 获取指定角色的消息
func (r *ConversationRepository) GetMessagesByRole(ctx context.Context, convID uuid.UUID, role string) ([]*model.Message, error) {
	var msgs []*model.Message
	err := r.db.WithContext(ctx).
		Where("conversation_id = ? AND role = ?", convID, role).
		Order("created_at ASC").
		Find(&msgs).Error
	return msgs, err
}

// GetLastMessage 获取会话的最后一条消息
func (r *ConversationRepository) GetLastMessage(ctx context.Context, convID uuid.UUID) (*model.Message, error) {
	var msg model.Message
	err := r.db.WithContext(ctx).
		Where("conversation_id = ?", convID).
		Order("created_at DESC").
		First(&msg).Error
	if err != nil {
		return nil, err
	}
	return &msg, nil
}

// ==================== 统计方法 ====================

// CountConversations 获取会话总数
func (r *ConversationRepository) CountConversations(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Conversation{}).Count(&count).Error
	return count, err
}

// CountConversationsByUserID 获取用户的会话数量
func (r *ConversationRepository) CountConversationsByUserID(ctx context.Context, userID string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Conversation{}).
		Where("user_id = ?", userID).
		Count(&count).Error
	return count, err
}

// CountMessages 获取消息总数
func (r *ConversationRepository) CountMessages(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Message{}).Count(&count).Error
	return count, err
}

// CountMessagesByConversationID 获取会话的消息数量
func (r *ConversationRepository) CountMessagesByConversationID(ctx context.Context, convID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Message{}).
		Where("conversation_id = ?", convID).
		Count(&count).Error
	return count, err
}

// CountMessagesByRole 按角色统计消息数量
func (r *ConversationRepository) CountMessagesByRole(ctx context.Context) (map[string]int64, error) {
	var results []struct {
		Role  string
		Count int64
	}
	err := r.db.WithContext(ctx).Model(&model.Message{}).
		Select("role, count(*) as count").
		Group("role").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.Role] = r.Count
	}
	return counts, nil
}

// GetTotalTokenUsage 获取总Token使用量
func (r *ConversationRepository) GetTotalTokenUsage(ctx context.Context) (*model.TokenUsage, error) {
	var result struct {
		PromptTokens     int64
		CompletionTokens int64
	}
	err := r.db.WithContext(ctx).Model(&model.Message{}).
		Select("COALESCE(SUM(prompt_tokens), 0) as prompt_tokens, COALESCE(SUM(completion_tokens), 0) as completion_tokens").
		Scan(&result).Error
	if err != nil {
		return nil, err
	}

	return &model.TokenUsage{
		PromptTokens:     int(result.PromptTokens),
		CompletionTokens: int(result.CompletionTokens),
		TotalTokens:      int(result.PromptTokens + result.CompletionTokens),
	}, nil
}

// GetConversationTokenUsage 获取会话的Token使用量
func (r *ConversationRepository) GetConversationTokenUsage(ctx context.Context, convID uuid.UUID) (*model.TokenUsage, error) {
	var result struct {
		PromptTokens     int64
		CompletionTokens int64
	}
	err := r.db.WithContext(ctx).Model(&model.Message{}).
		Select("COALESCE(SUM(prompt_tokens), 0) as prompt_tokens, COALESCE(SUM(completion_tokens), 0) as completion_tokens").
		Where("conversation_id = ?", convID).
		Scan(&result).Error
	if err != nil {
		return nil, err
	}

	return &model.TokenUsage{
		PromptTokens:     int(result.PromptTokens),
		CompletionTokens: int(result.CompletionTokens),
		TotalTokens:      int(result.PromptTokens + result.CompletionTokens),
	}, nil
}

// GetStats 获取综合统计信息
func (r *ConversationRepository) GetStats(ctx context.Context) (*model.ConversationStats, error) {
	stats := &model.ConversationStats{}

	// 会话总数
	convCount, err := r.CountConversations(ctx)
	if err != nil {
		return nil, err
	}
	stats.TotalConversations = convCount

	// 消息总数
	msgCount, err := r.CountMessages(ctx)
	if err != nil {
		return nil, err
	}
	stats.TotalMessages = msgCount

	// Token使用量
	tokenUsage, err := r.GetTotalTokenUsage(ctx)
	if err != nil {
		return nil, err
	}
	stats.TotalTokenUsage = *tokenUsage

	// 按角色统计
	byRole, err := r.CountMessagesByRole(ctx)
	if err != nil {
		return nil, err
	}
	stats.ByRole = byRole

	return stats, nil
}

// ==================== 清理方法 ====================

// DeleteOldConversations 删除指定天数前的会话
func (r *ConversationRepository) DeleteOldConversations(ctx context.Context, days int) (int64, error) {
	result := r.db.WithContext(ctx).
		Where("updated_at < NOW() - INTERVAL '1 day' * ?", days).
		Delete(&model.Conversation{})
	return result.RowsAffected, result.Error
}

// DeleteEmptyConversations 删除没有消息的会话
func (r *ConversationRepository) DeleteEmptyConversations(ctx context.Context) (int64, error) {
	result := r.db.WithContext(ctx).
		Where("message_count = 0").
		Delete(&model.Conversation{})
	return result.RowsAffected, result.Error
}
