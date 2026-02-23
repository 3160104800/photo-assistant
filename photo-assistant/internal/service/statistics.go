package service

import (
	"context"
	"time"

	"photo-assistant/internal/repository"
)

// StatisticsService 统计分析服务
type StatisticsService struct {
	photoRepo  *repository.PhotoRepository
	faceRepo   *repository.FaceRepository
	personRepo *repository.PersonRepository
}

// NewStatisticsService 创建统计服务
func NewStatisticsService(
	photoRepo *repository.PhotoRepository,
	faceRepo *repository.FaceRepository,
	personRepo *repository.PersonRepository,
) *StatisticsService {
	return &StatisticsService{
		photoRepo:  photoRepo,
		faceRepo:   faceRepo,
		personRepo: personRepo,
	}
}

// ========== 概览统计 ==========

// Overview 概览统计结果
type Overview struct {
	TotalPhotos     int64     `json:"total_photos"`      // 照片总数
	TotalFaces      int64     `json:"total_faces"`       // 人脸总数
	TotalPersons    int64     `json:"total_persons"`     // 人物总数
	TotalStorage    int64     `json:"total_storage"`     // 总存储大小(字节)
	EarliestPhoto   *time.Time `json:"earliest_photo"`   // 最早照片时间
	LatestPhoto     *time.Time `json:"latest_photo"`     // 最新照片时间
	ProcessedCount  int64     `json:"processed_count"`   // 已处理数量
	PendingCount    int64     `json:"pending_count"`     // 待处理数量
	FailedCount     int64     `json:"failed_count"`      // 处理失败数量
}

// GetOverview 获取概览统计
func (s *StatisticsService) GetOverview(ctx context.Context) (*Overview, error) {
	overview := &Overview{}

	// 照片统计
	totalPhotos, err := s.photoRepo.Count(ctx)
	if err != nil {
		return nil, err
	}
	overview.TotalPhotos = totalPhotos

	// 人脸统计
	totalFaces, err := s.faceRepo.Count(ctx)
	if err != nil {
		return nil, err
	}
	overview.TotalFaces = totalFaces

	// 人物统计
	totalPersons, err := s.personRepo.Count(ctx)
	if err != nil {
		return nil, err
	}
	overview.TotalPersons = totalPersons

	// 存储大小
	totalStorage, err := s.photoRepo.TotalStorageSize(ctx)
	if err != nil {
		return nil, err
	}
	overview.TotalStorage = totalStorage

	// 时间范围
	earliest, latest, err := s.photoRepo.GetTimeRange(ctx)
	if err != nil {
		return nil, err
	}
	overview.EarliestPhoto = earliest
	overview.LatestPhoto = latest

	// 处理状态统计
	statusStats, err := s.photoRepo.CountByStatus(ctx)
	if err != nil {
		return nil, err
	}
	overview.ProcessedCount = statusStats["completed"]
	overview.PendingCount = statusStats["pending"] + statusStats["processing"]
	overview.FailedCount = statusStats["failed"]

	return overview, nil
}

// ========== 时间线统计 ==========

// TimelineGroupBy 时间线分组方式
type TimelineGroupBy string

const (
	GroupByDay   TimelineGroupBy = "day"
	GroupByWeek  TimelineGroupBy = "week"
	GroupByMonth TimelineGroupBy = "month"
	GroupByYear  TimelineGroupBy = "year"
)

// GetTimelineStats 获取时间线统计
func (s *StatisticsService) GetTimelineStats(ctx context.Context, groupBy TimelineGroupBy, startTime, endTime *time.Time) ([]repository.TimelinePoint, error) {
	return s.photoRepo.GetTimelineStats(ctx, string(groupBy), startTime, endTime)
}

// ========== 地点统计 ==========

// GetCityStats 获取城市统计
func (s *StatisticsService) GetCityStats(ctx context.Context, limit int) ([]repository.LocationStat, error) {
	return s.photoRepo.GetCityStats(ctx, limit)
}

// GetProvinceStats 获取省份统计
func (s *StatisticsService) GetProvinceStats(ctx context.Context, limit int) ([]repository.LocationStat, error) {
	return s.photoRepo.GetProvinceStats(ctx, limit)
}

// GetCountryStats 获取国家统计
func (s *StatisticsService) GetCountryStats(ctx context.Context, limit int) ([]repository.LocationStat, error) {
	return s.photoRepo.GetCountryStats(ctx, limit)
}

// ========== 人物统计 ==========

// GetPersonStats 获取人物统计
func (s *StatisticsService) GetPersonStats(ctx context.Context, limit int) ([]repository.PersonStat, error) {
	return s.personRepo.GetPersonStats(ctx, limit)
}

// ========== 相机统计 ==========

// GetCameraMakeStats 获取相机品牌统计
func (s *StatisticsService) GetCameraMakeStats(ctx context.Context, limit int) ([]repository.CameraStat, error) {
	return s.photoRepo.GetCameraMakeStats(ctx, limit)
}

// GetCameraModelStats 获取相机型号统计
func (s *StatisticsService) GetCameraModelStats(ctx context.Context, limit int) ([]repository.CameraStat, error) {
	return s.photoRepo.GetCameraModelStats(ctx, limit)
}

// ========== 场景统计 ==========

// GetSceneStats 获取场景统计
func (s *StatisticsService) GetSceneStats(ctx context.Context, limit int) ([]repository.SceneStat, error) {
	return s.photoRepo.GetSceneStats(ctx, limit)
}

// ========== 标签统计 ==========

// GetTagStats 获取标签统计
func (s *StatisticsService) GetTagStats(ctx context.Context, limit int) ([]repository.TagStat, error) {
	return s.photoRepo.GetTagStats(ctx, limit)
}
