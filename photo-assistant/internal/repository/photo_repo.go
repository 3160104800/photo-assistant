package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"photo-assistant/internal/model"
)

// PhotoRepository 照片数据访问层
type PhotoRepository struct {
	db *gorm.DB
}

// NewPhotoRepository 创建PhotoRepository实例
func NewPhotoRepository(db *gorm.DB) *PhotoRepository {
	return &PhotoRepository{db: db}
}

// ==================== CRUD 操作 ====================

// Create 创建照片记录
func (r *PhotoRepository) Create(ctx context.Context, photo *model.Photo) error {
	return r.db.WithContext(ctx).Create(photo).Error
}

// GetByID 根据ID获取照片
func (r *PhotoRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.Photo, error) {
	var photo model.Photo
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&photo).Error
	if err != nil {
		return nil, err
	}
	return &photo, nil
}

// Update 更新照片记录
func (r *PhotoRepository) Update(ctx context.Context, photo *model.Photo) error {
	return r.db.WithContext(ctx).Save(photo).Error
}

// Delete 删除照片记录
func (r *PhotoRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Photo{}).Error
}

// BatchCreate 批量创建照片记录
func (r *PhotoRepository) BatchCreate(ctx context.Context, photos []*model.Photo) error {
	return r.db.WithContext(ctx).CreateInBatches(photos, 100).Error
}

// BatchDelete 批量删除照片记录
func (r *PhotoRepository) BatchDelete(ctx context.Context, ids []uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id IN ?", ids).Delete(&model.Photo{}).Error
}

// ==================== 查询方法 ====================

// GetByFileHash 根据文件哈希查找照片（用于去重）
func (r *PhotoRepository) GetByFileHash(ctx context.Context, hash string) (*model.Photo, error) {
	var photo model.Photo
	err := r.db.WithContext(ctx).Where("file_hash = ?", hash).First(&photo).Error
	if err != nil {
		return nil, err
	}
	return &photo, nil
}

// ExistsByFileHash 检查文件哈希是否已存在
func (r *PhotoRepository) ExistsByFileHash(ctx context.Context, hash string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Photo{}).Where("file_hash = ?", hash).Count(&count).Error
	return count > 0, err
}

// Search 根据搜索参数查询照片
func (r *PhotoRepository) Search(ctx context.Context, params *model.PhotoSearchParams) ([]*model.Photo, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{})

	// 应用筛选条件
	query = r.applySearchFilters(query, params)

	// 获取总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 应用排序
	query = r.applyOrdering(query, params)

	// 应用分页
	if params.Limit > 0 {
		query = query.Offset(params.Offset).Limit(params.Limit)
	}

	// 执行查询
	var photos []*model.Photo
	if err := query.Find(&photos).Error; err != nil {
		return nil, 0, err
	}

	return photos, total, nil
}

// applySearchFilters 应用搜索筛选条件
func (r *PhotoRepository) applySearchFilters(query *gorm.DB, params *model.PhotoSearchParams) *gorm.DB {
	// 时间范围
	if params.StartTime != nil {
		query = query.Where("taken_at >= ?", params.StartTime)
	}
	if params.EndTime != nil {
		query = query.Where("taken_at <= ?", params.EndTime)
	}

	// 地点筛选
	if params.City != "" {
		query = query.Where("city = ?", params.City)
	}
	if params.Province != "" {
		query = query.Where("province = ?", params.Province)
	}
	if params.Country != "" {
		query = query.Where("country = ?", params.Country)
	}

	// 场景筛选
	if params.Scene != "" {
		query = query.Where("scene = ?", params.Scene)
	}

	// 标签筛选 (使用PostgreSQL数组操作符)
	if len(params.Tags) > 0 {
		// 使用 @> 操作符检查数组是否包含指定元素
		query = query.Where("tags @> ?::text[]", fmt.Sprintf("{%s}", joinStrings(params.Tags, ",")))
	}

	// 相机筛选
	if params.CameraMake != "" {
		query = query.Where("camera_make = ?", params.CameraMake)
	}
	if params.CameraModel != "" {
		query = query.Where("camera_model = ?", params.CameraModel)
	}

	// 状态筛选
	if params.Status != "" {
		query = query.Where("status = ?", params.Status)
	}

	return query
}

