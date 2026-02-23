package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"photo-assistant/internal/repository"
	"photo-assistant/internal/service"
)

// ToolExecutor 工具执行器
type ToolExecutor struct {
	photoRepo    *repository.PhotoRepository
	personRepo   *repository.PersonRepository
	searchSvc    *service.PhotoSearchService
	statsSvc     *service.StatisticsService
}

// NewToolExecutor 创建工具执行器
func NewToolExecutor(
	photoRepo *repository.PhotoRepository,
	personRepo *repository.PersonRepository,
	searchSvc *service.PhotoSearchService,
	statsSvc *service.StatisticsService,
) *ToolExecutor {
	return &ToolExecutor{
		photoRepo:  photoRepo,
		personRepo: personRepo,
		searchSvc:  searchSvc,
		statsSvc:   statsSvc,
	}
}

// Execute 执行工具调用
func (e *ToolExecutor) Execute(ctx context.Context, toolName string, arguments string) (string, error) {
	switch toolName {
	case ToolSearchPhotos:
		return e.executeSearchPhotos(ctx, arguments)
	case ToolGetStatistics:
		return e.executeGetStatistics(ctx, arguments)
	case ToolGetPersonPhotos:
		return e.executeGetPersonPhotos(ctx, arguments)
	case ToolListPersons:
		return e.executeListPersons(ctx, arguments)
	case ToolCountPhotos:
		return e.executeCountPhotos(ctx, arguments)
	case ToolGetTimeline:
		return e.executeGetTimeline(ctx, arguments)
	default:
		return "", fmt.Errorf("unknown tool: %s", toolName)
	}
}

// ==================== 工具执行实现 ====================

// executeSearchPhotos 执行搜索照片
func (e *ToolExecutor) executeSearchPhotos(ctx context.Context, arguments string) (string, error) {
	var params SearchPhotosParams
	if err := json.Unmarshal([]byte(arguments), &params); err != nil {
		return "", fmt.Errorf("parse arguments: %w", err)
	}

	// 设置默认值
	if params.Limit <= 0 {
		params.Limit = 20
	}
	if params.Limit > 50 {
		params.Limit = 50
	}

	// 调用混合检索服务
	searchParams := &service.HybridSearchParams{
		Query:        params.Query,
		Scene:        params.Scene,
		Tags:         params.Tags,
		City:         params.City,
		Province:     params.Province,
		VectorWeight: 0.6,
		FilterWeight: 0.4,
		Limit:        params.Limit,
	}

	results, total, err := e.searchSvc.HybridSearch(ctx, searchParams)
	if err != nil {
		return "", fmt.Errorf("search photos: %w", err)
	}

	// 构建结果
	output := struct {
		Total  int64                   `json:"total"`
		Count  int                     `json:"count"`
		Photos []map[string]interface{} `json:"photos"`
	}{
		Total:  total,
		Count:  len(results),
		Photos: make([]map[string]interface{}, 0, len(results)),
	}

	for _, r := range results {
		photo := map[string]interface{}{
			"id":        r.Photo.ID.String(),
			"file_name": r.Photo.FileName,
			"scene":     r.Photo.Scene,
			"tags":      r.Photo.Tags,
			"city":      r.Photo.City,
			"province":  r.Photo.Province,
			"score":     r.Score,
		}
		if r.PhotoURL != "" {
			photo["url"] = r.PhotoURL
		}
		if r.ThumbnailURL != "" {
			photo["thumbnail_url"] = r.ThumbnailURL
		}
		if r.Photo.TakenAt != nil {
			photo["taken_at"] = r.Photo.TakenAt.Format("2006-01-02 15:04:05")
		}
		output.Photos = append(output.Photos, photo)
	}

	return toJSON(output), nil
}

// executeGetStatistics 执行获取统计
func (e *ToolExecutor) executeGetStatistics(ctx context.Context, arguments string) (string, error) {
	var params GetStatisticsParams
	if err := json.Unmarshal([]byte(arguments), &params); err != nil {
		return "", fmt.Errorf("parse arguments: %w", err)
	}

	if params.Limit <= 0 {
		params.Limit = 10
	}

	switch params.Type {
	case "overview":
		overview, err := e.statsSvc.GetOverview(ctx)
		if err != nil {
			return "", err
		}
		return toJSON(overview), nil

	case "scenes":
		stats, err := e.statsSvc.GetSceneStats(ctx, params.Limit)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{"scenes": stats}), nil

	case "tags":
		stats, err := e.statsSvc.GetTagStats(ctx, params.Limit)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{"tags": stats}), nil

	case "cameras":
		stats, err := e.statsSvc.GetCameraModelStats(ctx, params.Limit)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{"cameras": stats}), nil

	case "locations":
		cities, err := e.statsSvc.GetCityStats(ctx, params.Limit)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{"cities": cities}), nil

	case "persons":
		stats, err := e.statsSvc.GetPersonStats(ctx, params.Limit)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{"persons": stats}), nil

	default:
		return "", fmt.Errorf("unknown statistics type: %s", params.Type)
	}
}

