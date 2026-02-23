package util

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/rwcarlsen/goexif/exif"
	"github.com/rwcarlsen/goexif/mknote"
)

func init() {
	exif.RegisterParsers(mknote.All...)
}

// EXIFData EXIF元数据
type EXIFData struct {
	// 拍摄时间
	TakenAt *time.Time `json:"taken_at"`

	// 相机信息
	CameraMake  string `json:"camera_make"`
	CameraModel string `json:"camera_model"`
	LensModel   string `json:"lens_model"`

	// 拍摄参数
	FocalLength  float64 `json:"focal_length"`
	Aperture     float64 `json:"aperture"`
	ISO          int     `json:"iso"`
	ExposureTime string  `json:"exposure_time"`

	// 图像尺寸
	Width  int `json:"width"`
	Height int `json:"height"`

	// GPS信息
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Altitude  *float64 `json:"altitude"`

	// 方向
	Orientation int `json:"orientation"`
}

// ExtractEXIF 从文件路径提取EXIF信息
func ExtractEXIF(filePath string) (*EXIFData, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer f.Close()

	return ExtractEXIFFromReader(f)
}

// ExtractEXIFFromReader 从Reader提取EXIF信息
func ExtractEXIFFromReader(r io.Reader) (*EXIFData, error) {
	x, err := exif.Decode(r)
	if err != nil {
		// 没有EXIF数据不是错误
		if err == io.EOF {
			return &EXIFData{}, nil
		}
		return &EXIFData{}, nil
	}

	data := &EXIFData{}

	// 拍摄时间
	if tm, err := x.DateTime(); err == nil {
		data.TakenAt = &tm
	}

	// 相机制造商
	if tag, err := x.Get(exif.Make); err == nil {
		data.CameraMake, _ = tag.StringVal()
	}

	// 相机型号
	if tag, err := x.Get(exif.Model); err == nil {
		data.CameraModel, _ = tag.StringVal()
	}

	// 镜头型号
	if tag, err := x.Get(exif.LensModel); err == nil {
		data.LensModel, _ = tag.StringVal()
	}

	// 焦距
	if tag, err := x.Get(exif.FocalLength); err == nil {
		if rat, err := tag.Rat(0); err == nil {
			data.FocalLength = float64(rat.Num().Int64()) / float64(rat.Denom().Int64())
		}
	}

	// 光圈
	if tag, err := x.Get(exif.FNumber); err == nil {
		if rat, err := tag.Rat(0); err == nil {
			data.Aperture = float64(rat.Num().Int64()) / float64(rat.Denom().Int64())
		}
	}

	// ISO
	if tag, err := x.Get(exif.ISOSpeedRatings); err == nil {
		if iso, err := tag.Int(0); err == nil {
			data.ISO = iso
		}
	}

	// 曝光时间
	if tag, err := x.Get(exif.ExposureTime); err == nil {
		if rat, err := tag.Rat(0); err == nil {
			num := rat.Num().Int64()
			denom := rat.Denom().Int64()
			if denom == 1 {
				data.ExposureTime = fmt.Sprintf("%d s", num)
			} else {
				data.ExposureTime = fmt.Sprintf("%d/%d s", num, denom)
			}
		}
	}

	// 图像宽度
	if tag, err := x.Get(exif.PixelXDimension); err == nil {
		if w, err := tag.Int(0); err == nil {
			data.Width = w
		}
	}

	// 图像高度
	if tag, err := x.Get(exif.PixelYDimension); err == nil {
		if h, err := tag.Int(0); err == nil {
			data.Height = h
		}
	}

	// GPS信息
	if lat, lon, err := x.LatLong(); err == nil {
		data.Latitude = &lat
		data.Longitude = &lon
	}

	// 海拔
	if tag, err := x.Get(exif.GPSAltitude); err == nil {
		if rat, err := tag.Rat(0); err == nil {
			alt := float64(rat.Num().Int64()) / float64(rat.Denom().Int64())
			data.Altitude = &alt
		}
	}

	// 方向
	if tag, err := x.Get(exif.Orientation); err == nil {
		if o, err := tag.Int(0); err == nil {
			data.Orientation = o
		}
	}

	return data, nil
}

// GetMIMEType 根据文件扩展名获取MIME类型
func GetMIMEType(ext string) string {
	mimeTypes := map[string]string{
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".png":  "image/png",
		".gif":  "image/gif",
		".webp": "image/webp",
		".heic": "image/heic",
		".heif": "image/heif",
		".bmp":  "image/bmp",
		".tiff": "image/tiff",
		".tif":  "image/tiff",
	}

	if mime, ok := mimeTypes[ext]; ok {
		return mime
	}
	return "application/octet-stream"
}

// IsSupportedImageFormat 检查是否是支持的图片格式
func IsSupportedImageFormat(ext string) bool {
	supportedFormats := map[string]bool{
		".jpg":  true,
		".jpeg": true,
		".png":  true,
		".gif":  true,
		".webp": true,
		".heic": true,
		".heif": true,
		".bmp":  true,
		".tiff": true,
		".tif":  true,
	}

	return supportedFormats[ext]
}
