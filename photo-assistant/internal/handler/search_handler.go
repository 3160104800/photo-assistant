package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"photo-assistant/internal/service"
)

// SearchHandler 搜索Handler
type SearchHandler struct {
	searchService *service.PhotoSearchService
}

// NewSearchHandler 创建SearchHandler
func NewSearchHandler(searchService *service.PhotoSearchService) *SearchHandler {
	return &SearchHandler{
		searchService: searchService,
	}
}

// RegisterRoutes 注册路由
func (h *SearchHandler) RegisterRoutes(r *gin.RouterGroup) {
	search := r.Group("/search")
	{
		search.POST("/hybrid", h.HybridSearch)
		search.GET("/text", h.TextSearch)
	}

	persons := r.Group("/persons")
	{
		persons.GET("", h.ListPersonsWithPhotos)
		persons.GET("/:id/photos", h.GetPersonPhotos)
	}
}

// HybridSearchRequest 混合搜索请求
type HybridSearchRequest struct {
	Query        string   `json:"query"`
	Scene        string   `json:"scene"`
	Tags         []string `json:"tags"`
	City         string   `json:"city"`
	Province     string   `json:"province"`
	VectorWeight float64  `json:"vector_weight"`
	FilterWeight float64  `json:"filter_weight"`
	Limit        int      `json:"limit"`
	Offset       int      `json:"offset"`
}

// HybridSearchResponse 混合搜索响应
type HybridSearchResponse struct {
	Total  int64                          `json:"total"`
	Offset int                            `json:"offset"`
	Limit  int                            `json:"limit"`
	Items  []*service.HybridSearchResult `json:"items"`
}

// HybridSearch 混合检索
// @Summary 混合检索（语义+结构化）
// @Description 结合文本语义搜索和结构化条件筛选
// @Tags search
// @Accept json
// @Produce json
// @Param request body HybridSearchRequest true "搜索参数"
// @Success 200 {object} HybridSearchResponse
// @Router /api/v1/search/hybrid [post]
func (h *SearchHandler) HybridSearch(c *gin.Context) {
	var req HybridSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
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

	params := &service.HybridSearchParams{
		Query:        req.Query,
		Scene:        req.Scene,
		Tags:         req.Tags,
		City:         req.City,
		Province:     req.Province,
		VectorWeight: req.VectorWeight,
		FilterWeight: req.FilterWeight,
		Limit:        req.Limit,
		Offset:       req.Offset,
	}

	results, total, err := h.searchService.HybridSearch(c.Request.Context(), params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, HybridSearchResponse{
		Total:  total,
		Offset: req.Offset,
		Limit:  req.Limit,
		Items:  results,
	})
}

// TextSearchResponse 文本搜索响应
type TextSearchResponse struct {
	Total int                            `json:"total"`
	Items []*service.HybridSearchResult `json:"items"`
}

// TextSearch 文本语义搜索
// @Summary 文本语义搜索
// @Description 使用自然语言描述搜索照片
// @Tags search
// @Produce json
// @Param q query string true "搜索文本"
// @Param limit query int false "返回数量" default(20)
// @Success 200 {object} TextSearchResponse
// @Router /api/v1/search/text [get]
func (h *SearchHandler) TextSearch(c *gin.Context) {
	query := c.Query("q")
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "query parameter 'q' is required"})
		return
	}

	limit := 20
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}
	if limit > 100 {
		limit = 100
	}

	results, err := h.searchService.SearchByText(c.Request.Context(), query, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, TextSearchResponse{
		Total: len(results),
		Items: results,
	})
}

// PersonPhotosResponse 人物照片响应
type PersonPhotosResponse struct {
	PersonID   string                    `json:"person_id"`
	PersonName string                    `json:"person_name"`
	PhotoCount int                       `json:"photo_count"`
	FaceCount  int                       `json:"face_count"`
	Photos     []*service.HybridSearchResult `json:"photos,omitempty"`
}

// ListPersonsWithPhotos 获取所有人物及照片统计
// @Summary 获取所有人物及照片统计
// @Description 返回所有已识别人物的照片数量统计
// @Tags persons
// @Produce json
// @Success 200 {array} PersonPhotosResponse
// @Router /api/v1/persons [get]
func (h *SearchHandler) ListPersonsWithPhotos(c *gin.Context) {
	groups, err := h.searchService.GetAllPersonsWithPhotos(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	results := make([]PersonPhotosResponse, 0, len(groups))
	for _, g := range groups {
		results = append(results, PersonPhotosResponse{
			PersonID:   g.Person.ID.String(),
			PersonName: g.Person.Name,
			PhotoCount: g.PhotoCount,
			FaceCount:  g.FaceCount,
		})
	}

	c.JSON(http.StatusOK, results)
}

// GetPersonPhotos 获取指定人物的照片
// @Summary 获取指定人物的照片
// @Description 返回指定人物出现的所有照片
// @Tags persons
// @Produce json
// @Param id path string true "人物ID"
// @Param limit query int false "返回数量" default(50)
// @Success 200 {object} PersonPhotosResponse
// @Router /api/v1/persons/{id}/photos [get]
func (h *SearchHandler) GetPersonPhotos(c *gin.Context) {
	idStr := c.Param("id")
	personID, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid person ID"})
		return
	}

	limit := 50
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	group, err := h.searchService.GetPhotosByPerson(c.Request.Context(), personID, limit)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "person not found"})
		return
	}

	c.JSON(http.StatusOK, PersonPhotosResponse{
		PersonID:   group.Person.ID.String(),
		PersonName: group.Person.Name,
		PhotoCount: group.PhotoCount,
		FaceCount:  group.FaceCount,
		Photos:     group.Photos,
	})
}
