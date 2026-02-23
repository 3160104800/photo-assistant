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

// FaceDetectorConfig 人脸检测服务配置
type FaceDetectorConfig struct {
	BaseURL     string // InsightFace服务地址
	TimeoutSecs int
}

// DefaultFaceDetectorConfig 默认配置
func DefaultFaceDetectorConfig(baseURL string) *FaceDetectorConfig {
	return &FaceDetectorConfig{
		BaseURL:     baseURL,
		TimeoutSecs: 30,
	}
}

// FaceDetector 人脸检测客户端
type FaceDetector struct {
	httpClient *http.Client
	config     *FaceDetectorConfig
}

// NewFaceDetector 创建人脸检测客户端
func NewFaceDetector(cfg *FaceDetectorConfig) *FaceDetector {
	return &FaceDetector{
		httpClient: &http.Client{
			Timeout: time.Duration(cfg.TimeoutSecs) * time.Second,
		},
		config: cfg,
	}
}

// ==================== 数据结构 ====================

// BoundingBox 人脸边界框
type BoundingBox struct {
	X      int `json:"x"`      // 左上角X坐标
	Y      int `json:"y"`      // 左上角Y坐标
	Width  int `json:"width"`  // 宽度
	Height int `json:"height"` // 高度
}

// FaceLandmarks 人脸关键点
type FaceLandmarks struct {
	LeftEye   [2]float32 `json:"left_eye"`
	RightEye  [2]float32 `json:"right_eye"`
	Nose      [2]float32 `json:"nose"`
	LeftMouth [2]float32 `json:"left_mouth"`
	RightMouth[2]float32 `json:"right_mouth"`
}

// DetectedFace 检测到的人脸
type DetectedFace struct {
	BoundingBox BoundingBox    `json:"bounding_box"`
	Confidence  float64        `json:"confidence"`
	Embedding   []float32      `json:"embedding"`    // 512维人脸特征向量
	Landmarks   *FaceLandmarks `json:"landmarks"`    // 人脸关键点
	Age         int            `json:"age"`          // 预估年龄
	Gender      string         `json:"gender"`       // 性别: male/female
	Quality     float64        `json:"quality"`      // 人脸质量分数
}

// FaceDetectionResult 人脸检测结果
type FaceDetectionResult struct {
	Faces      []DetectedFace `json:"faces"`
	ImageWidth int            `json:"image_width"`
	ImageHeight int           `json:"image_height"`
	ProcessTime float64       `json:"process_time"` // 处理时间(秒)
}

// ==================== 人脸检测 ====================

// faceDetectionRequest 人脸检测请求
type faceDetectionRequest struct {
	Image          string `json:"image"`            // Base64编码图像
	ReturnEmbedding bool  `json:"return_embedding"` // 是否返回embedding
	ReturnLandmarks bool  `json:"return_landmarks"` // 是否返回关键点
	ReturnAttributes bool `json:"return_attributes"`// 是否返回年龄性别
	MinFaceSize    int    `json:"min_face_size"`    // 最小人脸尺寸
	MaxFaces       int    `json:"max_faces"`        // 最大检测数量
}

// DetectFaces 检测图像中的人脸
func (f *FaceDetector) DetectFaces(ctx context.Context, imagePath string) (*FaceDetectionResult, error) {
	imageData, err := os.ReadFile(imagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read image: %w", err)
	}

	return f.DetectFacesFromBytes(ctx, imageData)
}

// DetectFacesFromBytes 从字节数组检测人脸
func (f *FaceDetector) DetectFacesFromBytes(ctx context.Context, imageData []byte) (*FaceDetectionResult, error) {
	imageBase64 := base64.StdEncoding.EncodeToString(imageData)

	reqBody := faceDetectionRequest{
		Image:           imageBase64,
		ReturnEmbedding: true,
		ReturnLandmarks: true,
		ReturnAttributes: true,
		MinFaceSize:     20,
		MaxFaces:        50,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", f.config.BaseURL+"/detect", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("face detection API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("face detection API error: %s - %s", resp.Status, string(body))
	}

	var result FaceDetectionResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &result, nil
}

