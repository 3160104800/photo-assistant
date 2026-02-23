package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// CLIPConfig CLIP服务配置
type CLIPConfig struct {
	// HTTP API模式
	BaseURL     string
	TimeoutSecs int

	// OpenAI Embedding模式 (text-embedding-3-small)
	UseOpenAI    bool
	OpenAIKey    string
	OpenAIModel  string
}

// DefaultCLIPConfig 默认配置 (使用本地CLIP服务)
func DefaultCLIPConfig(baseURL string) *CLIPConfig {
	return &CLIPConfig{
		BaseURL:     baseURL,
		TimeoutSecs: 30,
		UseOpenAI:   false,
	}
}

// OpenAIEmbeddingConfig 使用OpenAI Embedding
func OpenAIEmbeddingConfig(apiKey string) *CLIPConfig {
	return &CLIPConfig{
		UseOpenAI:   true,
		OpenAIKey:   apiKey,
		OpenAIModel: "text-embedding-3-small",
		TimeoutSecs: 30,
	}
}

// CLIPClient CLIP Embedding客户端
type CLIPClient struct {
	httpClient *http.Client
	config     *CLIPConfig
}

// NewCLIPClient 创建CLIP客户端
func NewCLIPClient(cfg *CLIPConfig) *CLIPClient {
	return &CLIPClient{
		httpClient: &http.Client{
			Timeout: time.Duration(cfg.TimeoutSecs) * time.Second,
		},
		config: cfg,
	}
}

// ==================== 图像Embedding ====================

// CLIPImageRequest 图像Embedding请求
type CLIPImageRequest struct {
	Image string `json:"image"` // Base64编码的图像
}

// CLIPImageResponse 图像Embedding响应
type CLIPImageResponse struct {
	Embedding []float32 `json:"embedding"`
	Dim       int       `json:"dim"`
}

// GetImageEmbedding 获取图像Embedding
func (c *CLIPClient) GetImageEmbedding(ctx context.Context, imagePath string) ([]float32, error) {
	// 读取图像文件
	imageData, err := os.ReadFile(imagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read image: %w", err)
	}

	return c.GetImageEmbeddingFromBytes(ctx, imageData)
}