// applyOrdering 应用排序
func (r *PhotoRepository) applyOrdering(query *gorm.DB, params *model.PhotoSearchParams) *gorm.DB {
	orderBy := params.OrderBy
	if orderBy == "" {
		orderBy = "taken_at"
	}

	// 验证排序字段（防止SQL注入）
	allowedFields := map[string]bool{
		"taken_at":   true,
		"created_at": true,
		"file_size":  true,
		"file_name":  true,
	}
	if !allowedFields[orderBy] {
		orderBy = "taken_at"
	}

	if params.OrderDesc {
		query = query.Order(fmt.Sprintf("%s DESC NULLS LAST", orderBy))
	} else {
		query = query.Order(fmt.Sprintf("%s ASC NULLS LAST", orderBy))
	}

	return query
}

// ==================== 按条件查询 ====================

// GetByStatus 根据状态获取照片列表
func (r *PhotoRepository) GetByStatus(ctx context.Context, status string, limit int) ([]*model.Photo, error) {
	var photos []*model.Photo
	query := r.db.WithContext(ctx).Where("status = ?", status)
	if limit > 0 {
		query = query.Limit(limit)
	}
	err := query.Find(&photos).Error
	return photos, err
}

// GetByDateRange 按时间范围获取照片
func (r *PhotoRepository) GetByDateRange(ctx context.Context, params *model.PhotoSearchParams) ([]*model.Photo, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{})

	if params.StartTime != nil {
		query = query.Where("taken_at >= ?", params.StartTime)
	}
	if params.EndTime != nil {
		query = query.Where("taken_at <= ?", params.EndTime)
	}

	query = r.applyOrdering(query, params)

	if params.Limit > 0 {
		query = query.Offset(params.Offset).Limit(params.Limit)
	}

	var photos []*model.Photo
	err := query.Find(&photos).Error
	return photos, err
}

// GetByLocation 按地点获取照片
func (r *PhotoRepository) GetByLocation(ctx context.Context, city, province, country string) ([]*model.Photo, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{})

	if city != "" {
		query = query.Where("city = ?", city)
	}
	if province != "" {
		query = query.Where("province = ?", province)
	}
	if country != "" {
		query = query.Where("country = ?", country)
	}

	var photos []*model.Photo
	err := query.Order("taken_at DESC NULLS LAST").Find(&photos).Error
	return photos, err
}

// GetByScene 按场景获取照片
func (r *PhotoRepository) GetByScene(ctx context.Context, scene string) ([]*model.Photo, error) {
	var photos []*model.Photo
	err := r.db.WithContext(ctx).Where("scene = ?", scene).
		Order("taken_at DESC NULLS LAST").Find(&photos).Error
	return photos, err
}

// GetByTags 按标签获取照片
func (r *PhotoRepository) GetByTags(ctx context.Context, tags []string) ([]*model.Photo, error) {
	var photos []*model.Photo
	err := r.db.WithContext(ctx).Where("tags @> ?::text[]", fmt.Sprintf("{%s}", joinStrings(tags, ","))).
		Order("taken_at DESC NULLS LAST").Find(&photos).Error
	return photos, err
}

// joinStrings 连接字符串数组
func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for i := 1; i < len(strs); i++ {
		result += sep + strs[i]
	}
	return result
}

// GetByCamera 按相机获取照片
func (r *PhotoRepository) GetByCamera(ctx context.Context, cameraMake, cameraModel string) ([]*model.Photo, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{})

	if cameraMake != "" {
		query = query.Where("camera_make = ?", cameraMake)
	}
	if cameraModel != "" {
		query = query.Where("camera_model = ?", cameraModel)
	}

	var photos []*model.Photo
	err := query.Order("taken_at DESC NULLS LAST").Find(&photos).Error
	return photos, err
}

