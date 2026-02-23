package handler

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"photo-assistant/internal/model"
	"photo-assistant/internal/processor"
	"photo-assistant/internal/repository"
	"photo-assistant/pkg/util"
)

// PhotoHandler 照片处理Handler
type PhotoHandler struct {
	processor *processor.PhotoProcessor
	photoRepo *repository.PhotoRepository
}

// NewPhotoHandler 创建PhotoHandler
func NewPhotoHandler(proc *processor.PhotoProcessor, repo *repository.PhotoRepository) *PhotoHandler {
	return &PhotoHandler{
		processor: proc,
		photoRepo: repo,
	}
}

// RegisterRoutes 注册路由
func (h *PhotoHandler) RegisterRoutes(r *gin.RouterGroup) {
	photos := r.Group("/photos")
	{
		photos.POST("/upload", h.Upload)
		photos.POST("/search", h.SearchSimilar)
		photos.GET("/:id", h.GetByID)
		photos.GET("/:id/url", h.GetURL)
		photos.GET("/:id/thumbnail", h.GetThumbnailURL)
		photos.GET("/:id/thumb", h.GetThumbnailImage)  // 重定向到缩略图
		photos.GET("/:id/image", h.GetPhotoImage)      // 重定向到原图
		photos.DELETE("/:id", h.Delete)
		photos.GET("", h.List)
	}
}

// UploadRequest 上传请求
type UploadRequest struct {
	UserID string `form:"user_id"`
}

