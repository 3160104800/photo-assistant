package processor

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"photo-assistant/internal/model"
	"photo-assistant/internal/repository"
	"photo-assistant/pkg/ai"
	"photo-assistant/pkg/storage"
	"photo-assistant/pkg/util"
	"photo-assistant/pkg/vectordb"
)

// ProcessorConfig 处理器配置
type ProcessorConfig struct {
	// AI服务配置
	OpenAIKey      string
	OpenAIBaseURL  string
	CLIPServiceURL string
	FaceServiceURL string

	// 是否启用各项分析
	EnableVision bool
	EnableCLIP   bool
	EnableFace   bool
}

// PhotoProcessor 照片处理器
type PhotoProcessor struct {
	config       *ProcessorConfig
	photoRepo    *repository.PhotoRepository
	faceRepo     *repository.FaceRepository
	personRepo   *repository.PersonRepository
	minio        *storage.MinIOClient
	milvus       *vectordb.MilvusClient
	visionClient *ai.VisionClient
	clipClient   *ai.CLIPClient
	faceDetector *ai.FaceDetector
}

// NewPhotoProcessor 创建照片处理器
func NewPhotoProcessor(
	config *ProcessorConfig,
	photoRepo *repository.PhotoRepository,
	faceRepo *repository.FaceRepository,
	personRepo *repository.PersonRepository,
	minio *storage.MinIOClient,
	milvus *vectordb.MilvusClient,
) *PhotoProcessor {
	p := &PhotoProcessor{
		config:     config,
		photoRepo:  photoRepo,
		faceRepo:   faceRepo,
		personRepo: personRepo,
		minio:      minio,
		milvus:     milvus,
	}

	// 初始化Vision客户端
	if config.EnableVision && config.OpenAIKey != "" {
		visionCfg := ai.DefaultOpenAIConfig(config.OpenAIKey)
		if config.OpenAIBaseURL != "" {
			visionCfg.BaseURL = config.OpenAIBaseURL
		}
		p.visionClient = ai.NewVisionClient(visionCfg)
	}

	// 初始化CLIP客户端
	if config.EnableCLIP && config.CLIPServiceURL != "" {
		p.clipClient = ai.NewCLIPClient(ai.DefaultCLIPConfig(config.CLIPServiceURL))
	}

	// 初始化人脸检测客户端
	if config.EnableFace && config.FaceServiceURL != "" {
		p.faceDetector = ai.NewFaceDetector(ai.DefaultFaceDetectorConfig(config.FaceServiceURL))
	}

	return p
}

// ProcessInput 处理输入
type ProcessInput struct {
	FileName    string
	ContentType string
	FileData    []byte
	UserID      string
}

// ProcessResult 处理结果
type ProcessResult struct {
	PhotoID      uuid.UUID
	Photo        *model.Photo
	ThumbnailURL string
	Faces        []*model.Face
	Error        error
}