// ==================== 状态更新 ====================

// UpdateStatus 更新照片处理状态
func (r *PhotoRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status string, processError string) error {
	updates := map[string]interface{}{
		"status": status,
	}
	if processError != "" {
		updates["process_error"] = processError
	}
	return r.db.WithContext(ctx).Model(&model.Photo{}).Where("id = ?", id).Updates(updates).Error
}

// UpdateAIResults 更新AI分析结果
func (r *PhotoRepository) UpdateAIResults(ctx context.Context, id uuid.UUID, description string, objects model.JSONMap, scene string, tags []string, qualityScore float64) error {
	return r.db.WithContext(ctx).Model(&model.Photo{}).Where("id = ?", id).Updates(map[string]interface{}{
		"description":   description,
		"objects":       objects,
		"scene":         scene,
		"tags":          tags,
		"quality_score": qualityScore,
		"status":        model.PhotoStatusCompleted,
	}).Error
}

// UpdateVectorID 更新向量ID
func (r *PhotoRepository) UpdateVectorID(ctx context.Context, id uuid.UUID, vectorID string) error {
	return r.db.WithContext(ctx).Model(&model.Photo{}).Where("id = ?", id).Update("vector_id", vectorID).Error
}

// ==================== 统计方法 ====================

// Count 获取照片总数
func (r *PhotoRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Photo{}).Count(&count).Error
	return count, err
}

// CountByStatus 按状态统计照片数量
func (r *PhotoRepository) CountByStatus(ctx context.Context) (map[string]int64, error) {
	var results []struct {
		Status string
		Count  int64
	}
	err := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("status, count(*) as count").
		Group("status").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.Status] = r.Count
	}
	return counts, nil
}

// CountByScene 按场景统计照片数量
func (r *PhotoRepository) CountByScene(ctx context.Context) (map[string]int64, error) {
	var results []struct {
		Scene string
		Count int64
	}
	err := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("scene, count(*) as count").
		Where("scene IS NOT NULL AND scene != ''").
		Group("scene").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.Scene] = r.Count
	}
	return counts, nil
}

// CountByCity 按城市统计照片数量
func (r *PhotoRepository) CountByCity(ctx context.Context) (map[string]int64, error) {
	var results []struct {
		City  string
		Count int64
	}
	err := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("city, count(*) as count").
		Where("city IS NOT NULL AND city != ''").
		Group("city").
		Order("count DESC").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.City] = r.Count
	}
	return counts, nil
}

// CountByCameraMake 按相机品牌统计照片数量
func (r *PhotoRepository) CountByCameraMake(ctx context.Context) (map[string]int64, error) {
	var results []struct {
		CameraMake string
		Count      int64
	}
	err := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("camera_make, count(*) as count").
		Where("camera_make IS NOT NULL AND camera_make != ''").
		Group("camera_make").
		Order("count DESC").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.CameraMake] = r.Count
	}
	return counts, nil
}

// GetTotalSize 获取照片总大小
func (r *PhotoRepository) GetTotalSize(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("COALESCE(SUM(file_size), 0)").
		Scan(&total).Error
	return total, err
}

