package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
)

// VisionClient GPT-4 Vision客户端
type VisionClient struct {
	client *openai.Client
	config *OpenAIConfig
}

// NewVisionClient 创建Vision客户端
func NewVisionClient(cfg *OpenAIConfig) *VisionClient {
	config := openai.DefaultConfig(cfg.APIKey)
	if cfg.BaseURL != "" {
		config.BaseURL = cfg.BaseURL
	}

	return &VisionClient{
		client: openai.NewClientWithConfig(config),
		config: cfg,
	}
}

// AnalyzeImage 分析图片（完整分析）
func (v *VisionClient) AnalyzeImage(ctx context.Context, imagePath string) (*ImageAnalysisResult, error) {
	imageData, err := v.loadImageAsBase64(imagePath)
	if err != nil {
		return nil, err
	}

	prompt := `请分析这张照片，以JSON格式返回以下信息：
{
  "description": "详细描述照片内容，包括主体、环境、氛围等",
  "objects": ["检测到的主要物体列表"],
  "scene": "场景分类，如：室内、户外、风景、人像、美食、动物、建筑、文档等",
  "tags": ["相关标签列表，用于搜索"],
  "quality": 0.85,
  "ocr_text": "【重要】请完整提取照片中的所有文字，包括标题、正文、标签等。如果没有文字则为空字符串"
}

注意：
1. quality是0-1之间的数值，评估照片的清晰度、构图、光线等
2. 如果照片中有文字，务必完整提取到ocr_text字段
3. 只返回JSON，不要其他内容`

	return v.analyzeWithPrompt(ctx, imageData, prompt)
}

// GenerateDescription 生成照片描述
func (v *VisionClient) GenerateDescription(ctx context.Context, imagePath string) (string, error) {
	imageData, err := v.loadImageAsBase64(imagePath)
	if err != nil {
		return "", err
	}

	prompt := "请用中文详细描述这张照片的内容，包括主体、场景、氛围、颜色等细节。"

	resp, err := v.callVisionAPI(ctx, imageData, prompt)
	if err != nil {
		return "", err
	}

	return resp, nil
}

// DetectObjects 检测物体
func (v *VisionClient) DetectObjects(ctx context.Context, imagePath string) ([]string, error) {
	imageData, err := v.loadImageAsBase64(imagePath)
	if err != nil {
		return nil, err
	}

	prompt := `请识别这张照片中的所有主要物体，以JSON数组格式返回：
["物体1", "物体2", "物体3"]
只返回JSON数组，不要其他内容。`

	resp, err := v.callVisionAPI(ctx, imageData, prompt)
	if err != nil {
		return nil, err
	}

	var objects []string
	if err := json.Unmarshal([]byte(resp), &objects); err != nil {
		return nil, fmt.Errorf("failed to parse objects response: %w", err)
	}

	return objects, nil
}

// ClassifyScene 场景分类
func (v *VisionClient) ClassifyScene(ctx context.Context, imagePath string) (string, error) {
	imageData, err := v.loadImageAsBase64(imagePath)
	if err != nil {
		return "", err
	}

	prompt := `请对这张照片进行场景分类，只返回一个分类词，可选项包括：
- 人像
- 风景
- 建筑
- 美食
- 动物
- 植物
- 交通工具
- 室内
- 街拍
- 运动
- 文档
- 其他

只返回分类词，不要其他内容。`

	return v.callVisionAPI(ctx, imageData, prompt)
}

// AssessQuality 评估照片质量
func (v *VisionClient) AssessQuality(ctx context.Context, imagePath string) (float64, error) {
	imageData, err := v.loadImageAsBase64(imagePath)
	if err != nil {
		return 0, err
	}

	prompt := `请评估这张照片的质量，考虑以下因素：
1. 清晰度/对焦
2. 曝光是否合适
3. 构图
4. 色彩
5. 整体美感

只返回一个0-1之间的数字（保留2位小数），如：0.85
不要返回其他内容。`

	resp, err := v.callVisionAPI(ctx, imageData, prompt)
	if err != nil {
		return 0, err
	}

	var score float64
	if _, err := fmt.Sscanf(resp, "%f", &score); err != nil {
		return 0, fmt.Errorf("failed to parse quality score: %w", err)
	}

	if score < 0 {
		score = 0
	}
	if score > 1 {
		score = 1
	}

	return score, nil
}

// ExtractOCR 提取文字(OCR)
func (v *VisionClient) ExtractOCR(ctx context.Context, imagePath string) (string, error) {
	imageData, err := v.loadImageAsBase64(imagePath)
	if err != nil {
		return "", err
	}

	prompt := "请识别并提取这张照片中的所有文字。如果没有文字，返回空字符串。只返回识别到的文字内容，不要其他说明。"

	return v.callVisionAPI(ctx, imageData, prompt)
}

