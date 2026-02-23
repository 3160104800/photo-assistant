package storage

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"path"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Bucket名称
const (
	PhotoBucket     = "photos"
	ThumbnailBucket = "thumbnails"
)

// MinIOConfig MinIO配置
type MinIOConfig struct {
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	UseSSL          bool
	Region          string
}

// MinIOClient MinIO客户端封装
type MinIOClient struct {
	client *minio.Client
	config *MinIOConfig
}

// NewMinIOClient 创建MinIO客户端
func NewMinIOClient(cfg *MinIOConfig) (*MinIOClient, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create minio client: %w", err)
	}

	return &MinIOClient{
		client: client,
		config: cfg,
	}, nil
}

// ==================== Bucket管理 ====================

// InitBuckets 初始化所有Bucket
func (m *MinIOClient) InitBuckets(ctx context.Context) error {
	buckets := []string{PhotoBucket, ThumbnailBucket}

	for _, bucket := range buckets {
		exists, err := m.client.BucketExists(ctx, bucket)
		if err != nil {
			return fmt.Errorf("failed to check bucket %s: %w", bucket, err)
		}

		if !exists {
			if err := m.client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{
				Region: m.config.Region,
			}); err != nil {
				return fmt.Errorf("failed to create bucket %s: %w", bucket, err)
			}
		}
	}

	return nil
}

// ==================== 照片存储 ====================

// UploadPhoto 上传照片
func (m *MinIOClient) UploadPhoto(ctx context.Context, objectName string, reader io.Reader, size int64, contentType string) error {
	_, err := m.client.PutObject(ctx, PhotoBucket, objectName, reader, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	return err
}

// UploadPhotoFromFile 从文件上传照片
func (m *MinIOClient) UploadPhotoFromFile(ctx context.Context, objectName, filePath string) error {
	_, err := m.client.FPutObject(ctx, PhotoBucket, objectName, filePath, minio.PutObjectOptions{})
	return err
}

// GetPhoto 获取照片
func (m *MinIOClient) GetPhoto(ctx context.Context, objectName string) (io.ReadCloser, error) {
	obj, err := m.client.GetObject(ctx, PhotoBucket, objectName, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	return obj, nil
}

// GetPhotoURL 获取照片预签名URL
func (m *MinIOClient) GetPhotoURL(ctx context.Context, objectName string, expires time.Duration) (string, error) {
	reqParams := make(url.Values)
	presignedURL, err := m.client.PresignedGetObject(ctx, PhotoBucket, objectName, expires, reqParams)
	if err != nil {
		return "", err
	}
	return presignedURL.String(), nil
}

// DeletePhoto 删除照片
func (m *MinIOClient) DeletePhoto(ctx context.Context, objectName string) error {
	return m.client.RemoveObject(ctx, PhotoBucket, objectName, minio.RemoveObjectOptions{})
}

// PhotoExists 检查照片是否存在
func (m *MinIOClient) PhotoExists(ctx context.Context, objectName string) (bool, error) {
	_, err := m.client.StatObject(ctx, PhotoBucket, objectName, minio.StatObjectOptions{})
	if err != nil {
		errResponse := minio.ToErrorResponse(err)
		if errResponse.Code == "NoSuchKey" {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// ==================== 缩略图存储 ====================

// UploadThumbnail 上传缩略图
func (m *MinIOClient) UploadThumbnail(ctx context.Context, objectName string, reader io.Reader, size int64, contentType string) error {
	_, err := m.client.PutObject(ctx, ThumbnailBucket, objectName, reader, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	return err
}

// GetThumbnail 获取缩略图
func (m *MinIOClient) GetThumbnail(ctx context.Context, objectName string) (io.ReadCloser, error) {
	obj, err := m.client.GetObject(ctx, ThumbnailBucket, objectName, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	return obj, nil
}

// GetThumbnailURL 获取缩略图预签名URL
func (m *MinIOClient) GetThumbnailURL(ctx context.Context, objectName string, expires time.Duration) (string, error) {
	reqParams := make(url.Values)
	presignedURL, err := m.client.PresignedGetObject(ctx, ThumbnailBucket, objectName, expires, reqParams)
	if err != nil {
		return "", err
	}
	return presignedURL.String(), nil
}

// DeleteThumbnail 删除缩略图
func (m *MinIOClient) DeleteThumbnail(ctx context.Context, objectName string) error {
	return m.client.RemoveObject(ctx, ThumbnailBucket, objectName, minio.RemoveObjectOptions{})
}

// ==================== 批量操作 ====================

// DeletePhotoWithThumbnail 删除照片及其缩略图
func (m *MinIOClient) DeletePhotoWithThumbnail(ctx context.Context, objectName string) error {
	// 删除原图
	if err := m.DeletePhoto(ctx, objectName); err != nil {
		return err
	}

	// 删除缩略图（忽略不存在的错误）
	_ = m.DeleteThumbnail(ctx, objectName)

	return nil
}

// ListPhotos 列出照片
func (m *MinIOClient) ListPhotos(ctx context.Context, prefix string) ([]string, error) {
	var objects []string

	objectCh := m.client.ListObjects(ctx, PhotoBucket, minio.ListObjectsOptions{
		Prefix:    prefix,
		Recursive: true,
	})

	for object := range objectCh {
		if object.Err != nil {
			return nil, object.Err
		}
		objects = append(objects, object.Key)
	}

	return objects, nil
}

// ==================== 工具方法 ====================

// GenerateObjectName 生成对象名称
func GenerateObjectName(photoID, ext string) string {
	// 按日期分目录存储: 2024/01/20/uuid.jpg
	now := time.Now()
	return path.Join(
		fmt.Sprintf("%d", now.Year()),
		fmt.Sprintf("%02d", now.Month()),
		fmt.Sprintf("%02d", now.Day()),
		photoID+ext,
	)
}

// GetBucketStats 获取Bucket统计信息
func (m *MinIOClient) GetBucketStats(ctx context.Context, bucketName string) (int64, int64, error) {
	var totalSize int64
	var totalCount int64

	objectCh := m.client.ListObjects(ctx, bucketName, minio.ListObjectsOptions{
		Recursive: true,
	})

	for object := range objectCh {
		if object.Err != nil {
			return 0, 0, object.Err
		}
		totalSize += object.Size
		totalCount++
	}

	return totalCount, totalSize, nil
}

// CopyObject 复制对象
func (m *MinIOClient) CopyObject(ctx context.Context, srcBucket, srcObject, dstBucket, dstObject string) error {
	src := minio.CopySrcOptions{
		Bucket: srcBucket,
		Object: srcObject,
	}
	dst := minio.CopyDestOptions{
		Bucket: dstBucket,
		Object: dstObject,
	}
	_, err := m.client.CopyObject(ctx, dst, src)
	return err
}