// GetStatistics 获取综合统计信息
func (r *PhotoRepository) GetStatistics(ctx context.Context) (*model.PhotoStatistics, error) {
	stats := &model.PhotoStatistics{}

	// 总数
	count, err := r.Count(ctx)
	if err != nil {
		return nil, err
	}
	stats.TotalCount = count

	// 总大小
	size, err := r.GetTotalSize(ctx)
	if err != nil {
		return nil, err
	}
	stats.TotalSize = size

	// 按状态统计
	byStatus, err := r.CountByStatus(ctx)
	if err != nil {
		return nil, err
	}
	stats.ByStatus = byStatus

	// 按场景统计
	byScene, err := r.CountByScene(ctx)
	if err != nil {
		return nil, err
	}
	stats.ByScene = byScene

	// 按城市统计
	byCity, err := r.CountByCity(ctx)
	if err != nil {
		return nil, err
	}
	stats.ByCity = byCity

	// 按相机品牌统计
	byCameraMake, err := r.CountByCameraMake(ctx)
	if err != nil {
		return nil, err
	}
	stats.ByCameraMake = byCameraMake

	return stats, nil
}

// ==================== 列表查询 ====================

// ListAll 获取所有照片（分页）
func (r *PhotoRepository) ListAll(ctx context.Context, offset, limit int) ([]*model.Photo, error) {
	var photos []*model.Photo
	query := r.db.WithContext(ctx).Order("taken_at DESC NULLS LAST")
	if limit > 0 {
		query = query.Offset(offset).Limit(limit)
	}
	err := query.Find(&photos).Error
	return photos, err
}

// ListByIDs 根据ID列表获取照片
func (r *PhotoRepository) ListByIDs(ctx context.Context, ids []uuid.UUID) ([]*model.Photo, error) {
	var photos []*model.Photo
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&photos).Error
	return photos, err
}

// GetDistinctCities 获取所有不同的城市
func (r *PhotoRepository) GetDistinctCities(ctx context.Context) ([]string, error) {
	var cities []string
	err := r.db.WithContext(ctx).Model(&model.Photo{}).
		Distinct("city").
		Where("city IS NOT NULL AND city != ''").
		Pluck("city", &cities).Error
	return cities, err
}

// GetDistinctScenes 获取所有不同的场景
func (r *PhotoRepository) GetDistinctScenes(ctx context.Context) ([]string, error) {
	var scenes []string
	err := r.db.WithContext(ctx).Model(&model.Photo{}).
		Distinct("scene").
		Where("scene IS NOT NULL AND scene != ''").
		Pluck("scene", &scenes).Error
	return scenes, err
}

// GetDistinctCameraMakes 获取所有不同的相机品牌
func (r *PhotoRepository) GetDistinctCameraMakes(ctx context.Context) ([]string, error) {
	var makes []string
	err := r.db.WithContext(ctx).Model(&model.Photo{}).
		Distinct("camera_make").
		Where("camera_make IS NOT NULL AND camera_make != ''").
		Pluck("camera_make", &makes).Error
	return makes, err
}

// ==================== 统计服务用方法 ====================

// TotalStorageSize 获取总存储大小(字节)
func (r *PhotoRepository) TotalStorageSize(ctx context.Context) (int64, error) {
	return r.GetTotalSize(ctx)
}

// GetTimeRange 获取照片时间范围
func (r *PhotoRepository) GetTimeRange(ctx context.Context) (*time.Time, *time.Time, error) {
	var result struct {
		Earliest *time.Time
		Latest   *time.Time
	}
	err := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("MIN(COALESCE(taken_at, created_at)) as earliest, MAX(COALESCE(taken_at, created_at)) as latest").
		Scan(&result).Error
	return result.Earliest, result.Latest, err
}

// TimelinePoint 时间线数据点
type TimelinePoint struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

// GetTimelineStats 获取时间线统计
func (r *PhotoRepository) GetTimelineStats(ctx context.Context, groupBy string, startTime, endTime *time.Time) ([]TimelinePoint, error) {
	// 根据分组方式选择日期格式
	var dateFormat string
	switch groupBy {
	case "day":
		dateFormat = "YYYY-MM-DD"
	case "week":
		dateFormat = "IYYY-IW" // ISO 周格式
	case "month":
		dateFormat = "YYYY-MM"
	case "year":
		dateFormat = "YYYY"
	default:
		dateFormat = "YYYY-MM-DD"
	}

	query := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select(fmt.Sprintf("TO_CHAR(COALESCE(taken_at, created_at), '%s') as date, COUNT(*) as count", dateFormat)).
		Group("date").
		Order("date ASC")

	if startTime != nil {
		query = query.Where("COALESCE(taken_at, created_at) >= ?", startTime)
	}
	if endTime != nil {
		query = query.Where("COALESCE(taken_at, created_at) <= ?", endTime)
	}

	var results []TimelinePoint
	err := query.Scan(&results).Error
	return results, err
}