// Process 处理照片（完整流程）
func (p *PhotoProcessor) Process(ctx context.Context, input *ProcessInput) (*ProcessResult, error) {
	result := &ProcessResult{}

	// 1. 生成照片ID
	photoID := uuid.New()
	result.PhotoID = photoID

	// 2. 提取EXIF信息
	exifData, err := util.ExtractEXIFFromReader(bytes.NewReader(input.FileData))
	if err != nil {
		// EXIF提取失败不影响主流程
		exifData = &util.EXIFData{}
	}

	// 3. 获取图片尺寸
	width, height, _ := util.GetImageDimensionsFromBytes(input.FileData)
	if exifData.Width == 0 {
		exifData.Width = width
	}
	if exifData.Height == 0 {
		exifData.Height = height
	}

	// 4. 生成对象存储路径
	ext := strings.ToLower(filepath.Ext(input.FileName))
	objectName := storage.GenerateObjectName(photoID.String(), ext)

	// 5. 上传原图到MinIO
	if err := p.minio.UploadPhoto(ctx, objectName, bytes.NewReader(input.FileData), int64(len(input.FileData)), input.ContentType); err != nil {
		return nil, fmt.Errorf("failed to upload photo: %w", err)
	}

	// 6. 生成并上传缩略图
	thumbResult, err := util.GenerateThumbnailFromBytes(input.FileData, util.ThumbnailMedium)
	if err == nil {
		thumbObjectName := storage.GenerateObjectName(photoID.String()+"_thumb", ".jpg")
		_ = p.minio.UploadThumbnail(ctx, thumbObjectName, bytes.NewReader(thumbResult.Data), int64(len(thumbResult.Data)), "image/jpeg")
		result.ThumbnailURL = thumbObjectName
	}

	// 7. 创建Photo记录
	photo := &model.Photo{
		ID:        photoID,
		FilePath:  objectName,
		FileName:  input.FileName,
		FileSize:  int64(len(input.FileData)),
		MimeType:  input.ContentType,
		Width:     exifData.Width,
		Height:    exifData.Height,
		Status:    "processing",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 设置EXIF信息
	if exifData.TakenAt != nil {
		photo.TakenAt = exifData.TakenAt
	}
	if exifData.Latitude != nil && exifData.Longitude != nil {
		photo.Latitude = *exifData.Latitude
		photo.Longitude = *exifData.Longitude
	}
	photo.CameraMake = exifData.CameraMake
	photo.CameraModel = exifData.CameraModel
	photo.LensModel = exifData.LensModel
	photo.FocalLength = exifData.FocalLength
	photo.Aperture = exifData.Aperture
	photo.ISO = exifData.ISO
	photo.ShutterSpeed = exifData.ExposureTime

	// 保存到数据库
	if err := p.photoRepo.Create(ctx, photo); err != nil {
		return nil, fmt.Errorf("failed to create photo record: %w", err)
	}
	result.Photo = photo

	// 8. AI分析（异步可选，这里同步处理）
	if err := p.analyzePhoto(ctx, photo, input.FileData); err != nil {
		// AI分析失败不影响主流程，记录错误
		photo.Status = "partial"
	} else {
		photo.Status = "completed"
	}

	// 9. 更新照片状态
	_ = p.photoRepo.Update(ctx, photo)

	return result, nil
}

// analyzePhoto AI分析照片
func (p *PhotoProcessor) analyzePhoto(ctx context.Context, photo *model.Photo, imageData []byte) error {
	// 调试日志
	fmt.Printf("[DEBUG] analyzePhoto: clipClient=%v, visionClient=%v\n", p.clipClient != nil, p.visionClient != nil)

	// 保存临时文件用于分析
	tempFile := fmt.Sprintf("/tmp/%s.jpg", photo.ID.String())
	if err := writeTemp(tempFile, imageData); err != nil {
		return err
	}
	defer removeTemp(tempFile)

	// CLIP分类（优先使用，不耗token）
	if p.clipClient != nil {
		if err := p.classifyWithCLIP(ctx, photo, imageData); err != nil {
			fmt.Printf("CLIP classify failed: %v\n", err)
		}
	}

	// Vision分析（可选，用于生成描述）
	if p.visionClient != nil && p.config.EnableVision {
		if err := p.analyzeWithVision(ctx, photo, tempFile); err != nil {
			// 记录错误但继续
			fmt.Printf("Vision analysis failed: %v\n", err)
		}
	}

	// CLIP Embedding
	if p.clipClient != nil {
		if err := p.generateCLIPEmbedding(ctx, photo, imageData); err != nil {
			fmt.Printf("CLIP embedding failed: %v\n", err)
		}
	}

	// 人脸检测
	if p.faceDetector != nil {
		if err := p.detectFaces(ctx, photo, imageData); err != nil {
			fmt.Printf("Face detection failed: %v\n", err)
		}
	}

	return nil
}

// classifyWithCLIP 使用CLIP进行零样本分类
func (p *PhotoProcessor) classifyWithCLIP(ctx context.Context, photo *model.Photo, imageData []byte) error {
	scene, tags, err := p.clipClient.ClassifyImageWithDefaults(ctx, imageData)
	if err != nil {
		return err
	}

	// 更新照片记录
	if scene != "" {
		photo.Scene = scene
	}
	if len(tags) > 0 {
		photo.Tags = tags
	}

	return p.photoRepo.Update(ctx, photo)
}

// analyzeWithVision 使用GPT-4V分析照片
func (p *PhotoProcessor) analyzeWithVision(ctx context.Context, photo *model.Photo, imagePath string) error {
	result, err := p.visionClient.AnalyzeImage(ctx, imagePath)
	if err != nil {
		return err
	}

	// 更新照片记录
	photo.Description = result.Description
	photo.Scene = result.Scene
	photo.Tags = result.Tags
	photo.QualityScore = result.Quality

	if len(result.Objects) > 0 {
		photo.Objects = model.JSONMap{"items": result.Objects}
	}

	return p.photoRepo.Update(ctx, photo)
}

// generateCLIPEmbedding 生成CLIP向量
func (p *PhotoProcessor) generateCLIPEmbedding(ctx context.Context, photo *model.Photo, imageData []byte) error {
	embedding, err := p.clipClient.GetImageEmbeddingFromBytes(ctx, imageData)
	if err != nil {
		return err
	}

	// 存入Milvus
	if p.milvus == nil {
		fmt.Println("CLIP embedding generated but Milvus not available, skipping storage")
		return nil
	}
	return p.milvus.InsertPhotoEmbedding(ctx, photo.ID.String(), embedding)
}

// detectFaces 检测人脸
func (p *PhotoProcessor) detectFaces(ctx context.Context, photo *model.Photo, imageData []byte) error {
	fmt.Printf("[FACE] 开始检测人脸, photo_id=%s, image_size=%d bytes\n", photo.ID, len(imageData))

	if p.faceDetector == nil {
		fmt.Println("[FACE] 跳过: faceDetector 未初始化")
		return nil
	}

	result, err := p.faceDetector.DetectFacesFromBytes(ctx, imageData)
	if err != nil {
		fmt.Printf("[FACE] 检测失败: %v\n", err)
		return err
	}

	fmt.Printf("[FACE] InsightFace返回: 检测到 %d 个人脸, 耗时 %.3fs\n", len(result.Faces), result.ProcessTime)

	if len(result.Faces) == 0 {
		fmt.Println("[FACE] 未检测到人脸")
		return nil
	}

	// 打印所有检测到的人脸置信度
	for i, f := range result.Faces {
		fmt.Printf("[FACE] 原始人脸 #%d: confidence=%.4f\n", i+1, f.Confidence)
	}

	// 过滤低置信度人脸 (降低阈值到0.5)
	faces := ai.FilterFacesByConfidence(result.Faces, 0.5)
	fmt.Printf("[FACE] 置信度>0.5过滤后: %d 个人脸\n", len(faces))

	for i, detected := range faces {
		fmt.Printf("[FACE] 处理人脸 #%d: confidence=%.3f, bbox=(%d,%d,%dx%d), embedding_len=%d\n",
			i+1, detected.Confidence,
			detected.BoundingBox.X, detected.BoundingBox.Y,
			detected.BoundingBox.Width, detected.BoundingBox.Height,
			len(detected.Embedding))

		face := &model.Face{
			ID:         uuid.New(),
			PhotoID:    photo.ID,
			Confidence: detected.Confidence,
			BBoxX:      detected.BoundingBox.X,
			BBoxY:      detected.BoundingBox.Y,
			BBoxWidth:  detected.BoundingBox.Width,
			BBoxHeight: detected.BoundingBox.Height,
			CreatedAt:  time.Now(),
		}

		// 保存Embedding
		if len(detected.Embedding) > 0 {
			face.Embedding = float32ToBytes(detected.Embedding)

			// 存入Milvus用于人脸搜索
			if err := p.milvus.InsertFaceEmbedding(ctx, face.ID.String(), detected.Embedding); err != nil {
				fmt.Printf("[FACE] Milvus写入失败: %v\n", err)
			} else {
				fmt.Printf("[FACE] Milvus写入成功: face_id=%s\n", face.ID)
			}
		}

		// 人脸聚类，关联到Person
		if len(detected.Embedding) > 0 {
			personID, err := p.matchOrCreatePerson(ctx, face.ID, detected.Embedding)
			if err != nil {
				fmt.Printf("[FACE] Person匹配失败: %v\n", err)
			} else if personID != nil {
				face.PersonID = personID
				fmt.Printf("[FACE] 关联Person: person_id=%s\n", personID)
			}
		}

		// 保存人脸记录
		if err := p.faceRepo.Create(ctx, face); err != nil {
			fmt.Printf("[FACE] PostgreSQL写入失败: %v\n", err)
			continue
		}
		fmt.Printf("[FACE] PostgreSQL写入成功: face_id=%s\n", face.ID)
	}

	fmt.Printf("[FACE] 完成, 共处理 %d 个人脸\n", len(faces))
	return p.photoRepo.Update(ctx, photo)
}

// matchOrCreatePerson 人脸聚类 - 匹配现有Person或创建新Person
func (p *PhotoProcessor) matchOrCreatePerson(ctx context.Context, faceID uuid.UUID, embedding []float32) (*uuid.UUID, error) {
	if p.milvus == nil {
		fmt.Println("[FACE] matchOrCreatePerson: Milvus不可用")
		return nil, fmt.Errorf("milvus not available")
	}

	const similarityThreshold = 0.6

	// 1. 在Milvus中搜索相似人脸
	faceIDs, scores, err := p.milvus.SearchSimilarFaces(ctx, embedding, 5)
	if err != nil {
		fmt.Printf("[FACE] Milvus搜索失败: %v\n", err)
		return nil, err
	}
	fmt.Printf("[FACE] Milvus搜索返回 %d 个结果\n", len(faceIDs))

	// 2. 检查是否有相似度超过阈值的人脸
	for i, matchFaceID := range faceIDs {
		// 跳过自己
		if matchFaceID == faceID.String() {
			continue
		}

		// L2距离转相似度: similarity = 1/(1+distance)
		similarity := 1.0 / (1.0 + float64(scores[i]))
		fmt.Printf("[FACE] 匹配候选 #%d: face_id=%s, L2=%.4f, similarity=%.4f\n", i, matchFaceID, scores[i], similarity)

		if similarity < similarityThreshold {
			fmt.Printf("[FACE] 相似度 %.4f < 阈值 %.2f, 跳过\n", similarity, similarityThreshold)
			continue
		}

		// 找到匹配的人脸，获取其PersonID
		matchID, err := uuid.Parse(matchFaceID)
		if err != nil {
			continue
		}

		matchFace, err := p.faceRepo.GetByID(ctx, matchID)
		if err != nil || matchFace.PersonID == nil {
			continue
		}

		// 返回匹配的PersonID
		return matchFace.PersonID, nil
	}

	// 3. 没有匹配，创建新的Person
	fmt.Println("[FACE] 无匹配人物，创建Person")
	newPerson := &model.Person{
		ID:        uuid.New(),
		Name:      fmt.Sprintf("未命名人物-%s", time.Now().Format("0102150405")),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := p.personRepo.Create(ctx, newPerson); err != nil {
		return nil, err
	}

	return &newPerson.ID, nil
}

// GetPhotoURL 获取照片URL
func (p *PhotoProcessor) GetPhotoURL(ctx context.Context, photoID uuid.UUID) (string, error) {
	photo, err := p.photoRepo.GetByID(ctx, photoID)
	if err != nil {
		return "", err
	}

	return p.minio.GetPhotoURL(ctx, photo.FilePath, time.Hour)
}

// GetThumbnailURL 获取缩略图URL
func (p *PhotoProcessor) GetThumbnailURL(ctx context.Context, photoID uuid.UUID) (string, error) {
	photo, err := p.photoRepo.GetByID(ctx, photoID)
	if err != nil {
		return "", err
	}

	thumbPath := strings.Replace(photo.FilePath, filepath.Ext(photo.FilePath), "_thumb.jpg", 1)
	return p.minio.GetThumbnailURL(ctx, thumbPath, time.Hour)
}

// SearchSimilarPhotos 以图搜图
func (p *PhotoProcessor) SearchSimilarPhotos(ctx context.Context, imageData []byte, topK int) ([]*model.Photo, []float32, error) {
	if p.clipClient == nil {
		return nil, nil, fmt.Errorf("CLIP service not available")
	}
	if p.milvus == nil {
		return nil, nil, fmt.Errorf("Milvus not available")
	}

	// 1. 生成查询图片的向量
	embedding, err := p.clipClient.GetImageEmbeddingFromBytes(ctx, imageData)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate embedding: %w", err)
	}

	// 2. 在Milvus中搜索相似向量
	ids, scores, err := p.milvus.SearchSimilarPhotos(ctx, embedding, topK)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to search similar photos: %w", err)
	}

	if len(ids) == 0 {
		return []*model.Photo{}, []float32{}, nil
	}

	// 3. 查询照片详情
	photos := make([]*model.Photo, 0, len(ids))
	for _, idStr := range ids {
		id, err := uuid.Parse(idStr)
		if err != nil {
			continue
		}
		photo, err := p.photoRepo.GetByID(ctx, id)
		if err != nil {
			continue
		}
		photos = append(photos, photo)
	}

	return photos, scores, nil
}

