package assistant

import (
	"photo-assistant/pkg/ai"
)

// ==================== 工具名称常量 ====================

const (
	ToolSearchPhotos    = "search_photos"
	ToolGetStatistics   = "get_statistics"
	ToolGetPersonPhotos = "get_person_photos"
	ToolListPersons     = "list_persons"
	ToolCountPhotos     = "count_photos"
	ToolGetTimeline     = "get_timeline"
)

// ==================== 工具定义 ====================

// GetAllTools 获取所有可用工具
func GetAllTools() []ai.Tool {
	return []ai.Tool{
		SearchPhotosTool(),
		GetStatisticsTool(),
		GetPersonPhotosTool(),
		ListPersonsTool(),
		CountPhotosTool(),
		GetTimelineTool(),
	}
}

// SearchPhotosTool 搜索照片工具
func SearchPhotosTool() ai.Tool {
	return ai.Tool{
		Type: "function",
		Function: ai.ToolFunction{
			Name:        ToolSearchPhotos,
			Description: "搜索照片。可以根据文本描述进行语义搜索，也可以根据场景、标签、地点等条件进行结构化筛选。支持混合检索。",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{
						"type":        "string",
						"description": "搜索文本，用于语义搜索。例如：'海边的日落'、'一家人吃饭'",
					},
					"scene": map[string]interface{}{
						"type":        "string",
						"description": "场景类型。可选值：beach(海滩), mountain(山), city(城市), park(公园), restaurant(餐厅), home(家), office(办公室)等",
					},
					"tags": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "标签列表。例如：['dog', 'sunset', 'family']",
					},
					"city": map[string]interface{}{
						"type":        "string",
						"description": "城市名称",
					},
					"province": map[string]interface{}{
						"type":        "string",
						"description": "省份名称",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": "返回数量限制，默认20",
					},
				},
				"required": []string{},
			},
		},
	}
}

// GetStatisticsTool 获取统计信息工具
func GetStatisticsTool() ai.Tool {
	return ai.Tool{
		Type: "function",
		Function: ai.ToolFunction{
			Name:        ToolGetStatistics,
			Description: "获取照片库的统计信息，包括总数、存储大小、时间范围、场景分布、标签分布、相机分布等。",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"type": map[string]interface{}{
						"type":        "string",
						"enum":        []string{"overview", "scenes", "tags", "cameras", "locations", "persons"},
						"description": "统计类型。overview=概览，scenes=场景分布，tags=标签分布，cameras=相机分布，locations=地点分布，persons=人物分布",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": "返回数量限制（仅对分布类统计有效），默认10",
					},
				},
				"required": []string{"type"},
			},
		},
	}
}

// GetPersonPhotosTool 获取人物照片工具
func GetPersonPhotosTool() ai.Tool {
	return ai.Tool{
		Type: "function",
		Function: ai.ToolFunction{
			Name:        ToolGetPersonPhotos,
			Description: "获取指定人物出现的所有照片。需要先通过list_persons获取人物ID。",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"person_id": map[string]interface{}{
						"type":        "string",
						"description": "人物ID（UUID格式）",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": "返回数量限制，默认50",
					},
				},
				"required": []string{"person_id"},
			},
		},
	}
}

// ListPersonsTool 列出所有人物工具
func ListPersonsTool() ai.Tool {
	return ai.Tool{
		Type: "function",
		Function: ai.ToolFunction{
			Name:        ToolListPersons,
			Description: "获取照片库中识别出的所有人物列表，包括每个人物出现的照片数量。",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": "返回数量限制，默认20",
					},
				},
				"required": []string{},
			},
		},
	}
}

// CountPhotosTool 统计照片数量工具
func CountPhotosTool() ai.Tool {
	return ai.Tool{
		Type: "function",
		Function: ai.ToolFunction{
			Name:        ToolCountPhotos,
			Description: "统计符合条件的照片数量。可以按场景、标签、地点等条件筛选统计。",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"scene": map[string]interface{}{
						"type":        "string",
						"description": "场景类型",
					},
					"tag": map[string]interface{}{
						"type":        "string",
						"description": "包含的标签",
					},
					"city": map[string]interface{}{
						"type":        "string",
						"description": "城市名称",
					},
					"province": map[string]interface{}{
						"type":        "string",
						"description": "省份名称",
					},
				},
				"required": []string{},
			},
		},
	}
}

// GetTimelineTool 获取时间线工具
func GetTimelineTool() ai.Tool {
	return ai.Tool{
		Type: "function",
		Function: ai.ToolFunction{
			Name:        ToolGetTimeline,
			Description: "获取照片的时间线分布，按天、周、月或年统计照片数量。",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"group_by": map[string]interface{}{
						"type":        "string",
						"enum":        []string{"day", "week", "month", "year"},
						"description": "分组方式：day=按天，week=按周，month=按月，year=按年",
					},
					"start_date": map[string]interface{}{
						"type":        "string",
						"description": "开始日期（YYYY-MM-DD格式）",
					},
					"end_date": map[string]interface{}{
						"type":        "string",
						"description": "结束日期（YYYY-MM-DD格式）",
					},
				},
				"required": []string{},
			},
		},
	}
}

// ==================== 工具参数结构 ====================

// SearchPhotosParams 搜索照片参数
type SearchPhotosParams struct {
	Query    string   `json:"query,omitempty"`
	Scene    string   `json:"scene,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	City     string   `json:"city,omitempty"`
	Province string   `json:"province,omitempty"`
	Limit    int      `json:"limit,omitempty"`
}

// GetStatisticsParams 获取统计参数
type GetStatisticsParams struct {
	Type  string `json:"type"`
	Limit int    `json:"limit,omitempty"`
}

// GetPersonPhotosParams 获取人物照片参数
type GetPersonPhotosParams struct {
	PersonID string `json:"person_id"`
	Limit    int    `json:"limit,omitempty"`
}

// ListPersonsParams 列出人物参数
type ListPersonsParams struct {
	Limit int `json:"limit,omitempty"`
}

// CountPhotosParams 统计照片数量参数
type CountPhotosParams struct {
	Scene    string `json:"scene,omitempty"`
	Tag      string `json:"tag,omitempty"`
	City     string `json:"city,omitempty"`
	Province string `json:"province,omitempty"`
}

// GetTimelineParams 获取时间线参数
type GetTimelineParams struct {
	GroupBy   string `json:"group_by,omitempty"`
	StartDate string `json:"start_date,omitempty"`
	EndDate   string `json:"end_date,omitempty"`
}
