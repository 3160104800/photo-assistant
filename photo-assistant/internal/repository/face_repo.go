package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"photo-assistant/internal/model"
)

// FaceRepository 人脸数据访问层
type FaceRepository struct {
	db *gorm.DB
}

// NewFaceRepository 创建FaceRepository实例
func NewFaceRepository(db *gorm.DB) *FaceRepository {
	return &FaceRepository{db: db}
}

// ==================== CRUD 操作 ====================

// Create 创建人脸记录
func (r *FaceRepository) Create(ctx context.Context, face *model.Face) error {
	return r.db.WithContext(ctx).Create(face).Error
}

// GetByID 根据ID获取人脸
func (r *FaceRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.Face, error) {
	var face model.Face
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&face).Error
	if err != nil {
		return nil, err
	}
	return &face, nil
}

// GetByIDWithRelations 根据ID获取人脸（包含关联）
func (r *FaceRepository) GetByIDWithRelations(ctx context.Context, id uuid.UUID) (*model.Face, error) {
	var face model.Face
	err := r.db.WithContext(ctx).
		Preload("Photo").
		Preload("Person").
		Where("id = ?", id).First(&face).Error
	if err != nil {
		return nil, err
	}
	return &face, nil
}

// Update 更新人脸记录
func (r *FaceRepository) Update(ctx context.Context, face *model.Face) error {
	return r.db.WithContext(ctx).Save(face).Error
}

// Delete 删除人脸记录
func (r *FaceRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Face{}).Error
}

// BatchCreate 批量创建人脸记录
func (r *FaceRepository) BatchCreate(ctx context.Context, faces []*model.Face) error {
	return r.db.WithContext(ctx).CreateInBatches(faces, 100).Error
}

// BatchDelete 批量删除人脸记录
func (r *FaceRepository) BatchDelete(ctx context.Context, ids []uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id IN ?", ids).Delete(&model.Face{}).Error
}

// ==================== 按条件查询 ====================

// GetByPhotoID 根据照片ID获取所有人脸
func (r *FaceRepository) GetByPhotoID(ctx context.Context, photoID uuid.UUID) ([]*model.Face, error) {
	var faces []*model.Face
	err := r.db.WithContext(ctx).
		Where("photo_id = ?", photoID).
		Order("confidence DESC").
		Find(&faces).Error
	return faces, err
}

// GetByPhotoIDWithPerson 根据照片ID获取人脸（包含人物信息）
func (r *FaceRepository) GetByPhotoIDWithPerson(ctx context.Context, photoID uuid.UUID) ([]*model.Face, error) {
	var faces []*model.Face
	err := r.db.WithContext(ctx).
		Preload("Person").
		Where("photo_id = ?", photoID).
		Order("confidence DESC").
		Find(&faces).Error
	return faces, err
}

// GetByPersonID 根据人物ID获取所有人脸
func (r *FaceRepository) GetByPersonID(ctx context.Context, personID uuid.UUID) ([]*model.Face, error) {
	var faces []*model.Face
	err := r.db.WithContext(ctx).
		Where("person_id = ?", personID).
		Order("created_at DESC").
		Find(&faces).Error
	return faces, err
}

// GetByPersonIDWithPhoto 根据人物ID获取人脸（包含照片信息）
func (r *FaceRepository) GetByPersonIDWithPhoto(ctx context.Context, personID uuid.UUID, offset, limit int) ([]*model.Face, error) {
	var faces []*model.Face
	query := r.db.WithContext(ctx).
		Preload("Photo").
		Where("person_id = ?", personID).
		Order("created_at DESC")

	if limit > 0 {
		query = query.Offset(offset).Limit(limit)
	}

	err := query.Find(&faces).Error
	return faces, err
}

// GetUnidentified 获取未识别的人脸（person_id为空）
func (r *FaceRepository) GetUnidentified(ctx context.Context, limit int) ([]*model.Face, error) {
	var faces []*model.Face
	query := r.db.WithContext(ctx).
		Where("person_id IS NULL").
		Order("created_at DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	err := query.Find(&faces).Error
	return faces, err
}

// Search 根据搜索参数查询人脸
func (r *FaceRepository) Search(ctx context.Context, params *model.FaceSearchParams) ([]*model.Face, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Face{})

	// 应用筛选条件
	if params.PhotoID != nil {
		query = query.Where("photo_id = ?", params.PhotoID)
	}
	if params.PersonID != nil {
		query = query.Where("person_id = ?", params.PersonID)
	}
	if params.Gender != "" {
		query = query.Where("gender = ?", params.Gender)
	}
	if params.MinAge > 0 {
		query = query.Where("age_estimate >= ?", params.MinAge)
	}
	if params.MaxAge > 0 {
		query = query.Where("age_estimate <= ?", params.MaxAge)
	}
	if params.Emotion != "" {
		query = query.Where("emotion = ?", params.Emotion)
	}

	// 获取总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 应用分页
	if params.Limit > 0 {
		query = query.Offset(params.Offset).Limit(params.Limit)
	}

	// 执行查询
	var faces []*model.Face
	if err := query.Order("created_at DESC").Find(&faces).Error; err != nil {
		return nil, 0, err
	}

	return faces, total, nil
}

// ==================== 人物关联操作 ====================

// AssignPerson 为人脸分配人物
func (r *FaceRepository) AssignPerson(ctx context.Context, faceID, personID uuid.UUID) error {
	return r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("id = ?", faceID).
		Update("person_id", personID).Error
}

// BatchAssignPerson 批量为人脸分配人物
func (r *FaceRepository) BatchAssignPerson(ctx context.Context, faceIDs []uuid.UUID, personID uuid.UUID) error {
	return r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("id IN ?", faceIDs).
		Update("person_id", personID).Error
}