// DetectFacesFromURL 从URL检测人脸
func (f *FaceDetector) DetectFacesFromURL(ctx context.Context, imageURL string) (*FaceDetectionResult, error) {
	reqBody := map[string]interface{}{
		"url":              imageURL,
		"return_embedding": true,
		"return_landmarks": true,
		"return_attributes": true,
		"min_face_size":    20,
		"max_faces":        50,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", f.config.BaseURL+"/detect/url", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("face detection API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("face detection API error: %s - %s", resp.Status, string(body))
	}

	var result FaceDetectionResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &result, nil
}

// ==================== 人脸比对 ====================

// FaceCompareResult 人脸比对结果
type FaceCompareResult struct {
	Similarity float64 `json:"similarity"` // 相似度 0-1
	IsMatch    bool    `json:"is_match"`   // 是否匹配
	Threshold  float64 `json:"threshold"`  // 使用的阈值
}

// CompareFaces 比对两张人脸
func (f *FaceDetector) CompareFaces(ctx context.Context, embedding1, embedding2 []float32) (*FaceCompareResult, error) {
	reqBody := map[string]interface{}{
		"embedding1": embedding1,
		"embedding2": embedding2,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", f.config.BaseURL+"/compare", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("face compare API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("face compare API error: %s - %s", resp.Status, string(body))
	}

	var result FaceCompareResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &result, nil
}

// CompareFaceEmbeddings 本地计算人脸相似度
func CompareFaceEmbeddings(embedding1, embedding2 []float32, threshold float64) *FaceCompareResult {
	similarity := CosineSimilarity(embedding1, embedding2)

	return &FaceCompareResult{
		Similarity: float64(similarity),
		IsMatch:    float64(similarity) >= threshold,
		Threshold:  threshold,
	}
}

// ==================== 人脸搜索 ====================

// FaceSearchRequest 人脸搜索请求
type FaceSearchRequest struct {
	Embedding []float32 `json:"embedding"`
	TopK      int       `json:"top_k"`
	Threshold float64   `json:"threshold"`
}

// FaceSearchResult 人脸搜索结果
type FaceSearchResult struct {
	FaceID     string  `json:"face_id"`
	PersonID   string  `json:"person_id"`
	Similarity float64 `json:"similarity"`
}

// SearchFaces 搜索相似人脸 (需配合Milvus使用)
func (f *FaceDetector) SearchFaces(ctx context.Context, embedding []float32, topK int) ([]FaceSearchResult, error) {
	reqBody := FaceSearchRequest{
		Embedding: embedding,
		TopK:      topK,
		Threshold: 0.6,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", f.config.BaseURL+"/search", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("face search API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("face search API error: %s - %s", resp.Status, string(body))
	}

	var results []FaceSearchResult
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return results, nil
}

// ==================== 工具方法 ====================

// FilterFacesByConfidence 按置信度过滤人脸
func FilterFacesByConfidence(faces []DetectedFace, minConfidence float64) []DetectedFace {
	var filtered []DetectedFace
	for _, face := range faces {
		if face.Confidence >= minConfidence {
			filtered = append(filtered, face)
		}
	}
	return filtered
}

// FilterFacesByQuality 按质量分数过滤人脸
func FilterFacesByQuality(faces []DetectedFace, minQuality float64) []DetectedFace {
	var filtered []DetectedFace
	for _, face := range faces {
		if face.Quality >= minQuality {
			filtered = append(filtered, face)
		}
	}
	return filtered
}

// GetLargestFace 获取最大的人脸
func GetLargestFace(faces []DetectedFace) *DetectedFace {
	if len(faces) == 0 {
		return nil
	}

	var largest *DetectedFace
	var maxArea int

	for i := range faces {
		area := faces[i].BoundingBox.Width * faces[i].BoundingBox.Height
		if area > maxArea {
			maxArea = area
			largest = &faces[i]
		}
	}

	return largest
}

// HealthCheck 健康检查
func (f *FaceDetector) HealthCheck(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", f.config.BaseURL+"/health", nil)
	if err != nil {
		return err
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("service unhealthy: %s", resp.Status)
	}

	return nil
}
