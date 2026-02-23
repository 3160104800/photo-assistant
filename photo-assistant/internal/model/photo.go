package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Photo 照片模型
type Photo struct {
	ID       uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	FilePath string    `gorm:"type:text;not null" json:"file_path"`
	FileName string    `gorm:"type:varchar(255);not null" json:"file_name"`
	FileSize int64     `gorm:"type:bigint" json:"file_size"`
	FileHash string    `gorm:"type:varchar(64);index" json:"file_hash"`
	MimeType string    `gorm:"type:varchar(50)" json:"mime_type"`
	Width    int       `gorm:"type:int" json:"width"`
	Height   int       `gorm:"type:int" json:"height"`

	// EXIF元数据
	TakenAt      *time.Time `gorm:"type:timestamptz;index" json:"taken_at"`
	CameraMake   string     `gorm:"type:varchar(100)" json:"camera_make"`
	CameraModel  string     `gorm:"type:varchar(100)" json:"camera_model"`
	LensModel    string     `gorm:"type:varchar(100)" json:"lens_model"`
	FocalLength  float64    `gorm:"type:decimal(10,2)" json:"focal_length"`
	Aperture     float64    `gorm:"type:decimal(5,2)" json:"aperture"`
	ShutterSpeed string     `gorm:"type:varchar(20)" json:"shutter_speed"`
	ISO          int        `gorm:"type:int" json:"iso"`

	// 地理位置
	Latitude     float64 `gorm:"type:decimal(10,8)" json:"latitude"`
	Longitude    float64 `gorm:"type:decimal(11,8)" json:"longitude"`
	Altitude     float64 `gorm:"type:decimal(10,2)" json:"altitude"`
	LocationName string  `gorm:"type:varchar(255)" json:"location_name"`
	City         string  `gorm:"type:varchar(100);index:idx_photos_location" json:"city"`
	Province     string  `gorm:"type:varchar(100);index:idx_photos_location" json:"province"`
	Country      string  `gorm:"type:varchar(100);index:idx_photos_location" json:"country"`

	// AI分析结果
	Description  string         `gorm:"type:text" json:"description"`
	Objects      JSONMap        `gorm:"type:jsonb" json:"objects"`
	Scene        string         `gorm:"type:varchar(100);index" json:"scene"`
	Tags         pq.StringArray `gorm:"type:text[]" json:"tags"`
	QualityScore float64        `gorm:"type:decimal(3,2)" json:"quality_score"`
	OCRText      string         `gorm:"type:text" json:"ocr_text"`

	// 缩略图
	ThumbnailPath string `gorm:"type:text" json:"thumbnail_path"`

	// 向量ID (Milvus)
	VectorID string `gorm:"type:varchar(100)" json:"vector_id"`

	// 状态
	Status       string `gorm:"type:varchar(20);default:'pending';index" json:"status"`
	ProcessError string `gorm:"type:text" json:"process_error"`

	// 时间戳
	CreatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"created_at"`
	UpdatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"updated_at"`
}

// TableName 指定表名
func (Photo) TableName() string {
	return "photos"
}

// PhotoStatus 照片处理状态
type PhotoStatus string

const (
	PhotoStatusPending    PhotoStatus = "pending"
	PhotoStatusProcessing PhotoStatus = "processing"
	PhotoStatusCompleted  PhotoStatus = "completed"
	PhotoStatusFailed     PhotoStatus = "failed"
)

// JSONMap 用于JSONB字段
type JSONMap map[string]interface{}

// Value 实现driver.Valuer接口
func (j JSONMap) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

// Scan 实现sql.Scanner接口
func (j *JSONMap) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(bytes, j)
}

// PhotoSearchParams 照片搜索参数
type PhotoSearchParams struct {
	// 时间范围
	StartTime *time.Time
	EndTime   *time.Time

	// 地点筛选
	City     string
	Province string
	Country  string

	// 场景/标签
	Scene string
	Tags  []string

	// 相机筛选
	CameraMake  string
	CameraModel string

	// 状态筛选
	Status string

	// 分页
	Offset int
	Limit  int

	// 排序
	OrderBy   string // taken_at, created_at
	OrderDesc bool
}

// PhotoStatistics 照片统计
type PhotoStatistics struct {
	TotalCount    int64            `json:"total_count"`
	TotalSize     int64            `json:"total_size"`
	ByStatus      map[string]int64 `json:"by_status"`
	ByScene       map[string]int64 `json:"by_scene"`
	ByCity        map[string]int64 `json:"by_city"`
	ByCameraMake  map[string]int64 `json:"by_camera_make"`
	ByCameraModel map[string]int64 `json:"by_camera_model"`
}