// executeGetPersonPhotos 执行获取人物照片
func (e *ToolExecutor) executeGetPersonPhotos(ctx context.Context, arguments string) (string, error) {
	var params GetPersonPhotosParams
	if err := json.Unmarshal([]byte(arguments), &params); err != nil {
		return "", fmt.Errorf("parse arguments: %w", err)
	}

	personID, err := uuid.Parse(params.PersonID)
	if err != nil {
		return "", fmt.Errorf("invalid person_id: %w", err)
	}

	if params.Limit <= 0 {
		params.Limit = 50
	}

	group, err := e.searchSvc.GetPhotosByPerson(ctx, personID, params.Limit)
	if err != nil {
		return "", fmt.Errorf("get person photos: %w", err)
	}

	// 构建结果
	output := struct {
		PersonID   string                   `json:"person_id"`
		PersonName string                   `json:"person_name"`
		PhotoCount int                      `json:"photo_count"`
		FaceCount  int                      `json:"face_count"`
		Photos     []map[string]interface{} `json:"photos"`
	}{
		PersonID:   group.Person.ID.String(),
		PersonName: group.Person.Name,
		PhotoCount: group.PhotoCount,
		FaceCount:  group.FaceCount,
		Photos:     make([]map[string]interface{}, 0, len(group.Photos)),
	}

	for _, r := range group.Photos {
		photo := map[string]interface{}{
			"id":        r.Photo.ID.String(),
			"file_name": r.Photo.FileName,
			"scene":     r.Photo.Scene,
		}
		if r.PhotoURL != "" {
			photo["url"] = r.PhotoURL
		}
		if r.ThumbnailURL != "" {
			photo["thumbnail_url"] = r.ThumbnailURL
		}
		output.Photos = append(output.Photos, photo)
	}

	return toJSON(output), nil
}

// executeListPersons 执行列出人物
func (e *ToolExecutor) executeListPersons(ctx context.Context, arguments string) (string, error) {
	var params ListPersonsParams
	if err := json.Unmarshal([]byte(arguments), &params); err != nil {
		return "", fmt.Errorf("parse arguments: %w", err)
	}

	if params.Limit <= 0 {
		params.Limit = 20
	}

	stats, err := e.statsSvc.GetPersonStats(ctx, params.Limit)
	if err != nil {
		return "", fmt.Errorf("list persons: %w", err)
	}

	output := struct {
		Count   int                   `json:"count"`
		Persons []map[string]interface{} `json:"persons"`
	}{
		Count:   len(stats),
		Persons: make([]map[string]interface{}, 0, len(stats)),
	}

	for _, s := range stats {
		output.Persons = append(output.Persons, map[string]interface{}{
			"person_id":   s.PersonID,
			"person_name": s.PersonName,
			"photo_count": s.PhotoCount,
			"face_count":  s.FaceCount,
		})
	}

	return toJSON(output), nil
}

// executeCountPhotos 执行统计照片数量
func (e *ToolExecutor) executeCountPhotos(ctx context.Context, arguments string) (string, error) {
	var params CountPhotosParams
	if err := json.Unmarshal([]byte(arguments), &params); err != nil {
		return "", fmt.Errorf("parse arguments: %w", err)
	}

	// 如果没有任何条件，返回总数
	if params.Scene == "" && params.Tag == "" && params.City == "" && params.Province == "" {
		total, err := e.photoRepo.Count(ctx)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{
			"total": total,
			"filter": "all photos",
		}), nil
	}

	// 使用搜索服务统计
	searchParams := &service.HybridSearchParams{
		Scene:    params.Scene,
		City:     params.City,
		Province: params.Province,
		Limit:    1, // 只需要总数
	}
	if params.Tag != "" {
		searchParams.Tags = []string{params.Tag}
	}

	_, total, err := e.searchSvc.HybridSearch(ctx, searchParams)
	if err != nil {
		return "", err
	}

	filter := buildFilterDescription(params)
	return toJSON(map[string]interface{}{
		"count":  total,
		"filter": filter,
	}), nil
}

// executeGetTimeline 执行获取时间线
func (e *ToolExecutor) executeGetTimeline(ctx context.Context, arguments string) (string, error) {
	var params GetTimelineParams
	if err := json.Unmarshal([]byte(arguments), &params); err != nil {
		return "", fmt.Errorf("parse arguments: %w", err)
	}

	// 设置默认分组
	groupBy := service.GroupByMonth
	switch params.GroupBy {
	case "day":
		groupBy = service.GroupByDay
	case "week":
		groupBy = service.GroupByWeek
	case "month":
		groupBy = service.GroupByMonth
	case "year":
		groupBy = service.GroupByYear
	}

	// 解析日期
	var startTime, endTime *time.Time
	if params.StartDate != "" {
		if t, err := time.Parse("2006-01-02", params.StartDate); err == nil {
			startTime = &t
		}
	}
	if params.EndDate != "" {
		if t, err := time.Parse("2006-01-02", params.EndDate); err == nil {
			endTime = &t
		}
	}

	timeline, err := e.statsSvc.GetTimelineStats(ctx, groupBy, startTime, endTime)
	if err != nil {
		return "", err
	}

	return toJSON(map[string]interface{}{
		"group_by": params.GroupBy,
		"count":    len(timeline),
		"timeline": timeline,
	}), nil
}

// ==================== 辅助函数 ====================

// toJSON 转换为JSON字符串
func toJSON(v interface{}) string {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf(`{"error": "%s"}`, err.Error())
	}
	return string(data)
}

// buildFilterDescription 构建筛选条件描述
func buildFilterDescription(params CountPhotosParams) string {
	parts := []string{}
	if params.Scene != "" {
		parts = append(parts, "scene="+params.Scene)
	}
	if params.Tag != "" {
		parts = append(parts, "tag="+params.Tag)
	}
	if params.City != "" {
		parts = append(parts, "city="+params.City)
	}
	if params.Province != "" {
		parts = append(parts, "province="+params.Province)
	}
	if len(parts) == 0 {
		return "all photos"
	}
	result := ""
	for i, p := range parts {
		if i > 0 {
			result += ", "
		}
		result += p
	}
	return result
}