// UnassignPerson 移除人脸的人物关联
func (r *FaceRepository) UnassignPerson(ctx context.Context, faceID uuid.UUID) error {
	return r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("id = ?", faceID).
		Update("person_id", nil).Error
}

// MergePersonFaces 合并人物的人脸（将fromPersonID的所有人脸转移到toPersonID）
func (r *FaceRepository) MergePersonFaces(ctx context.Context, fromPersonID, toPersonID uuid.UUID) error {
	return r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("person_id = ?", fromPersonID).
		Update("person_id", toPersonID).Error
}

// ==================== 向量相关 ====================

// UpdateEmbedding 更新人脸特征向量
func (r *FaceRepository) UpdateEmbedding(ctx context.Context, id uuid.UUID, embedding []byte) error {
	return r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("id = ?", id).
		Update("embedding", embedding).Error
}

// UpdateVectorID 更新向量ID
func (r *FaceRepository) UpdateVectorID(ctx context.Context, id uuid.UUID, vectorID string) error {
	return r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("id = ?", id).
		Update("vector_id", vectorID).Error
}

// GetWithEmbedding 获取有特征向量的人脸
func (r *FaceRepository) GetWithEmbedding(ctx context.Context, limit int) ([]*model.Face, error) {
	var faces []*model.Face
	query := r.db.WithContext(ctx).
		Where("embedding IS NOT NULL").
		Order("created_at DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	err := query.Find(&faces).Error
	return faces, err
}

// ==================== 统计方法 ====================

// Count 获取人脸总数
func (r *FaceRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Face{}).Count(&count).Error
	return count, err
}

// CountByPhotoID 获取照片的人脸数量
func (r *FaceRepository) CountByPhotoID(ctx context.Context, photoID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("photo_id = ?", photoID).
		Count(&count).Error
	return count, err
}

// CountByPersonID 获取人物的人脸数量
func (r *FaceRepository) CountByPersonID(ctx context.Context, personID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("person_id = ?", personID).
		Count(&count).Error
	return count, err
}

// CountUnidentified 获取未识别人脸数量
func (r *FaceRepository) CountUnidentified(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("person_id IS NULL").
		Count(&count).Error
	return count, err
}

// CountByGender 按性别统计人脸数量
func (r *FaceRepository) CountByGender(ctx context.Context) (map[string]int64, error) {
	var results []struct {
		Gender string
		Count  int64
	}
	err := r.db.WithContext(ctx).Model(&model.Face{}).
		Select("gender, count(*) as count").
		Where("gender IS NOT NULL AND gender != ''").
		Group("gender").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.Gender] = r.Count
	}
	return counts, nil
}

// CountByEmotion 按表情统计人脸数量
func (r *FaceRepository) CountByEmotion(ctx context.Context) (map[string]int64, error) {
	var results []struct {
		Emotion string
		Count   int64
	}
	err := r.db.WithContext(ctx).Model(&model.Face{}).
		Select("emotion, count(*) as count").
		Where("emotion IS NOT NULL AND emotion != ''").
		Group("emotion").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.Emotion] = r.Count
	}
	return counts, nil
}

// GetPersonFaceCounts 获取每个人物的人脸数量统计
func (r *FaceRepository) GetPersonFaceCounts(ctx context.Context) ([]*model.PersonFaceCount, error) {
	var results []*model.PersonFaceCount
	err := r.db.WithContext(ctx).
		Table("faces").
		Select("faces.person_id, persons.name as person_name, count(*) as face_count").
		Joins("LEFT JOIN persons ON faces.person_id = persons.id").
		Where("faces.person_id IS NOT NULL").
		Group("faces.person_id, persons.name").
		Order("face_count DESC").
		Scan(&results).Error
	return results, err
}

// ==================== 删除相关 ====================

// DeleteByPhotoID 删除照片的所有人脸
func (r *FaceRepository) DeleteByPhotoID(ctx context.Context, photoID uuid.UUID) error {
	return r.db.WithContext(ctx).
		Where("photo_id = ?", photoID).
		Delete(&model.Face{}).Error
}

// DeleteByPersonID 删除人物的所有人脸关联（仅清除person_id，不删除人脸记录）
func (r *FaceRepository) DeleteByPersonID(ctx context.Context, personID uuid.UUID) error {
	return r.db.WithContext(ctx).
		Model(&model.Face{}).
		Where("person_id = ?", personID).
		Update("person_id", nil).Error
}

// ==================== 照片人脸聚合 ====================

// GetPhotosWithFaceCount 获取有人脸的照片及人脸数量
func (r *FaceRepository) GetPhotosWithFaceCount(ctx context.Context, limit int) ([]struct {
	PhotoID   uuid.UUID
	FaceCount int64
}, error) {
	var results []struct {
		PhotoID   uuid.UUID
		FaceCount int64
	}
	query := r.db.WithContext(ctx).
		Table("faces").
		Select("photo_id, count(*) as face_count").
		Group("photo_id").
		Order("face_count DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	err := query.Scan(&results).Error
	return results, err
}

// GetPhotoIDsByPersonID 获取包含某人物的所有照片ID
func (r *FaceRepository) GetPhotoIDsByPersonID(ctx context.Context, personID uuid.UUID) ([]uuid.UUID, error) {
	var photoIDs []uuid.UUID
	err := r.db.WithContext(ctx).
		Model(&model.Face{}).
		Distinct("photo_id").
		Where("person_id = ?", personID).
		Pluck("photo_id", &photoIDs).Error
	return photoIDs, err
}
