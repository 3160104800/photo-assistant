package model

import (
	"time"

	"github.com/google/uuid"
)

// Face 人脸模型
type Face struct {
	ID       uuid.UUID  `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	PhotoID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"photo_id"`
	PersonID *uuid.UUID `gorm:"type:uuid;index" json:"person_id"`

	// 人脸位置 (bounding box)
	BBoxX      int `gorm:"column:bbox_x;type:int;not null" json:"bbox_x"`
	BBoxY      int `gorm:"column:bbox_y;type:int;not null" json:"bbox_y"`
	BBoxWidth  int `gorm:"column:bbox_width;type:int;not null" json:"bbox_width"`
	BBoxHeight int `gorm:"column:bbox_height;type:int;not null" json:"bbox_height"`

	// 人脸特征
	Embedding  []byte  `gorm:"type:bytea" json:"-"`
	Confidence float64 `gorm:"type:decimal(5,4)" json:"confidence"`

	// 人脸属性
	AgeEstimate int    `gorm:"type:int" json:"age_estimate"`
	Gender      string `gorm:"type:varchar(10)" json:"gender"`
	Emotion     string `gorm:"type:varchar(20)" json:"emotion"`

	// 向量ID (Milvus)
	VectorID string `gorm:"type:varchar(100)" json:"vector_id"`

	// 时间戳
	CreatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"created_at"`

	// 关联
	Photo  *Photo  `gorm:"foreignKey:PhotoID" json:"photo,omitempty"`
	Person *Person `gorm:"foreignKey:PersonID" json:"person,omitempty"`
}

// TableName 指定表名
func (Face) TableName() string {
	return "faces"
}

// BoundingBox 人脸边界框
type BoundingBox struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// GetBoundingBox 获取边界框
func (f *Face) GetBoundingBox() BoundingBox {
	return BoundingBox{
		X:      f.BBoxX,
		Y:      f.BBoxY,
		Width:  f.BBoxWidth,
		Height: f.BBoxHeight,
	}
}

// SetBoundingBox 设置边界框
func (f *Face) SetBoundingBox(bbox BoundingBox) {
	f.BBoxX = bbox.X
	f.BBoxY = bbox.Y
	f.BBoxWidth = bbox.Width
	f.BBoxHeight = bbox.Height
}

// Person 人物模型
type Person struct {
	ID        uuid.UUID `gorm:"type:uuid;primary_key;default:uuid_generate_v4()" json:"id"`
	Name      string    `gorm:"type:varchar(100);not null;index" json:"name"`
	AvatarURL string    `gorm:"type:text" json:"avatar_url"`
	Relation  string    `gorm:"type:varchar(50)" json:"relation"`
	Notes     string    `gorm:"type:text" json:"notes"`

	CreatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"created_at"`
	UpdatedAt time.Time `gorm:"type:timestamptz;default:now()" json:"updated_at"`

	// 关联的人脸
	Faces []Face `gorm:"foreignKey:PersonID" json:"faces,omitempty"`
}

// TableName 指定表名
func (Person) TableName() string {
	return "persons"
}

// FaceSearchParams 人脸搜索参数
type FaceSearchParams struct {
	PhotoID  *uuid.UUID
	PersonID *uuid.UUID
	Gender   string
	MinAge   int
	MaxAge   int
	Emotion  string

	// 分页
	Offset int
	Limit  int
}

// FaceWithPhoto 带照片信息的人脸
type FaceWithPhoto struct {
	Face
	PhotoFilePath     string `json:"photo_file_path"`
	PhotoThumbnailURL string `json:"photo_thumbnail_url"`
}

// PersonFaceCount 人物人脸统计
type PersonFaceCount struct {
	PersonID   uuid.UUID `json:"person_id"`
	PersonName string    `json:"person_name"`
	FaceCount  int64     `json:"face_count"`
}
