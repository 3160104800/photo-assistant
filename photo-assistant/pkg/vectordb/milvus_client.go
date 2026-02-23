package vectordb

import (
	"context"
	"fmt"

	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
)

// Collection名称
const (
	PhotoCollectionName = "photo_embeddings"
	FaceCollectionName  = "face_embeddings"
)

// 向量维度
const (
	PhotoEmbeddingDim = 512 // CLIP模型输出维度
	FaceEmbeddingDim  = 512 // InsightFace输出维度
)

// MilvusConfig Milvus配置
type MilvusConfig struct {
	Address  string
	Username string
	Password string
}

// MilvusClient Milvus客户端封装
type MilvusClient struct {
	client client.Client
	config *MilvusConfig
}

// NewMilvusClient 创建Milvus客户端
func NewMilvusClient(cfg *MilvusConfig) (*MilvusClient, error) {
	ctx := context.Background()

	c, err := client.NewClient(ctx, client.Config{
		Address:  cfg.Address,
		Username: cfg.Username,
		Password: cfg.Password,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to milvus: %w", err)
	}

	return &MilvusClient{
		client: c,
		config: cfg,
	}, nil
}

// Close 关闭连接
func (m *MilvusClient) Close() error {
	return m.client.Close()
}

// ==================== Collection管理 ====================

// InitCollections 初始化所有Collection
func (m *MilvusClient) InitCollections(ctx context.Context) error {
	// 创建照片向量Collection
	if err := m.createPhotoCollection(ctx); err != nil {
		return err
	}

	// 创建人脸向量Collection
	if err := m.createFaceCollection(ctx); err != nil {
		return err
	}

	return nil
}

// createPhotoCollection 创建照片向量Collection
func (m *MilvusClient) createPhotoCollection(ctx context.Context) error {
	exists, err := m.client.HasCollection(ctx, PhotoCollectionName)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	schema := &entity.Schema{
		CollectionName: PhotoCollectionName,
		Description:    "Photo image embeddings for semantic search",
		Fields: []*entity.Field{
			{
				Name:       "id",
				DataType:   entity.FieldTypeVarChar,
				PrimaryKey: true,
				AutoID:     false,
				TypeParams: map[string]string{"max_length": "36"}, // UUID长度
			},
			{
				Name:     "embedding",
				DataType: entity.FieldTypeFloatVector,
				TypeParams: map[string]string{
					"dim": fmt.Sprintf("%d", PhotoEmbeddingDim),
				},
			},
		},
	}

	if err := m.client.CreateCollection(ctx, schema, 2); err != nil {
		return fmt.Errorf("failed to create photo collection: %w", err)
	}

	// 创建索引
	idx, err := entity.NewIndexIvfFlat(entity.L2, 128)
	if err != nil {
		return err
	}
	if err := m.client.CreateIndex(ctx, PhotoCollectionName, "embedding", idx, false); err != nil {
		return fmt.Errorf("failed to create photo index: %w", err)
	}

	// 加载Collection到内存
	if err := m.client.LoadCollection(ctx, PhotoCollectionName, false); err != nil {
		return fmt.Errorf("failed to load photo collection: %w", err)
	}

	return nil
}

// createFaceCollection 创建人脸向量Collection
func (m *MilvusClient) createFaceCollection(ctx context.Context) error {
	exists, err := m.client.HasCollection(ctx, FaceCollectionName)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	schema := &entity.Schema{
		CollectionName: FaceCollectionName,
		Description:    "Face embeddings for face recognition",
		Fields: []*entity.Field{
			{
				Name:       "id",
				DataType:   entity.FieldTypeVarChar,
				PrimaryKey: true,
				AutoID:     false,
				TypeParams: map[string]string{"max_length": "36"},
			},
			{
				Name:     "embedding",
				DataType: entity.FieldTypeFloatVector,
				TypeParams: map[string]string{
					"dim": fmt.Sprintf("%d", FaceEmbeddingDim),
				},
			},
		},
	}

	if err := m.client.CreateCollection(ctx, schema, 2); err != nil {
		return fmt.Errorf("failed to create face collection: %w", err)
	}

	// 创建索引
	idx, err := entity.NewIndexIvfFlat(entity.L2, 128)
	if err != nil {
		return err
	}
	if err := m.client.CreateIndex(ctx, FaceCollectionName, "embedding", idx, false); err != nil {
		return fmt.Errorf("failed to create face index: %w", err)
	}

	// 加载Collection到内存
	if err := m.client.LoadCollection(ctx, FaceCollectionName, false); err != nil {
		return fmt.Errorf("failed to load face collection: %w", err)
	}

	return nil
}

// ==================== 照片向量操作 ====================

// InsertPhotoEmbedding 插入照片向量
func (m *MilvusClient) InsertPhotoEmbedding(ctx context.Context, id string, embedding []float32) error {
	ids := []string{id}
	embeddings := [][]float32{embedding}

	idColumn := entity.NewColumnVarChar("id", ids)
	embeddingColumn := entity.NewColumnFloatVector("embedding", PhotoEmbeddingDim, embeddings)

	_, err := m.client.Insert(ctx, PhotoCollectionName, "", idColumn, embeddingColumn)
	return err
}

// BatchInsertPhotoEmbeddings 批量插入照片向量
func (m *MilvusClient) BatchInsertPhotoEmbeddings(ctx context.Context, ids []string, embeddings [][]float32) error {
	idColumn := entity.NewColumnVarChar("id", ids)
	embeddingColumn := entity.NewColumnFloatVector("embedding", PhotoEmbeddingDim, embeddings)

	_, err := m.client.Insert(ctx, PhotoCollectionName, "", idColumn, embeddingColumn)
	return err
}

// SearchSimilarPhotos 搜索相似照片
func (m *MilvusClient) SearchSimilarPhotos(ctx context.Context, embedding []float32, topK int) ([]string, []float32, error) {
	vectors := []entity.Vector{entity.FloatVector(embedding)}

	sp, err := entity.NewIndexIvfFlatSearchParam(16)
	if err != nil {
		return nil, nil, err
	}

	results, err := m.client.Search(
		ctx,
		PhotoCollectionName,
		nil,
		"",
		[]string{"id"},
		vectors,
		"embedding",
		entity.L2,
		topK,
		sp,
	)
	if err != nil {
		return nil, nil, err
	}

	if len(results) == 0 {
		return nil, nil, nil
	}

	ids := make([]string, 0, results[0].ResultCount)
	scores := make([]float32, 0, results[0].ResultCount)

	for i := 0; i < results[0].ResultCount; i++ {
		idCol, ok := results[0].Fields.GetColumn("id").(*entity.ColumnVarChar)
		if ok {
			id, _ := idCol.ValueByIdx(i)
			ids = append(ids, id)
		}
		scores = append(scores, results[0].Scores[i])
	}

	return ids, scores, nil
}

// DeletePhotoEmbedding 删除照片向量
func (m *MilvusClient) DeletePhotoEmbedding(ctx context.Context, id string) error {
	return m.client.Delete(ctx, PhotoCollectionName, "", fmt.Sprintf("id == \"%s\"", id))
}

// ==================== 人脸向量操作 ====================

// normalizeEmbedding L2归一化向量
func normalizeEmbedding(embedding []float32) []float32 {
	var sumSq float64
	for _, v := range embedding {
		sumSq += float64(v) * float64(v)
	}
	if sumSq < 1e-10 {
		return embedding
	}
	
	// 计算 L2 范数的倒数
	invNorm := 1.0 / (sumSq * 0.5) // 近似 sqrt
	// 简化: 用牛顿法计算 sqrt
	x := sumSq
	for i := 0; i < 10; i++ {
		x = 0.5 * (x + sumSq/x)
	}
	invNorm = 1.0 / x
	
	result := make([]float32, len(embedding))
	for i, v := range embedding {
		result[i] = float32(float64(v) * invNorm)
	}
	return result
}

// InsertFaceEmbedding 插入人脸向量
func (m *MilvusClient) InsertFaceEmbedding(ctx context.Context, id string, embedding []float32) error {
	ids := []string{id}
	// 归一化向量
	normalized := normalizeEmbedding(embedding)
	embeddings := [][]float32{normalized}

	idColumn := entity.NewColumnVarChar("id", ids)
	embeddingColumn := entity.NewColumnFloatVector("embedding", FaceEmbeddingDim, embeddings)

	_, err := m.client.Insert(ctx, FaceCollectionName, "", idColumn, embeddingColumn)
	return err
}

// BatchInsertFaceEmbeddings 批量插入人脸向量
func (m *MilvusClient) BatchInsertFaceEmbeddings(ctx context.Context, ids []string, embeddings [][]float32) error {
	idColumn := entity.NewColumnVarChar("id", ids)
	embeddingColumn := entity.NewColumnFloatVector("embedding", FaceEmbeddingDim, embeddings)

	_, err := m.client.Insert(ctx, FaceCollectionName, "", idColumn, embeddingColumn)
	return err
}

// SearchSimilarFaces 搜索相似人脸
func (m *MilvusClient) SearchSimilarFaces(ctx context.Context, embedding []float32, topK int) ([]string, []float32, error) {
	// 归一化查询向量
	normalized := normalizeEmbedding(embedding)
	vectors := []entity.Vector{entity.FloatVector(normalized)}

	sp, err := entity.NewIndexIvfFlatSearchParam(16)
	if err != nil {
		return nil, nil, err
	}

	results, err := m.client.Search(
		ctx,
		FaceCollectionName,
		nil,
		"",
		[]string{"id"},
		vectors,
		"embedding",
		entity.L2,
		topK,
		sp,
	)
	if err != nil {
		return nil, nil, err
	}

	if len(results) == 0 {
		return nil, nil, nil
	}

	ids := make([]string, 0, results[0].ResultCount)
	scores := make([]float32, 0, results[0].ResultCount)

	for i := 0; i < results[0].ResultCount; i++ {
		idCol, ok := results[0].Fields.GetColumn("id").(*entity.ColumnVarChar)
		if ok {
			id, _ := idCol.ValueByIdx(i)
			ids = append(ids, id)
		}
		scores = append(scores, results[0].Scores[i])
	}

	return ids, scores, nil
}

// DeleteFaceEmbedding 删除人脸向量
func (m *MilvusClient) DeleteFaceEmbedding(ctx context.Context, id string) error {
	return m.client.Delete(ctx, FaceCollectionName, "", fmt.Sprintf("id == \"%s\"", id))
}

// ==================== 工具方法 ====================

// GetCollectionStats 获取Collection统计信息
func (m *MilvusClient) GetCollectionStats(ctx context.Context, collectionName string) (int64, error) {
	stats, err := m.client.GetCollectionStatistics(ctx, collectionName)
	if err != nil {
		return 0, err
	}

	if rowCount, ok := stats["row_count"]; ok {
		var count int64
		fmt.Sscanf(rowCount, "%d", &count)
		return count, nil
	}

	return 0, nil
}

// Flush 刷新Collection数据到磁盘
func (m *MilvusClient) Flush(ctx context.Context, collectionName string) error {
	return m.client.Flush(ctx, collectionName, false)
}
