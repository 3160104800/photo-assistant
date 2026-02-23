package service

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"photo-assistant/internal/model"
	"photo-assistant/internal/repository"
	"photo-assistant/pkg/ai"
	"photo-assistant/pkg/storage"
	"photo-assistant/pkg/vectordb"
)

// PhotoSearchService 照片搜索服务
type PhotoSearchService struct {
	photoRepo  *repository.PhotoRepository
	faceRepo   *repository.FaceRepository
	personRepo *repository.PersonRepository
	clipClient *ai.CLIPClient
	milvus     *vectordb.MilvusClient
	minio      *storage.MinIOClient
}

// NewPhotoSearchService 创建搜索服务
func NewPhotoSearchService(
	photoRepo *repository.PhotoRepository,
	faceRepo *repository.FaceRepository,
	personRepo *repository.PersonRepository,
	clipClient *ai.CLIPClient,
	milvus *vectordb.MilvusClient,
	minio *storage.MinIOClient,
) *PhotoSearchService {
	return &PhotoSearchService{
		photoRepo:  photoRepo,
		faceRepo:   faceRepo,
		personRepo: personRepo,
		clipClient: clipClient,
		milvus:     milvus,
		minio:      minio,
	}
}

// HybridSearchParams 混合搜索参数
type HybridSearchParams struct {
	// 文本查询（用于语义搜索）
	Query string `json:"query"`

	// 结构化筛选
	Scene    string   `json:"scene"`
	Tags     []string `json:"tags"`
	City     string   `json:"city"`
	Province string   `json:"province"`

	// 权重配置
	VectorWeight float64 `json:"vector_weight"` // 向量搜索权重 (0-1)
	FilterWeight float64 `json:"filter_weight"` // 结构化筛选权重 (0-1)

	// 分页
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// HybridSearchResult 混合搜索结果
type HybridSearchResult struct {
	Photo        *model.Photo `json:"photo"`
	PhotoURL     string       `json:"photo_url"`     // 完整照片URL
	ThumbnailURL string       `json:"thumbnail_url"` // 完整缩略图URL
	Score        float64      `json:"score"`         // 综合分数
	VectorScore  float64      `json:"vector_score"`  // 向量相似度分数
	FilterMatch  bool         `json:"filter_match"`  // 是否匹配结构化条件
}

// HybridSearch 混合检索（向量+结构化）
func (s *PhotoSearchService) HybridSearch(ctx context.Context, params *HybridSearchParams) ([]*HybridSearchResult, int64, error) {
	// 设置默认权重
	if params.VectorWeight == 0 && params.FilterWeight == 0 {
		params.VectorWeight = 0.6
		params.FilterWeight = 0.4
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}

	var vectorResults map[string]float64
	var err error

	// 1. 向量搜索（如果有查询文本）
	if params.Query != "" && s.clipClient != nil && s.milvus != nil {
		vectorResults, err = s.vectorSearch(ctx, params.Query, params.Limit*3)
		if err != nil {
			return nil, 0, err
		}
	}

	// 2. 结构化查询
	filterParams := &model.PhotoSearchParams{
		Scene:    params.Scene,
		Tags:     params.Tags,
		City:     params.City,
		Province: params.Province,
		Limit:    params.Limit * 3, // 多取一些用于融合
		Offset:   0,
	}
	filterPhotos, total, err := s.photoRepo.Search(ctx, filterParams)
	if err != nil {
		return nil, 0, err
	}

	// 3. 融合结果
	results := s.mergeResults(filterPhotos, vectorResults, params)

	// 4. 排序
	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})

	// 5. 分页
	start := params.Offset
	end := start + params.Limit
	if start > len(results) {
		return []*HybridSearchResult{}, total, nil
	}
	if end > len(results) {
		end = len(results)
	}

	finalResults := results[start:end]

	// 6. 填充完整URL
	s.fillPhotoURLs(ctx, finalResults)

	return finalResults, total, nil
}

// fillPhotoURLs 填充照片URL
func (s *PhotoSearchService) fillPhotoURLs(ctx context.Context, results []*HybridSearchResult) {
	if s.minio == nil {
		return
	}
	for _, r := range results {
		if r.Photo != nil {
			// 获取照片URL (1小时有效)
			if url, err := s.minio.GetPhotoURL(ctx, r.Photo.FilePath, time.Hour); err == nil {
				r.PhotoURL = url
			}
			// 获取缩略图URL
			thumbPath := r.Photo.FilePath[:len(r.Photo.FilePath)-len(".jpg")] + "_thumb.jpg"
			if url, err := s.minio.GetThumbnailURL(ctx, thumbPath, time.Hour); err == nil {
				r.ThumbnailURL = url
			}
		}
	}
}

// vectorSearch 向量搜索
func (s *PhotoSearchService) vectorSearch(ctx context.Context, query string, topK int) (map[string]float64, error) {
	// 生成文本向量
	embedding, err := s.clipClient.GetTextEmbedding(ctx, query)
	if err != nil {
		return nil, err
	}

	// 在Milvus中搜索
	ids, scores, err := s.milvus.SearchSimilarPhotos(ctx, embedding, topK)
	if err != nil {
		return nil, err
	}

	// 转换为map（ID -> 相似度分数）
	result := make(map[string]float64)
	for i, id := range ids {
		// L2距离转相似度（距离越小越相似）
		similarity := 1.0 / (1.0 + float64(scores[i]))
		result[id] = similarity
	}
	return result, nil
}