// GenerateTags 生成标签
func (v *VisionClient) GenerateTags(ctx context.Context, imagePath string) ([]string, error) {
	imageData, err := v.loadImageAsBase64(imagePath)
	if err != nil {
		return nil, err
	}

	prompt := `请为这张照片生成5-10个搜索标签，以JSON数组格式返回：
["标签1", "标签2", "标签3"]
标签应该涵盖：主体、场景、情绪、颜色、季节等维度。
只返回JSON数组，不要其他内容。`

	resp, err := v.callVisionAPI(ctx, imageData, prompt)
	if err != nil {
		return nil, err
	}

	var tags []string
	if err := json.Unmarshal([]byte(resp), &tags); err != nil {
		return nil, fmt.Errorf("failed to parse tags response: %w", err)
	}

	return tags, nil
}

// AnalyzeImageFromURL 从URL分析图片
func (v *VisionClient) AnalyzeImageFromURL(ctx context.Context, imageURL string) (*ImageAnalysisResult, error) {
	prompt := `请分析这张照片，以JSON格式返回以下信息：
{
  "description": "详细描述照片内容",
  "objects": ["检测到的主要物体列表"],
  "scene": "场景分类",
  "tags": ["相关标签列表"],
  "quality": 0.85,
  "ocr_text": "识别到的文字"
}
只返回JSON，不要其他内容。`

	resp, err := v.callVisionAPIWithURL(ctx, imageURL, prompt)
	if err != nil {
		return nil, err
	}

	var result ImageAnalysisResult
	if err := json.Unmarshal([]byte(resp), &result); err != nil {
		return nil, fmt.Errorf("failed to parse analysis result: %w", err)
	}

	return &result, nil
}

// ==================== 内部方法 ====================

// loadImageAsBase64 加载图片为Base64
func (v *VisionClient) loadImageAsBase64(imagePath string) (string, error) {
	data, err := os.ReadFile(imagePath)
	if err != nil {
		return "", fmt.Errorf("failed to read image file: %w", err)
	}

	return base64.StdEncoding.EncodeToString(data), nil
}

// callVisionAPI 调用Vision API（Base64图片）
func (v *VisionClient) callVisionAPI(ctx context.Context, imageBase64, prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(v.config.TimeoutSecs)*time.Second)
	defer cancel()

	resp, err := v.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:       v.config.Model,
		MaxTokens:   v.config.MaxTokens,
		Temperature: v.config.Temperature,
		Messages: []openai.ChatCompletionMessage{
			{
				Role: openai.ChatMessageRoleUser,
				MultiContent: []openai.ChatMessagePart{
					{
						Type: openai.ChatMessagePartTypeText,
						Text: prompt,
					},
					{
						Type: openai.ChatMessagePartTypeImageURL,
						ImageURL: &openai.ChatMessageImageURL{
							URL:    fmt.Sprintf("data:image/jpeg;base64,%s", imageBase64),
							Detail: openai.ImageURLDetailAuto,
						},
					},
				},
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("vision API call failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("no response from vision API")
	}

	return resp.Choices[0].Message.Content, nil
}

// callVisionAPIWithURL 调用Vision API（URL图片）
func (v *VisionClient) callVisionAPIWithURL(ctx context.Context, imageURL, prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(v.config.TimeoutSecs)*time.Second)
	defer cancel()

	resp, err := v.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:       v.config.Model,
		MaxTokens:   v.config.MaxTokens,
		Temperature: v.config.Temperature,
		Messages: []openai.ChatCompletionMessage{
			{
				Role: openai.ChatMessageRoleUser,
				MultiContent: []openai.ChatMessagePart{
					{
						Type: openai.ChatMessagePartTypeText,
						Text: prompt,
					},
					{
						Type: openai.ChatMessagePartTypeImageURL,
						ImageURL: &openai.ChatMessageImageURL{
							URL:    imageURL,
							Detail: openai.ImageURLDetailAuto,
						},
					},
				},
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("vision API call failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("no response from vision API")
	}

	return resp.Choices[0].Message.Content, nil
}

// analyzeWithPrompt 使用指定prompt分析图片
func (v *VisionClient) analyzeWithPrompt(ctx context.Context, imageBase64, prompt string) (*ImageAnalysisResult, error) {
	resp, err := v.callVisionAPI(ctx, imageBase64, prompt)
	if err != nil {
		return nil, err
	}

	// 清理markdown代码块
	resp = cleanJSONResponse(resp)

	var result ImageAnalysisResult
	if err := json.Unmarshal([]byte(resp), &result); err != nil {
		return nil, fmt.Errorf("failed to parse analysis result: %w", err)
	}

	return &result, nil
}

// cleanJSONResponse 清理响应中的markdown代码块
func cleanJSONResponse(resp string) string {
	resp = strings.TrimSpace(resp)
	// 移除 ```json ... ``` 或 ``` ... ```
	if strings.HasPrefix(resp, "```") {
		// 找到第一个换行符
		if idx := strings.Index(resp, "\n"); idx != -1 {
			resp = resp[idx+1:]
		}
		// 移除结尾的 ```
		if idx := strings.LastIndex(resp, "```"); idx != -1 {
			resp = resp[:idx]
		}
	}
	return strings.TrimSpace(resp)
}
