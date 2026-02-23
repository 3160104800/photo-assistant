package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"photo-assistant/internal/assistant"
	"photo-assistant/internal/handler"
	"photo-assistant/internal/processor"
	"photo-assistant/internal/repository"
	"photo-assistant/internal/service"
	"photo-assistant/pkg/ai"
	"photo-assistant/pkg/storage"
	"photo-assistant/pkg/vectordb"
)

// Config 应用配置
type Config struct {
	// Server
	ServerAddr string

	// Database
	DatabaseDSN string

	// MinIO
	MinIOEndpoint  string
	MinIOAccessKey string
	MinIOSecretKey string
	MinIOUseSSL    bool

	// Milvus
	MilvusAddr string

	// AI Services
	OpenAIKey      string
	OpenAIBaseURL  string
	CLIPServiceURL string
	FaceServiceURL string

	// Feature Flags
	EnableVision bool
	EnableCLIP   bool
	EnableFace   bool
}

// LoadConfig 加载配置
func LoadConfig() *Config {
	return &Config{
		ServerAddr: getEnv("SERVER_ADDR", ":8080"),

		DatabaseDSN: getEnv("DATABASE_DSN", "host=localhost port=5432 user=photo_user password=photo_pass dbname=photo_assistant sslmode=disable"),

		MinIOEndpoint:  getEnv("MINIO_ENDPOINT", "localhost:9000"),
		MinIOAccessKey: getEnv("MINIO_ACCESS_KEY", "minioadmin"),
		MinIOSecretKey: getEnv("MINIO_SECRET_KEY", "minioadmin"),
		MinIOUseSSL:    getEnv("MINIO_USE_SSL", "false") == "true",

		MilvusAddr: getEnv("MILVUS_ADDR", "localhost:19530"),

		OpenAIKey:      "xxx",
		OpenAIBaseURL:  getEnv("OPENAI_BASE_URL", ""),
		CLIPServiceURL: getEnv("CLIP_SERVICE_URL", "http://localhost:8100"),
		FaceServiceURL: getEnv("FACE_SERVICE_URL", "http://localhost:8200"),

		EnableVision: getEnv("ENABLE_VISION", "true") == "true",
		EnableCLIP:   getEnv("ENABLE_CLIP", "true") == "true",
		EnableFace:   getEnv("ENABLE_FACE", "true") == "true",
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func main() {
	// 加载配置
	cfg := LoadConfig()

	// 连接数据库
	db, err := gorm.Open(postgres.Open(cfg.DatabaseDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	log.Println("Connected to PostgreSQL")

	// 连接MinIO
	minioCfg := &storage.MinIOConfig{
		Endpoint:        cfg.MinIOEndpoint,
		AccessKeyID:     cfg.MinIOAccessKey,
		SecretAccessKey: cfg.MinIOSecretKey,
		UseSSL:          cfg.MinIOUseSSL,
	}
	minioClient, err := storage.NewMinIOClient(minioCfg)
	if err != nil {
		log.Fatalf("Failed to connect to MinIO: %v", err)
	}
	// 初始化Bucket
	if err := minioClient.InitBuckets(context.Background()); err != nil {
		log.Printf("Warning: Failed to init MinIO buckets: %v", err)
	}
	log.Println("Connected to MinIO")

	// 连接Milvus
	milvusCfg := &vectordb.MilvusConfig{
		Address: cfg.MilvusAddr,
	}
	milvusClient, err := vectordb.NewMilvusClient(milvusCfg)
	if err != nil {
		log.Printf("Warning: Failed to connect to Milvus: %v", err)
		milvusClient = nil
	} else {
		// 初始化Collection
		if err := milvusClient.InitCollections(context.Background()); err != nil {
			log.Printf("Warning: Failed to init Milvus collections: %v", err)
		}
		log.Println("Connected to Milvus")
	}

	// 初始化Repository
	photoRepo := repository.NewPhotoRepository(db)
	faceRepo := repository.NewFaceRepository(db)
	personRepo := repository.NewPersonRepository(db)
	convRepo := repository.NewConversationRepository(db)

	// 打印配置信息（调试用）
	if cfg.OpenAIKey != "" {
		masked := cfg.OpenAIKey[:8] + "..." + cfg.OpenAIKey[len(cfg.OpenAIKey)-4:]
		log.Printf("OpenAI API Key: %s", masked)
	} else {
		log.Println("OpenAI API Key: not set")
	}
	log.Printf("EnableVision: %v", cfg.EnableVision)
	log.Printf("EnableCLIP: %v, URL: %s", cfg.EnableCLIP, cfg.CLIPServiceURL)
	log.Printf("EnableFace: %v, URL: %s", cfg.EnableFace, cfg.FaceServiceURL)

	// 初始化Processor
	procCfg := &processor.ProcessorConfig{
		OpenAIKey:      cfg.OpenAIKey,
		OpenAIBaseURL:  cfg.OpenAIBaseURL,
		CLIPServiceURL: cfg.CLIPServiceURL,
		FaceServiceURL: cfg.FaceServiceURL,
		EnableVision:   cfg.EnableVision,
		EnableCLIP:     cfg.EnableCLIP,
		EnableFace:     cfg.EnableFace,
	}
	photoProcessor := processor.NewPhotoProcessor(procCfg, photoRepo, faceRepo, personRepo, minioClient, milvusClient)

	// 初始化Gin
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// 初始化CLIP客户端（用于搜索服务）
	var clipClient *ai.CLIPClient
	if cfg.EnableCLIP && cfg.CLIPServiceURL != "" {
		clipClient = ai.NewCLIPClient(ai.DefaultCLIPConfig(cfg.CLIPServiceURL))
	}

	// 初始化搜索服务
	searchService := service.NewPhotoSearchService(photoRepo, faceRepo, personRepo, clipClient, milvusClient, minioClient)

	// 初始化统计服务
	statsService := service.NewStatisticsService(photoRepo, faceRepo, personRepo)

	// 初始化LLM客户端和AI助手
	llmClient := ai.NewLLMClient()
	toolExecutor := assistant.NewToolExecutor(photoRepo, personRepo, searchService, statsService)
	photoAssistant := assistant.NewPhotoAssistant(llmClient, toolExecutor, convRepo)

	// API路由
	api := r.Group("/api/v1")
	{
		// 照片相关
		photoHandler := handler.NewPhotoHandler(photoProcessor, photoRepo)
		photoHandler.RegisterRoutes(api)

		// 搜索相关
		searchHandler := handler.NewSearchHandler(searchService)
		searchHandler.RegisterRoutes(api)

		// 统计相关
		statsHandler := handler.NewStatisticsHandler(statsService)
		statsHandler.RegisterRoutes(api)

		// AI助手相关
		assistantHandler := handler.NewAssistantHandler(photoAssistant, convRepo)
		assistantHandler.RegisterRoutes(api)
	}

	// 注册WebSocket路由（在根路由）
	assistantHandler := handler.NewAssistantHandler(photoAssistant, convRepo)
	assistantHandler.RegisterWebSocket(r)

	// 静态文件服务（前端页面）
	r.Static("/static", "./static")
	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/static/index.html")
	})

	// 启动服务
	srv := &http.Server{
		Addr:    cfg.ServerAddr,
		Handler: r,
	}

	go func() {
		log.Printf("Server starting on %s", cfg.ServerAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	// 优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	// 关闭连接
	if milvusClient != nil {
		_ = milvusClient.Close()
	}

	log.Println("Server exited")
}
