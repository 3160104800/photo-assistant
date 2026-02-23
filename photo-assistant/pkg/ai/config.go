package ai

// OpenAIConfig OpenAI配置
type OpenAIConfig struct {
	APIKey      string
	BaseURL     string // 可选，用于代理或自定义端点
	Model       string // gpt-4-vision-preview, gpt-4o 等
	MaxTokens   int
	Temperature float32
	TimeoutSecs int
}

// DefaultOpenAIConfig 默认配置
func DefaultOpenAIConfig(apiKey string) *OpenAIConfig {
	return &OpenAIConfig{
		APIKey:      apiKey,
		Model:       "gpt-4o-mini",
		MaxTokens:   2048,
		Temperature: 0.7,
		TimeoutSecs: 60,
	}
}

// ImageAnalysisResult 图像分析结果
type ImageAnalysisResult struct {
	Description string   `json:"description"` // 照片描述
	Objects     []string `json:"objects"`     // 检测到的物体
	Scene       string   `json:"scene"`       // 场景分类
	Tags        []string `json:"tags"`        // 标签
	Quality     float64  `json:"quality"`     // 质量评分 0-1
	OCRText     string   `json:"ocr_text"`    // OCR识别文字
}

// AnalysisType 分析类型
type AnalysisType string

const (
	AnalysisTypeDescription AnalysisType = "description"
	AnalysisTypeObjects     AnalysisType = "objects"
	AnalysisTypeScene       AnalysisType = "scene"
	AnalysisTypeQuality     AnalysisType = "quality"
	AnalysisTypeOCR         AnalysisType = "ocr"
	AnalysisTypeFull        AnalysisType = "full"
)
