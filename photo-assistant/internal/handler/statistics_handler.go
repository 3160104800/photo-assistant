package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"photo-assistant/internal/service"
)

// StatisticsHandler 统计Handler
type StatisticsHandler struct {
	statsService *service.StatisticsService
}

// NewStatisticsHandler 创建StatisticsHandler
func NewStatisticsHandler(statsService *service.StatisticsService) *StatisticsHandler {
	return &StatisticsHandler{
		statsService: statsService,
	}
}

// RegisterRoutes 注册路由
func (h *StatisticsHandler) RegisterRoutes(r *gin.RouterGroup) {
	stats := r.Group("/stats")
	{
		stats.GET("/overview", h.GetOverview)
		stats.GET("/timeline", h.GetTimeline)
		stats.GET("/locations/cities", h.GetCityStats)
		stats.GET("/locations/provinces", h.GetProvinceStats)
		stats.GET("/locations/countries", h.GetCountryStats)
		stats.GET("/persons", h.GetPersonStats)
		stats.GET("/cameras/makes", h.GetCameraMakeStats)
		stats.GET("/cameras/models", h.GetCameraModelStats)
		stats.GET("/scenes", h.GetSceneStats)
		stats.GET("/tags", h.GetTagStats)
	}
}

// GetOverview 获取概览统计
// @Summary 获取概览统计
// @Description 返回照片库的整体统计信息
// @Tags stats
// @Produce json
// @Success 200 {object} service.Overview
// @Router /api/v1/stats/overview [get]
func (h *StatisticsHandler) GetOverview(c *gin.Context) {
	overview, err := h.statsService.GetOverview(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, overview)
}

// GetTimeline 获取时间线统计
// @Summary 获取时间线统计
// @Description 按时间分组统计照片数量
// @Tags stats
// @Produce json
// @Param group_by query string false "分组方式: day/week/month/year" default(month)
// @Param start_time query string false "开始时间 (YYYY-MM-DD)"
// @Param end_time query string false "结束时间 (YYYY-MM-DD)"
// @Success 200 {array} repository.TimelinePoint
// @Router /api/v1/stats/timeline [get]
func (h *StatisticsHandler) GetTimeline(c *gin.Context) {
	// 解析分组方式
	groupByStr := c.DefaultQuery("group_by", "month")
	groupBy := service.TimelineGroupBy(groupByStr)

	// 验证分组方式
	switch groupBy {
	case service.GroupByDay, service.GroupByWeek, service.GroupByMonth, service.GroupByYear:
		// valid
	default:
		groupBy = service.GroupByMonth
	}

	// 解析时间范围
	var startTime, endTime *time.Time
	if startStr := c.Query("start_time"); startStr != "" {
		if t, err := time.Parse("2006-01-02", startStr); err == nil {
			startTime = &t
		}
	}
	if endStr := c.Query("end_time"); endStr != "" {
		if t, err := time.Parse("2006-01-02", endStr); err == nil {
			endTime = &t
		}
	}

	timeline, err := h.statsService.GetTimelineStats(c.Request.Context(), groupBy, startTime, endTime)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, timeline)
}

// parseLimit 解析limit参数
func parseLimit(c *gin.Context, defaultLimit int) int {
	limit := defaultLimit
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}
	return limit
}

// GetCityStats 获取城市统计
// @Summary 获取城市统计
// @Description 按城市统计照片数量
// @Tags stats
// @Produce json
// @Param limit query int false "返回数量" default(20)
// @Success 200 {array} repository.LocationStat
// @Router /api/v1/stats/locations/cities [get]
func (h *StatisticsHandler) GetCityStats(c *gin.Context) {
	limit := parseLimit(c, 20)
	stats, err := h.statsService.GetCityStats(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// GetProvinceStats 获取省份统计
// @Summary 获取省份统计
// @Description 按省份统计照片数量
// @Tags stats
// @Produce json
// @Param limit query int false "返回数量" default(20)
// @Success 200 {array} repository.LocationStat
// @Router /api/v1/stats/locations/provinces [get]
func (h *StatisticsHandler) GetProvinceStats(c *gin.Context) {
	limit := parseLimit(c, 20)
	stats, err := h.statsService.GetProvinceStats(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// GetCountryStats 获取国家统计
// @Summary 获取国家统计
// @Description 按国家统计照片数量
// @Tags stats
// @Produce json
// @Param limit query int false "返回数量" default(20)
// @Success 200 {array} repository.LocationStat
// @Router /api/v1/stats/locations/countries [get]
func (h *StatisticsHandler) GetCountryStats(c *gin.Context) {
	limit := parseLimit(c, 20)
	stats, err := h.statsService.GetCountryStats(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// GetPersonStats 获取人物统计
// @Summary 获取人物统计
// @Description 按人物统计照片数量
// @Tags stats
// @Produce json
// @Param limit query int false "返回数量" default(20)
// @Success 200 {array} repository.PersonStat
// @Router /api/v1/stats/persons [get]
func (h *StatisticsHandler) GetPersonStats(c *gin.Context) {
	limit := parseLimit(c, 20)
	stats, err := h.statsService.GetPersonStats(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// GetCameraMakeStats 获取相机品牌统计
// @Summary 获取相机品牌统计
// @Description 按相机品牌统计照片数量
// @Tags stats
// @Produce json
// @Param limit query int false "返回数量" default(20)
// @Success 200 {array} repository.CameraStat
// @Router /api/v1/stats/cameras/makes [get]
func (h *StatisticsHandler) GetCameraMakeStats(c *gin.Context) {
	limit := parseLimit(c, 20)
	stats, err := h.statsService.GetCameraMakeStats(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// GetCameraModelStats 获取相机型号统计
// @Summary 获取相机型号统计
// @Description 按相机型号统计照片数量
// @Tags stats
// @Produce json
// @Param limit query int false "返回数量" default(20)
// @Success 200 {array} repository.CameraStat
// @Router /api/v1/stats/cameras/models [get]
func (h *StatisticsHandler) GetCameraModelStats(c *gin.Context) {
	limit := parseLimit(c, 20)
	stats, err := h.statsService.GetCameraModelStats(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// GetSceneStats 获取场景统计
// @Summary 获取场景统计
// @Description 按场景统计照片数量
// @Tags stats
// @Produce json
// @Param limit query int false "返回数量" default(20)
// @Success 200 {array} repository.SceneStat
// @Router /api/v1/stats/scenes [get]
func (h *StatisticsHandler) GetSceneStats(c *gin.Context) {
	limit := parseLimit(c, 20)
	stats, err := h.statsService.GetSceneStats(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// GetTagStats 获取标签统计
// @Summary 获取标签统计
// @Description 按标签统计照片数量
// @Tags stats
// @Produce json
// @Param limit query int false "返回数量" default(30)
// @Success 200 {array} repository.TagStat
// @Router /api/v1/stats/tags [get]
func (h *StatisticsHandler) GetTagStats(c *gin.Context) {
	limit := parseLimit(c, 30)
	stats, err := h.statsService.GetTagStats(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}