// GetImageEmbeddingFromBytes 从字节数组获取图像Embedding
func (c *CLIPClient) GetImageEmbeddingFromBytes(ctx context.Context, imageData []byte) ([]float32, error) {
	imageBase64 := base64.StdEncoding.EncodeToString(imageData)

	reqBody := CLIPImageRequest{
		Image: imageBase64,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.config.BaseURL+"/embed/image", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("CLIP API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("CLIP API error: %s - %s", resp.Status, string(body))
	}

	var result CLIPImageResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result.Embedding, nil
}

// GetImageEmbeddingFromURL 从URL获取图像Embedding
func (c *CLIPClient) GetImageEmbeddingFromURL(ctx context.Context, imageURL string) ([]float32, error) {
	reqBody := map[string]string{
		"url": imageURL,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.config.BaseURL+"/embed/image/url", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("CLIP API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("CLIP API error: %s - %s", resp.Status, string(body))
	}

	var result CLIPImageResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result.Embedding, nil
}

// ==================== 文本Embedding ====================

// CLIPTextRequest 文本Embedding请求
type CLIPTextRequest struct {
	Text string `json:"text"`
}

// CLIPTextResponse 文本Embedding响应
type CLIPTextResponse struct {
	Embedding []float32 `json:"embedding"`
	Dim       int       `json:"dim"`
}

// GetTextEmbedding 获取文本Embedding
func (c *CLIPClient) GetTextEmbedding(ctx context.Context, text string) ([]float32, error) {
	if c.config.UseOpenAI {
		return c.getOpenAITextEmbedding(ctx, text)
	}

	reqBody := CLIPTextRequest{
		Text: text,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.config.BaseURL+"/embed/text", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("CLIP API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("CLIP API error: %s - %s", resp.Status, string(body))
	}

	var result CLIPTextResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result.Embedding, nil
}

// ==================== OpenAI Embedding ====================

// OpenAI Embedding API请求/响应结构
type openAIEmbeddingRequest struct {
	Input string `json:"input"`
	Model string `json:"model"`
}

type openAIEmbeddingResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

// getOpenAITextEmbedding 使用OpenAI获取文本Embedding
func (c *CLIPClient) getOpenAITextEmbedding(ctx context.Context, text string) ([]float32, error) {
	reqBody := openAIEmbeddingRequest{
		Input: text,
		Model: c.config.OpenAIModel,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/embeddings", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.config.OpenAIKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("OpenAI API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("OpenAI API error: %s - %s", resp.Status, string(body))
	}

	var result openAIEmbeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(result.Data) == 0 {
		return nil, fmt.Errorf("no embedding returned")
	}

	return result.Data[0].Embedding, nil
}

// ==================== 批量操作 ====================

// 默认场景标签
var DefaultSceneLabels = []string{
	// 自然风景
	"landscape", "nature", "beach", "seaside", "mountain", "forest", "lake", "river", "ocean", "desert", "garden",
	// 城市建筑
	"city", "street", "architecture", "building", "bridge", "road", "park",
	// 室内场景
	"indoor", "outdoor", "home", "office", "restaurant", "cafe", "gym", "library", "museum", "mall",
	// 人物场景
	"portrait", "selfie", "group photo", "family", "friends", "couple",
	// 活动场景
	"wedding", "party", "concert", "sports", "travel", "vacation", "festival", "graduation",
	// 时间场景
	"sunrise", "sunset", "night", "daytime",
	// 其他
	"food", "animal", "plant", "vehicle", "artwork",
}

// 默认物体标签
var DefaultObjectLabels = []string{
	// 人物
	"person", "man", "woman", "child", "baby", "face",
	// 动物
	"dog", "cat", "bird", "fish", "horse", "cow", "sheep", "elephant", "lion", "tiger",
	// 植物
	"tree", "flower", "grass", "plant", "leaf",
	// 交通工具
	"car", "bus", "truck", "motorcycle", "bicycle", "airplane", "boat", "train",
	// 建筑物
	"building", "house", "tower", "bridge", "church", "temple",
	// 家具
	"chair", "table", "bed", "sofa", "desk", "lamp",
	// 电子设备
	"phone", "computer", "laptop", "TV", "camera",
	// 食物饮品
	"food", "fruit", "vegetable", "drink", "cake", "bread", "pizza", "coffee",
	// 日用品
	"book", "bag", "shoes", "clothes", "hat", "glasses", "watch", "umbrella",
	// 自然元素
	"sky", "cloud", "sun", "moon", "star", "water", "mountain", "rock", "sand", "snow",
}

// 默认风格标签
var DefaultStyleLabels = []string{
	"professional", "casual", "artistic", "vintage", "modern",
	"minimalist", "colorful", "black and white", "bright", "dark",
	"warm", "cold", "soft", "sharp", "blurry",
}

// ClassifyRequest 分类请求
type ClassifyRequest struct {
	Image  string   `json:"image"`
	Labels []string `json:"labels"`
	TopK   int      `json:"top_k"`
}

// ClassifyResult 分类结果
type ClassifyResult struct {
	Label string  `json:"label"`
	Score float32 `json:"score"`
}

// ClassifyResponse 分类响应
type ClassifyResponse struct {
	Results []ClassifyResult `json:"results"`
}

// ClassifyImage 图像分类
func (c *CLIPClient) ClassifyImage(ctx context.Context, imageData []byte, labels []string, topK int) ([]ClassifyResult, error) {
	imageBase64 := base64.StdEncoding.EncodeToString(imageData)

	reqBody := ClassifyRequest{
		Image:  imageBase64,
		Labels: labels,
		TopK:   topK,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.config.BaseURL+"/classify", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("CLIP classify failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("CLIP classify error: %s - %s", resp.Status, string(body))
	}

	var result ClassifyResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result.Results, nil
}

// ClassifyImageWithDefaults 使用默认标签分类
func (c *CLIPClient) ClassifyImageWithDefaults(ctx context.Context, imageData []byte) (scene string, tags []string, err error) {
	// 场景分类
	sceneResults, err := c.ClassifyImage(ctx, imageData, DefaultSceneLabels, 1)
	if err != nil {
		return "", nil, err
	}
	if len(sceneResults) > 0 {
		scene = sceneResults[0].Label
	}

	// 物体检测 - 直接取top 5（不用阈值，因为标签多时softmax分数会很低）
	objectResults, err := c.ClassifyImage(ctx, imageData, DefaultObjectLabels, 5)
	if err != nil {
		return scene, nil, err
	}
	fmt.Printf("[CLIP] Object detection results (top 5):\n")
	for _, r := range objectResults {
		fmt.Printf("  %s: %.4f\n", r.Label, r.Score)
		tags = append(tags, r.Label)
	}

	return scene, tags, nil
}

// BatchGetImageEmbeddings 批量获取图像Embedding
func (c *CLIPClient) BatchGetImageEmbeddings(ctx context.Context, imagePaths []string) ([][]float32, error) {
	embeddings := make([][]float32, len(imagePaths))

	for i, path := range imagePaths {
		embedding, err := c.GetImageEmbedding(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("failed to get embedding for %s: %w", path, err)
		}
		embeddings[i] = embedding
	}

	return embeddings, nil
}

// BatchGetTextEmbeddings 批量获取文本Embedding
func (c *CLIPClient) BatchGetTextEmbeddings(ctx context.Context, texts []string) ([][]float32, error) {
	embeddings := make([][]float32, len(texts))

	for i, text := range texts {
		embedding, err := c.GetTextEmbedding(ctx, text)
		if err != nil {
			return nil, fmt.Errorf("failed to get embedding for text %d: %w", i, err)
		}
		embeddings[i] = embedding
	}

	return embeddings, nil
}

// ==================== 相似度计算 ====================

// CosineSimilarity 计算余弦相似度
func CosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0
	}

	var dotProduct, normA, normB float32
	for i := range a {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dotProduct / (sqrt32(normA) * sqrt32(normB))
}

// sqrt32 float32平方根
func sqrt32(x float32) float32 {
	return float32(1.0 / (1.0/float64(x) + 1e-10))
}