// UploadResponse 上传响应
type UploadResponse struct {
	ID           string `json:"id"`
	FileName     string `json:"file_name"`
	FileSize     int64  `json:"file_size"`
	Status       string `json:"status"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
	Message      string `json:"message,omitempty"`
}

// Upload 上传照片
// @Summary 上传照片
// @Description 上传照片文件，自动进行AI分析
// @Tags photos
// @Accept multipart/form-data
// @Produce json
// @Param file formance file true "照片文件"
// @Param user_id formData string false "用户ID"
// @Success 200 {object} UploadResponse
// @Router /api/v1/photos/upload [post]
func (h *PhotoHandler) Upload(c *gin.Context) {
	// 获取上传文件
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No file uploaded"})
		return
	}
	defer file.Close()

	// 检查文件格式
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !util.IsSupportedImageFormat(ext) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported image format"})
		return
	}

	// 检查文件大小 (最大50MB)
	if header.Size > 50*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File too large (max 50MB)"})
		return
	}

	// 读取文件数据
	fileData, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read file"})
		return
	}

	// 获取可选参数
	var req UploadRequest
	_ = c.ShouldBind(&req)

	// 处理照片
	input := &processor.ProcessInput{
		FileName:    header.Filename,
		ContentType: util.GetMIMEType(ext),
		FileData:    fileData,
		UserID:      req.UserID,
	}

	result, err := h.processor.Process(c.Request.Context(), input)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to process photo: %v", err)})
		return
	}

	// 返回结果
	resp := UploadResponse{
		ID:           result.PhotoID.String(),
		FileName:     header.Filename,
		FileSize:     int64(len(fileData)),
		Status:       result.Photo.Status,
		ThumbnailURL: result.ThumbnailURL,
		Message:      "Photo uploaded and processed successfully",
	}

	c.JSON(http.StatusOK, resp)
}

// GetByID 获取照片详情
// @Summary 获取照片详情
// @Tags photos
// @Produce json
// @Param id path string true "照片ID"
// @Success 200 {object} model.Photo
// @Router /api/v1/photos/{id} [get]
func (h *PhotoHandler) GetByID(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid photo ID"})
		return
	}

	photo, err := h.photoRepo.GetByID(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Photo not found"})
		return
	}

	c.JSON(http.StatusOK, photo)
}

// GetURL 获取照片访问URL
// @Summary 获取照片访问URL
// @Tags photos
// @Produce json
// @Param id path string true "照片ID"
// @Success 200 {object} map[string]string
// @Router /api/v1/photos/{id}/url [get]
func (h *PhotoHandler) GetURL(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid photo ID"})
		return
	}

	url, err := h.processor.GetPhotoURL(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Photo not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"url": url, "expires_in": 3600})
}

// GetThumbnailURL 获取缩略图URL
// @Summary 获取缩略图URL
// @Tags photos
// @Produce json
// @Param id path string true "照片ID"
// @Success 200 {object} map[string]string
// @Router /api/v1/photos/{id}/thumbnail [get]
func (h *PhotoHandler) GetThumbnailURL(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid photo ID"})
		return
	}

	url, err := h.processor.GetThumbnailURL(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Thumbnail not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"url": url, "expires_in": 3600})
}

// GetThumbnailImage 重定向到缩略图
// @Summary 重定向到缩略图
// @Tags photos
// @Param id path string true "照片ID"
// @Success 302
// @Router /api/v1/photos/{id}/thumb [get]
func (h *PhotoHandler) GetThumbnailImage(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid photo ID"})
		return
	}

	url, err := h.processor.GetThumbnailURL(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Thumbnail not found"})
		return
	}

	c.Redirect(http.StatusFound, url)
}

// GetPhotoImage 重定向到原图
// @Summary 重定向到原图
// @Tags photos
// @Param id path string true "照片ID"
// @Success 302
// @Router /api/v1/photos/{id}/image [get]
func (h *PhotoHandler) GetPhotoImage(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid photo ID"})
		return
	}

	url, err := h.processor.GetPhotoURL(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Photo not found"})
		return
	}

	c.Redirect(http.StatusFound, url)
}

// Delete 删除照片
// @Summary 删除照片
// @Tags photos
// @Param id path string true "照片ID"
// @Success 200 {object} map[string]string
// @Router /api/v1/photos/{id} [delete]
func (h *PhotoHandler) Delete(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid photo ID"})
		return
	}

	if err := h.processor.DeletePhoto(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to delete photo: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Photo deleted successfully"})
}

// ListRequest 列表请求参数
type ListRequest struct {
	StartTime   *time.Time `form:"start_time"`
	EndTime     *time.Time `form:"end_time"`
	City        string     `form:"city"`
	Province    string     `form:"province"`
	Scene       string     `form:"scene"`
	Tag         string     `form:"tag"`  // 单个标签查询
	CameraMake  string     `form:"camera_make"`
	CameraModel string     `form:"camera_model"`
	Status      string     `form:"status"`
	Offset      int        `form:"offset"`
	Limit       int        `form:"limit"`
}

// ListResponse 列表响应
type ListResponse struct {
	Total  int64       `json:"total"`
	Offset int         `json:"offset"`
	Limit  int         `json:"limit"`
	Items  interface{} `json:"items"`
}

// List 获取照片列表
// @Summary 获取照片列表
// @Tags photos
// @Produce json
// @Param start_time query string false "开始时间"
// @Param end_time query string false "结束时间"
// @Param city query string false "城市"
// @Param scene query string false "场景"
// @Param tag query string false "标签"
// @Param offset query int false "偏移量"
// @Param limit query int false "限制数量"
// @Success 200 {object} ListResponse
// @Router /api/v1/photos [get]
func (h *PhotoHandler) List(c *gin.Context) {
	var req ListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 默认分页
	if req.Limit <= 0 {
		req.Limit = 20
	}
	if req.Limit > 100 {
		req.Limit = 100
	}

	// 构建搜索参数
	params := &model.PhotoSearchParams{
		StartTime:   req.StartTime,
		EndTime:     req.EndTime,
		City:        req.City,
		Province:    req.Province,
		Scene:       req.Scene,
		CameraMake:  req.CameraMake,
		CameraModel: req.CameraModel,
		Status:      req.Status,
		Offset:      req.Offset,
		Limit:       req.Limit,
		OrderBy:     "created_at",
		OrderDesc:   true,
	}

	// 处理tag参数
	if req.Tag != "" {
		params.Tags = []string{req.Tag}
	}

	photos, total, err := h.photoRepo.Search(c.Request.Context(), params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch photos"})
		return
	}

	c.JSON(http.StatusOK, ListResponse{
		Total:  total,
		Offset: req.Offset,
		Limit:  req.Limit,
		Items:  photos,
	})
}

// SearchSimilarResponse 以图搜图响应
type SearchSimilarResponse struct {
	Total int                   `json:"total"`
	Items []SearchSimilarResult `json:"items"`
}

// SearchSimilarResult 搜索结果项
type SearchSimilarResult struct {
	Photo    *model.Photo `json:"photo"`
	Distance float32      `json:"distance"`
}

// SearchSimilar 以图搜图
// @Summary 以图搜图
// @Description 上传一张图片，返回最相似的照片列表
// @Tags photos
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "查询图片"
// @Param top_k formData int false "返回数量，默认10"
// @Success 200 {object} SearchSimilarResponse
// @Router /api/v1/photos/search [post]
func (h *PhotoHandler) SearchSimilar(c *gin.Context) {
	// 获取上传文件
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No file uploaded"})
		return
	}
	defer file.Close()

	// 读取文件数据
	imageData, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read file"})
		return
	}

	// 获取topK参数
	topK := 10
	if topKStr := c.PostForm("top_k"); topKStr != "" {
		if val, err := fmt.Sscanf(topKStr, "%d", &topK); err == nil && val > 0 {
			if topK > 100 {
				topK = 100
			}
		}
	}

	// 搜索相似照片
	photos, scores, err := h.processor.SearchSimilarPhotos(c.Request.Context(), imageData, topK)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Search failed: %v", err)})
		return
	}

	// 构建响应
	items := make([]SearchSimilarResult, len(photos))
	for i, photo := range photos {
		items[i] = SearchSimilarResult{
			Photo:    photo,
			Distance: scores[i],
		}
	}

	c.JSON(http.StatusOK, SearchSimilarResponse{
		Total: len(items),
		Items: items,
	})
}