// mergeResults 融合结果
func (s *PhotoSearchService) mergeResults(
	filterPhotos []*model.Photo,
	vectorResults map[string]float64,
	params *HybridSearchParams,
) []*HybridSearchResult {
	photoMap := make(map[string]*HybridSearchResult)

	// 处理结构化搜索结果
	for _, photo := range filterPhotos {
		id := photo.ID.String()
		photoMap[id] = &HybridSearchResult{
			Photo:       photo,
			FilterMatch: true,
			Score:       params.FilterWeight, // 基础分
		}
	}

	// 处理向量搜索结果
	for id, vectorScore := range vectorResults {
		if result, exists := photoMap[id]; exists {
			// 已存在，累加分数
			result.VectorScore = vectorScore
			result.Score += vectorScore * params.VectorWeight
		} else {
			// 仅向量匹配，需要查询照片详情
			photoID, err := uuid.Parse(id)
			if err != nil {
				continue
			}
			photo, err := s.photoRepo.GetByID(context.Background(), photoID)
			if err != nil {
				continue
			}
			photoMap[id] = &HybridSearchResult{
				Photo:       photo,
				VectorScore: vectorScore,
				FilterMatch: false,
				Score:       vectorScore * params.VectorWeight,
			}
		}
	}

	// 转换为切片
	results := make([]*HybridSearchResult, 0, len(photoMap))
	for _, r := range photoMap {
		results = append(results, r)
	}
	return results
}

// PersonPhotoGroup 人物照片聚合结果
type PersonPhotoGroup struct {
	Person     *model.Person          `json:"person"`
	PhotoCount int                    `json:"photo_count"`
	Photos     []*HybridSearchResult  `json:"photos"`
	FaceCount  int                    `json:"face_count"`
}

// GetPhotosByPerson 按人物聚合照片
func (s *PhotoSearchService) GetPhotosByPerson(ctx context.Context, personID uuid.UUID, limit int) (*PersonPhotoGroup, error) {
	// 获取人物信息
	person, err := s.personRepo.GetByID(ctx, personID)
	if err != nil {
		return nil, err
	}

	// 获取该人物的所有人脸
	faces, err := s.faceRepo.GetByPersonID(ctx, personID)
	if err != nil {
		return nil, err
	}

	// 收集照片ID
	photoIDSet := make(map[uuid.UUID]bool)
	for _, face := range faces {
		photoIDSet[face.PhotoID] = true
	}

	// 获取照片列表
	photoIDs := make([]uuid.UUID, 0, len(photoIDSet))
	for id := range photoIDSet {
		photoIDs = append(photoIDs, id)
	}

	photos, err := s.photoRepo.ListByIDs(ctx, photoIDs)
	if err != nil {
		return nil, err
	}

	// 限制返回数量
	if limit > 0 && len(photos) > limit {
		photos = photos[:limit]
	}

	// 转换为HybridSearchResult并填充URL
	results := make([]*HybridSearchResult, 0, len(photos))
	for _, photo := range photos {
		results = append(results, &HybridSearchResult{
			Photo: photo,
			Score: 1.0,
		})
	}
	s.fillPhotoURLs(ctx, results)

	return &PersonPhotoGroup{
		Person:     person,
		PhotoCount: len(photoIDSet),
		Photos:     results,
		FaceCount:  len(faces),
	}, nil
}

// GetAllPersonsWithPhotos 获取所有人物及其照片统计
func (s *PhotoSearchService) GetAllPersonsWithPhotos(ctx context.Context) ([]*PersonPhotoGroup, error) {
	// 获取所有人物
	persons, err := s.personRepo.ListAll(ctx, 0, 100)
	if err != nil {
		return nil, err
	}

	results := make([]*PersonPhotoGroup, 0, len(persons))
	for _, person := range persons {
		// 获取该人物的人脸数
		faceCount, err := s.faceRepo.CountByPersonID(ctx, person.ID)
		if err != nil {
			continue
		}

		// 获取照片数（去重）
		faces, err := s.faceRepo.GetByPersonID(ctx, person.ID)
		if err != nil {
			continue
		}
		photoIDSet := make(map[uuid.UUID]bool)
		for _, face := range faces {
			photoIDSet[face.PhotoID] = true
		}

		results = append(results, &PersonPhotoGroup{
			Person:     person,
			PhotoCount: len(photoIDSet),
			FaceCount:  int(faceCount),
		})
	}

	// 按照片数排序
	sort.Slice(results, func(i, j int) bool {
		return results[i].PhotoCount > results[j].PhotoCount
	})

	return results, nil
}

// SearchByText 纯文本语义搜索
func (s *PhotoSearchService) SearchByText(ctx context.Context, query string, limit int) ([]*HybridSearchResult, error) {
	if s.clipClient == nil || s.milvus == nil {
		return nil, nil
	}

	vectorResults, err := s.vectorSearch(ctx, query, limit)
	if err != nil {
		return nil, err
	}

	results := make([]*HybridSearchResult, 0, len(vectorResults))
	for id, score := range vectorResults {
		photoID, err := uuid.Parse(id)
		if err != nil {
			continue
		}
		photo, err := s.photoRepo.GetByID(ctx, photoID)
		if err != nil {
			continue
		}
		results = append(results, &HybridSearchResult{
			Photo:       photo,
			Score:       score,
			VectorScore: score,
		})
	}

	// 按分数排序
	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})

	// 填充URL
	s.fillPhotoURLs(ctx, results)

	return results, nil
}
