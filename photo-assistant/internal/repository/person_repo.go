package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"photo-assistant/internal/model"
)

// PersonRepository 人物数据访问层
type PersonRepository struct {
	db *gorm.DB
}

// NewPersonRepository 创建PersonRepository实例
func NewPersonRepository(db *gorm.DB) *PersonRepository {
	return &PersonRepository{db: db}
}

// ==================== CRUD 操作 ====================

// Create 创建人物记录
func (r *PersonRepository) Create(ctx context.Context, person *model.Person) error {
	return r.db.WithContext(ctx).Create(person).Error
}

// GetByID 根据ID获取人物
func (r *PersonRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.Person, error) {
	var person model.Person
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&person).Error
	if err != nil {
		return nil, err
	}
	return &person, nil
}

// GetByIDWithFaces 根据ID获取人物（包含人脸列表）
func (r *PersonRepository) GetByIDWithFaces(ctx context.Context, id uuid.UUID) (*model.Person, error) {
	var person model.Person
	err := r.db.WithContext(ctx).
		Preload("Faces").
		Where("id = ?", id).First(&person).Error
	if err != nil {
		return nil, err
	}
	return &person, nil
}

// Update 更新人物记录
func (r *PersonRepository) Update(ctx context.Context, person *model.Person) error {
	return r.db.WithContext(ctx).Save(person).Error
}

// Delete 删除人物记录
func (r *PersonRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Person{}).Error
}

// ==================== 查询方法 ====================

// GetByName 根据名称查找人物
func (r *PersonRepository) GetByName(ctx context.Context, name string) (*model.Person, error) {
	var person model.Person
	err := r.db.WithContext(ctx).Where("name = ?", name).First(&person).Error
	if err != nil {
		return nil, err
	}
	return &person, nil
}

// SearchByName 根据名称模糊搜索人物
func (r *PersonRepository) SearchByName(ctx context.Context, keyword string) ([]*model.Person, error) {
	var persons []*model.Person
	err := r.db.WithContext(ctx).
		Where("name ILIKE ?", "%"+keyword+"%").
		Order("name ASC").
		Find(&persons).Error
	return persons, err
}

// GetByRelation 根据关系获取人物列表
func (r *PersonRepository) GetByRelation(ctx context.Context, relation string) ([]*model.Person, error) {
	var persons []*model.Person
	err := r.db.WithContext(ctx).
		Where("relation = ?", relation).
		Order("name ASC").
		Find(&persons).Error
	return persons, err
}

// ListAll 获取所有人物（分页）
func (r *PersonRepository) ListAll(ctx context.Context, offset, limit int) ([]*model.Person, error) {
	var persons []*model.Person
	query := r.db.WithContext(ctx).Order("name ASC")
	if limit > 0 {
		query = query.Offset(offset).Limit(limit)
	}
	err := query.Find(&persons).Error
	return persons, err
}

// ListByIDs 根据ID列表获取人物
func (r *PersonRepository) ListByIDs(ctx context.Context, ids []uuid.UUID) ([]*model.Person, error) {
	var persons []*model.Person
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&persons).Error
	return persons, err
}

// ==================== 更新方法 ====================

// UpdateName 更新人物名称
func (r *PersonRepository) UpdateName(ctx context.Context, id uuid.UUID, name string) error {
	return r.db.WithContext(ctx).
		Model(&model.Person{}).
		Where("id = ?", id).
		Update("name", name).Error
}

// UpdateAvatar 更新人物头像
func (r *PersonRepository) UpdateAvatar(ctx context.Context, id uuid.UUID, avatarURL string) error {
	return r.db.WithContext(ctx).
		Model(&model.Person{}).
		Where("id = ?", id).
		Update("avatar_url", avatarURL).Error
}

// UpdateRelation 更新人物关系
func (r *PersonRepository) UpdateRelation(ctx context.Context, id uuid.UUID, relation string) error {
	return r.db.WithContext(ctx).
		Model(&model.Person{}).
		Where("id = ?", id).
		Update("relation", relation).Error
}

// UpdateNotes 更新人物备注
func (r *PersonRepository) UpdateNotes(ctx context.Context, id uuid.UUID, notes string) error {
	return r.db.WithContext(ctx).
		Model(&model.Person{}).
		Where("id = ?", id).
		Update("notes", notes).Error
}