// DeletePhoto 删除照片
func (p *PhotoProcessor) DeletePhoto(ctx context.Context, photoID uuid.UUID) error {
	photo, err := p.photoRepo.GetByID(ctx, photoID)
	if err != nil {
		return err
	}

	// 删除MinIO文件
	_ = p.minio.DeletePhotoWithThumbnail(ctx, photo.FilePath)

	// 删除Milvus向量
	_ = p.milvus.DeletePhotoEmbedding(ctx, photoID.String())

	// 删除人脸向量
	faces, _ := p.faceRepo.GetByPhotoID(ctx, photoID)
	for _, face := range faces {
		_ = p.milvus.DeleteFaceEmbedding(ctx, face.ID.String())
	}

	// 删除人脸记录
	_ = p.faceRepo.DeleteByPhotoID(ctx, photoID)

	// 删除照片记录
	return p.photoRepo.Delete(ctx, photoID)
}

// ==================== 工具函数 ====================

func writeTemp(path string, data []byte) error {
	return writeFile(path, data)
}

func removeTemp(path string) {
	_ = removeFile(path)
}

func writeFile(path string, data []byte) error {
	f, err := createFile(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}

func createFile(path string) (io.WriteCloser, error) {
	return createFileImpl(path)
}

func removeFile(path string) error {
	return removeFileImpl(path)
}

// 实际实现（可被测试mock）
var createFileImpl = func(path string) (io.WriteCloser, error) {
	return os.Create(path)
}

var removeFileImpl = func(path string) error {
	return os.Remove(path)
}

func float32ToBytes(data []float32) []byte {
	buf := make([]byte, len(data)*4)
	for i, v := range data {
		bits := math.Float32bits(v)
		binary.LittleEndian.PutUint32(buf[i*4:], bits)
	}
	return buf
}
