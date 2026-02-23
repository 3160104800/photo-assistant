package util

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"

	"github.com/disintegration/imaging"
)

// ThumbnailSize 缩略图尺寸
type ThumbnailSize struct {
	Width  int
	Height int
	Suffix string
}

// 预定义缩略图尺寸
var (
	ThumbnailSmall  = ThumbnailSize{Width: 150, Height: 150, Suffix: "_small"}
	ThumbnailMedium = ThumbnailSize{Width: 300, Height: 300, Suffix: "_medium"}
	ThumbnailLarge  = ThumbnailSize{Width: 600, Height: 600, Suffix: "_large"}
)

// ThumbnailResult 缩略图生成结果
type ThumbnailResult struct {
	Size   ThumbnailSize
	Data   []byte
	Width  int
	Height int
}

// GenerateThumbnail 生成单个缩略图
func GenerateThumbnail(imagePath string, size ThumbnailSize) (*ThumbnailResult, error) {
	img, err := imaging.Open(imagePath, imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("failed to open image: %w", err)
	}

	return generateThumbnailFromImage(img, size)
}

// GenerateThumbnailFromReader 从Reader生成缩略图
func GenerateThumbnailFromReader(r io.Reader, size ThumbnailSize) (*ThumbnailResult, error) {
	img, err := imaging.Decode(r, imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	return generateThumbnailFromImage(img, size)
}

// GenerateThumbnailFromBytes 从字节数组生成缩略图
func GenerateThumbnailFromBytes(data []byte, size ThumbnailSize) (*ThumbnailResult, error) {
	return GenerateThumbnailFromReader(bytes.NewReader(data), size)
}

// generateThumbnailFromImage 从image.Image生成缩略图
func generateThumbnailFromImage(img image.Image, size ThumbnailSize) (*ThumbnailResult, error) {
	// 使用Fit模式，保持宽高比
	thumb := imaging.Fit(img, size.Width, size.Height, imaging.Lanczos)

	// 编码为JPEG
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: 85}); err != nil {
		return nil, fmt.Errorf("failed to encode thumbnail: %w", err)
	}

	bounds := thumb.Bounds()

	return &ThumbnailResult{
		Size:   size,
		Data:   buf.Bytes(),
		Width:  bounds.Dx(),
		Height: bounds.Dy(),
	}, nil
}

// GenerateAllThumbnails 生成所有尺寸的缩略图
func GenerateAllThumbnails(imagePath string) ([]*ThumbnailResult, error) {
	img, err := imaging.Open(imagePath, imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("failed to open image: %w", err)
	}

	sizes := []ThumbnailSize{ThumbnailSmall, ThumbnailMedium, ThumbnailLarge}
	results := make([]*ThumbnailResult, 0, len(sizes))

	for _, size := range sizes {
		result, err := generateThumbnailFromImage(img, size)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, nil
}

// GenerateAllThumbnailsFromBytes 从字节数组生成所有缩略图
func GenerateAllThumbnailsFromBytes(data []byte) ([]*ThumbnailResult, error) {
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	sizes := []ThumbnailSize{ThumbnailSmall, ThumbnailMedium, ThumbnailLarge}
	results := make([]*ThumbnailResult, 0, len(sizes))

	for _, size := range sizes {
		result, err := generateThumbnailFromImage(img, size)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, nil
}

// SaveThumbnail 保存缩略图到文件
func SaveThumbnail(result *ThumbnailResult, outputDir, baseName string) (string, error) {
	ext := filepath.Ext(baseName)
	nameWithoutExt := baseName[:len(baseName)-len(ext)]
	outputPath := filepath.Join(outputDir, nameWithoutExt+result.Size.Suffix+".jpg")

	if err := os.WriteFile(outputPath, result.Data, 0644); err != nil {
		return "", fmt.Errorf("failed to save thumbnail: %w", err)
	}

	return outputPath, nil
}

// GetImageDimensions 获取图片尺寸
func GetImageDimensions(imagePath string) (width, height int, err error) {
	img, err := imaging.Open(imagePath)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to open image: %w", err)
	}

	bounds := img.Bounds()
	return bounds.Dx(), bounds.Dy(), nil
}

// GetImageDimensionsFromBytes 从字节数组获取图片尺寸
func GetImageDimensionsFromBytes(data []byte) (width, height int, err error) {
	img, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, fmt.Errorf("failed to decode image config: %w", err)
	}
	return img.Width, img.Height, nil
}

// ResizeImage 调整图片尺寸
func ResizeImage(imagePath string, maxWidth, maxHeight int) ([]byte, error) {
	img, err := imaging.Open(imagePath, imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("failed to open image: %w", err)
	}

	resized := imaging.Fit(img, maxWidth, maxHeight, imaging.Lanczos)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: 90}); err != nil {
		return nil, fmt.Errorf("failed to encode resized image: %w", err)
	}

	return buf.Bytes(), nil
}

// CropCenter 居中裁剪为正方形
func CropCenter(imagePath string, size int) ([]byte, error) {
	img, err := imaging.Open(imagePath, imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("failed to open image: %w", err)
	}

	cropped := imaging.CropCenter(img, size, size)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, cropped, &jpeg.Options{Quality: 85}); err != nil {
		return nil, fmt.Errorf("failed to encode cropped image: %w", err)
	}

	return buf.Bytes(), nil
}