// ==================== 统计方法 ====================

// Count 获取人物总数
func (r *PersonRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Person{}).Count(&count).Error
	return count, err
}

// CountByRelation 按关系统计人物数量
func (r *PersonRepository) CountByRelation(ctx context.Context) (map[string]int64, error) {
	var results []struct {
		Relation string
		Count    int64
	}
	err := r.db.WithContext(ctx).Model(&model.Person{}).
		Select("relation, count(*) as count").
		Where("relation IS NOT NULL AND relation != ''").
		Group("relation").
		Scan(&results).Error
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.Relation] = r.Count
	}
	return counts, nil
}

// GetDistinctRelations 获取所有不同的关系类型
func (r *PersonRepository) GetDistinctRelations(ctx context.Context) ([]string, error) {
	var relations []string
	err := r.db.WithContext(ctx).Model(&model.Person{}).
		Distinct("relation").
		Where("relation IS NOT NULL AND relation != ''").
		Pluck("relation", &relations).Error
	return relations, err
}

// ==================== 人脸关联统计 ====================

// GetWithFaceCount 获取人物及其人脸数量
func (r *PersonRepository) GetWithFaceCount(ctx context.Context) ([]*model.PersonFaceCount, error) {
	var results []*model.PersonFaceCount
	err := r.db.WithContext(ctx).
		Table("persons").
		Select("persons.id as person_id, persons.name as person_name, count(faces.id) as face_count").
		Joins("LEFT JOIN faces ON persons.id = faces.person_id").
		Group("persons.id, persons.name").
		Order("face_count DESC").
		Scan(&results).Error
	return results, err
}

// GetPersonsWithPhotoCount 获取人物及其照片数量（去重）
func (r *PersonRepository) GetPersonsWithPhotoCount(ctx context.Context) ([]struct {
	PersonID   uuid.UUID
	PersonName string
	PhotoCount int64
}, error) {
	var results []struct {
		PersonID   uuid.UUID
		PersonName string
		PhotoCount int64
	}
	err := r.db.WithContext(ctx).
		Table("persons").
		Select("persons.id as person_id, persons.name as person_name, count(DISTINCT faces.photo_id) as photo_count").
		Joins("LEFT JOIN faces ON persons.id = faces.person_id").
		Group("persons.id, persons.name").
		Order("photo_count DESC").
		Scan(&results).Error
	return results, err
}

// ==================== 合并人物 ====================

// Merge 合并两个人物（将fromID的所有人脸转移到toID，然后删除fromID）
func (r *PersonRepository) Merge(ctx context.Context, fromID, toID uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 将fromID的所有人脸转移到toID
		if err := tx.Model(&model.Face{}).
			Where("person_id = ?", fromID).
			Update("person_id", toID).Error; err != nil {
			return err
		}

		// 2. 删除fromID人物
		if err := tx.Where("id = ?", fromID).Delete(&model.Person{}).Error; err != nil {
			return err
		}

		return nil
	})
}

// ==================== 检查方法 ====================

// ExistsByName 检查名称是否已存在
func (r *PersonRepository) ExistsByName(ctx context.Context, name string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Person{}).Where("name = ?", name).Count(&count).Error
	return count > 0, err
}

// HasFaces 检查人物是否有关联的人脸
func (r *PersonRepository) HasFaces(ctx context.Context, id uuid.UUID) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Face{}).Where("person_id = ?", id).Count(&count).Error
	return count > 0, err
}

// ==================== 统计服务用方法 ====================

// PersonStat 人物统计
type PersonStat struct {
	PersonID   string `json:"person_id"`
	PersonName string `json:"person_name"`
	PhotoCount int64  `json:"photo_count"`
	FaceCount  int64  `json:"face_count"`
}

// GetPersonStats 获取人物统计
func (r *PersonRepository) GetPersonStats(ctx context.Context, limit int) ([]PersonStat, error) {
	query := r.db.WithContext(ctx).
		Table("persons").
		Select(`
			persons.id::text as person_id,
			persons.name as person_name,
			COUNT(DISTINCT faces.photo_id) as photo_count,
			COUNT(faces.id) as face_count
		`).
		Joins("LEFT JOIN faces ON persons.id = faces.person_id").
		Group("persons.id, persons.name").
		Order("photo_count DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	var results []PersonStat
	err := query.Scan(&results).Error
	return results, err
}