// LocationStat 地点统计
type LocationStat struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// GetCityStats 获取城市统计
func (r *PhotoRepository) GetCityStats(ctx context.Context, limit int) ([]LocationStat, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("city as name, COUNT(*) as count").
		Where("city IS NOT NULL AND city != ''").
		Group("city").
		Order("count DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	var results []LocationStat
	err := query.Scan(&results).Error
	return results, err
}

// GetProvinceStats 获取省份统计
func (r *PhotoRepository) GetProvinceStats(ctx context.Context, limit int) ([]LocationStat, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("province as name, COUNT(*) as count").
		Where("province IS NOT NULL AND province != ''").
		Group("province").
		Order("count DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	var results []LocationStat
	err := query.Scan(&results).Error
	return results, err
}

// GetCountryStats 获取国家统计
func (r *PhotoRepository) GetCountryStats(ctx context.Context, limit int) ([]LocationStat, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("country as name, COUNT(*) as count").
		Where("country IS NOT NULL AND country != ''").
		Group("country").
		Order("count DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	var results []LocationStat
	err := query.Scan(&results).Error
	return results, err
}

// CameraStat 相机统计
type CameraStat struct {
	Make  string `json:"make"`
	Model string `json:"model"`
	Count int64  `json:"count"`
}

// GetCameraMakeStats 获取相机品牌统计
func (r *PhotoRepository) GetCameraMakeStats(ctx context.Context, limit int) ([]CameraStat, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("camera_make as make, '' as model, COUNT(*) as count").
		Where("camera_make IS NOT NULL AND camera_make != ''").
		Group("camera_make").
		Order("count DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	var results []CameraStat
	err := query.Scan(&results).Error
	return results, err
}

// GetCameraModelStats 获取相机型号统计
func (r *PhotoRepository) GetCameraModelStats(ctx context.Context, limit int) ([]CameraStat, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("camera_make as make, camera_model as model, COUNT(*) as count").
		Where("camera_model IS NOT NULL AND camera_model != ''").
		Group("camera_make, camera_model").
		Order("count DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	var results []CameraStat
	err := query.Scan(&results).Error
	return results, err
}

// SceneStat 场景统计
type SceneStat struct {
	Scene string `json:"scene"`
	Count int64  `json:"count"`
}

// GetSceneStats 获取场景统计
func (r *PhotoRepository) GetSceneStats(ctx context.Context, limit int) ([]SceneStat, error) {
	query := r.db.WithContext(ctx).Model(&model.Photo{}).
		Select("scene, COUNT(*) as count").
		Where("scene IS NOT NULL AND scene != ''").
		Group("scene").
		Order("count DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	var results []SceneStat
	err := query.Scan(&results).Error
	return results, err
}

// TagStat 标签统计
type TagStat struct {
	Tag   string `json:"tag"`
	Count int64  `json:"count"`
}

// GetTagStats 获取标签统计
func (r *PhotoRepository) GetTagStats(ctx context.Context, limit int) ([]TagStat, error) {
	// 使用 unnest 展开数组并统计
	query := r.db.WithContext(ctx).Table("photos").
		Select("unnest(tags) as tag, COUNT(*) as count").
		Where("tags IS NOT NULL AND array_length(tags, 1) > 0").
		Group("tag").
		Order("count DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	var results []TagStat
	err := query.Scan(&results).Error
	return results, err
}
