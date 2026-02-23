# 照片管理AI助手 Demo 实现步骤规划

## Phase 1: 项目初始化 (Day 1)

- [ ] 创建Go项目结构 `go mod init photo-assistant`
- [ ] 初始化目录结构 (cmd, internal, pkg, api, config)
- [ ] 添加依赖: gin, gorm, go-redis, milvus-sdk-go, openai-go
- [ ] 配置文件设置 (config.yaml) - 数据库、Redis、LLM API等

```bash
mkdir -p photo-assistant/{cmd/server,internal/{handler,service,repository,model,assistant},pkg/{ai,vectordb},api,config}
cd photo-assistant && go mod init photo-assistant
```

---

## Phase 2: 数据库与存储层 (Day 2-3)

- [x] PostgreSQL数据库初始化, 执行Schema DDL
  - ✅ docker-compose.yaml - PostgreSQL 15 服务配置
  - ✅ migrations/001_init.sql - Schema DDL (7张表)
  - ✅ 表: photos, faces, persons, conversations, messages, albums, album_photos
  - ✅ 数据库连接: localhost:5432 / photo_assistant / photo_user / photo_pass
- [x] 实现 Photo Repository (CRUD + 查询方法)
  - ✅ internal/model/photo.go - Photo数据模型
  - ✅ internal/repository/photo_repo.go - CRUD + 搜索 + 统计方法
  - ✅ 支持: 时间、地点、场景、标签、相机筛选
- [x] 实现 Face Repository
  - ✅ internal/model/face.go - Face/Person/BoundingBox模型
  - ✅ internal/repository/face_repo.go - CRUD + 人物关联 + 统计方法
- [x] 实现 Person Repository
  - ✅ internal/repository/person_repo.go - CRUD + 搜索 + 合并 + 统计
- [x] 实现 Conversation Repository
  - ✅ internal/model/conversation.go - Conversation/Message模型
  - ✅ internal/repository/conversation_repo.go - 会话+消息 CRUD + Token统计
- [x] Milvus向量数据库初始化, 创建Collection
  - ✅ docker-compose.yaml - Milvus单机版 + etcd + minio
  - ✅ pkg/vectordb/milvus_client.go - 照片/人脸向量操作
- [x] MinIO/S3对象存储配置
  - ✅ pkg/storage/minio_client.go - 照片/缩略图存储 (minioadmin/minioadmin)
  - ✅ docker-compose.yaml - Redis缓存服务

---

## Phase 3: 图像分析服务 (Day 4-5)

- [x] 封装OpenAI GPT-4 Vision API调用
  - ✅ pkg/ai/config.go - OpenAI配置 + 分析结果结构
  - ✅ pkg/ai/vision_client.go - Vision客户端封装
- [x] 实现照片描述生成 (GenerateDescription)
  - ✅ 已在 VisionClient 中实现
- [x] 实现物体检测 (DetectObjects)
  - ✅ 已在 VisionClient 中实现
- [x] 实现场景分类 (ClassifyScene)
  - ✅ 已在 VisionClient 中实现
- [x] 实现质量评估 (AssessQuality)
  - ✅ 已在 VisionClient 中实现
- [x] 集成CLIP模型生成图像Embedding
  - ✅ pkg/ai/clip_client.go - CLIP客户端封装
  - ✅ 支持本地CLIP服务 + OpenAI Embedding
  - ✅ services/clip/ - 本地CLIP服务 (FastAPI + transformers)
  - ✅ Dockerfile + docker-compose.yaml 配置
  - ✅ 模型: openai/clip-vit-base-patch32 (512维向量)
  - ✅ API: /embed/image, /embed/text, /embed/image/url, /classify, /health
  - ✅ 本地运行: cd services/clip && source venv/bin/activate && python main.py (8100端口)
- [x] 实现CLIP零样本分类（替代LLM做标签分类）
  - ✅ services/clip/main.py - /classify 接口
  - ✅ pkg/ai/clip_client.go - ClassifyImage/ClassifyImageWithDefaults
  - ✅ 默认标签集: 40+场景标签, 60+物体标签, 15风格标签
  - ✅ 上传时自动识别场景(scene)和物体标签(tags)
- [x] 实现人脸检测服务
  - ✅ pkg/ai/face_detector.go - InsightFace客户端封装
  - ✅ 人脸检测/比对/搜索/属性识别
  - ✅ services/insightface/ - 本地InsightFace服务 (FastAPI + buffalo_l模型)
  - ✅ Dockerfile + docker-compose.yaml 配置
  - ✅ API: /detect (512维embedding+年龄性别), /compare, /health
  - ✅ 本地运行: docker-compose up insightface (8200端口)
  - ✅ 人脸聚类: photo_processor.go - matchOrCreatePerson (相似度>0.6关联Person)
- [x] 实现OCR服务
  - ✅ 已在 VisionClient.ExtractOCR 中实现 (使用GPT-4V)

---

## Phase 4: 照片上传与处理Pipeline (Day 6-7)

- [x] 实现照片上传API `/api/v1/photos/upload`
  - ✅ internal/handler/photo_handler.go - Upload/List/Get/Delete
- [x] 实现EXIF信息提取 (rwcarlsen/goexif)
  - ✅ pkg/util/exif.go - 拍摄时间/相机/GPS/参数
- [x] 实现缩略图生成 (disintegration/imaging)
  - ✅ pkg/util/thumbnail.go - 小/中/大三种尺寸
- [x] 实现PhotoProcessor完整处理流程
  - ✅ internal/processor/photo_processor.go - EXIF+缩略图+AI分析+向量入库
- [x] 同步处理模式 (Demo用)
- [x] 向量入库逻辑
  - ✅ CLIP Embedding -> Milvus photo_embeddings
  - ✅ Face Embedding -> Milvus face_embeddings
- [x] HTTP Server入口
  - ✅ cmd/server/main.go - Gin+GORM+MinIO+Milvus

---

## Phase 5: 检索服务 (Day 8-9)

- [x] 实现结构化查询 (时间、地点、场景、标签筛选)
  - ✅ GET /api/v1/photos - 支持多条件筛选
  - ✅ 参数: scene, tag, city, province, camera_make, camera_model, status, start_time, end_time
  - ✅ PostgreSQL数组查询: tags @> '{tag}'::text[]
- [x] 实现语义向量检索 (Milvus相似度搜索)
  - ✅ pkg/vectordb/milvus_client.go - SearchSimilarPhotos
- [x] 实现相似照片搜索（以图搜图）
  - ✅ POST /api/v1/photos/search - 上传图片返回相似照片
  - ✅ internal/processor/photo_processor.go - SearchSimilarPhotos
  - ✅ 返回: 照片列表 + L2距离分数
- [x] 实现混合检索与结果融合
  - ✅ internal/service/photo_search.go - PhotoSearchService
  - ✅ POST /api/v1/search/hybrid - 混合检索（向量+结构化）
  - ✅ GET /api/v1/search/text - 纯文本语义搜索
  - ✅ 支持权重配置: vector_weight, filter_weight
- [x] 实现人物照片聚合
  - ✅ internal/service/photo_search.go - GetPhotosByPerson/GetAllPersonsWithPhotos
  - ✅ GET /api/v1/persons - 获取所有人物及照片统计
  - ✅ GET /api/v1/persons/:id/photos - 获取指定人物的照片
  - ✅ internal/handler/search_handler.go - SearchHandler

---

## Phase 6: 统计分析服务 (Day 10)

- [x] 实现概览统计 (GetOverview)
  - ✅ internal/service/statistics.go - StatisticsService
  - ✅ GET /api/v1/stats/overview - 照片总数/存储大小/时间范围/处理状态
- [x] 实现时间线统计 (按天/周/月/年)
  - ✅ GET /api/v1/stats/timeline?group_by=month
  - ✅ 支持: day/week/month/year 分组
  - ✅ 支持: start_time/end_time 时间范围筛选
- [x] 实现地点统计
  - ✅ GET /api/v1/stats/locations/cities - 城市统计
  - ✅ GET /api/v1/stats/locations/provinces - 省份统计
  - ✅ GET /api/v1/stats/locations/countries - 国家统计
- [x] 实现人物统计
  - ✅ GET /api/v1/stats/persons - 人物照片数分布
- [x] 实现相机/场景统计
  - ✅ GET /api/v1/stats/cameras/makes - 相机品牌统计
  - ✅ GET /api/v1/stats/cameras/models - 相机型号统计
  - ✅ GET /api/v1/stats/scenes - 场景统计
  - ✅ GET /api/v1/stats/tags - 标签统计
  - ✅ internal/handler/statistics_handler.go - Handler

---

## Phase 7: AI助手核心 (Day 11-13)

- [x] 封装LLM Client (支持Function Calling)
  - ✅ pkg/ai/llm_client.go - Azure OpenAI Responses API客户端
  - ✅ 支持Chat/ChatStream流式响应
  - ✅ 端点: gpt4-translate-service.openai.azure.com
  - ✅ 模型: gpt-5.2
- [x] 定义Tools工具集
  - ✅ internal/assistant/tools.go
  - ✅ search_photos - 搜索照片(语义+结构化)
  - ✅ get_statistics - 获取统计信息
  - ✅ get_person_photos - 获取人物照片
  - ✅ list_persons - 列出所有人物
  - ✅ count_photos - 统计照片数量
  - ✅ get_timeline - 获取时间线
- [x] 实现工具执行分发逻辑 (executeTools)
  - ✅ internal/assistant/executor.go - ToolExecutor
  - ✅ 调用PhotoSearchService/StatisticsService
- [x] 实现对话上下文管理
  - ✅ sync.Map存储会话历史
  - ✅ 限制历史长度(20条)
- [x] 实现PhotoAssistant.Chat主流程
  - ✅ internal/assistant/assistant.go
  - ✅ 多轮工具调用(最多5轮)
  - ✅ 自动持久化到数据库
- [x] 实现流式响应 (ChatStream)
  - ✅ SSE流式输出支持

---

## Phase 8: API层 (Day 14-15)

- [x] 实现 `POST /api/v1/assistant/chat` 对话接口
  - ✅ internal/handler/assistant_handler.go - Chat接口
- [x] 实现 `POST /api/v1/assistant/chat/stream` SSE流式接口
  - ✅ internal/handler/assistant_handler.go - ChatStream接口
  - ✅ SSE响应格式: event:message/done/error, data:content
- [x] 实现 `GET /api/v1/assistant/sessions` 会话列表
  - ✅ internal/handler/assistant_handler.go - ListSessions接口
  - ✅ 支持分页: limit/offset参数
- [x] 实现 WebSocket `/ws/assistant` 实时对话
  - ✅ internal/handler/assistant_handler.go - WebSocketChat
  - ✅ 支持: chat/clear消息类型
  - ✅ 依赖: github.com/gorilla/websocket
- [ ] JWT认证中间件 (跳过)
- [ ] 请求限流中间件 (跳过)

---

## Phase 9: 测试与联调 (Day 16-17)

- [ ] 上传10-20张测试照片
- [ ] 验证照片分析结果正确性
- [ ] 测试各类查询场景
- [ ] 测试AI对话多轮交互
- [ ] 修复Bug

---

## Phase 10: Demo演示准备 (Day 18)

- [ ] 准备演示数据集 (50-100张照片)
- [ ] 准备典型对话示例脚本
- [ ] 启动本地Docker Compose环境
- [ ] 端到端演示验证

---

## 关键依赖清单

```go
// go.mod 核心依赖
require (
    github.com/gin-gonic/gin v1.9.1
    gorm.io/gorm v1.25.5
    gorm.io/driver/postgres v1.5.4
    github.com/redis/go-redis/v9 v9.3.0
    github.com/milvus-io/milvus-sdk-go/v2 v2.3.0
    github.com/sashabaranov/go-openai v1.17.9
    github.com/gorilla/websocket v1.5.1
    github.com/spf13/viper v1.18.1
    github.com/rwcarlsen/goexif v0.0.0-20190401172101-9e8deecbddbd
    github.com/disintegration/imaging v1.6.2
    github.com/golang-jwt/jwt/v5 v5.2.0
)
```

---

## 项目目录结构

```
photo-assistant/
├── cmd/
│   └── server/
│       └── main.go              # 程序入口
├── internal/
│   ├── handler/                  # HTTP处理器
│   │   ├── photo_handler.go
│   │   ├── assistant_handler.go
│   │   └── websocket_handler.go
│   ├── service/                  # 业务服务
│   │   ├── image_analysis.go
│   │   ├── photo_search.go
│   │   └── statistics.go
│   ├── repository/               # 数据访问层
│   │   ├── photo_repo.go
│   │   ├── face_repo.go
│   │   └── conversation_repo.go
│   ├── model/                    # 数据模型
│   │   ├── photo.go
│   │   ├── face.go
│   │   └── message.go
│   ├── assistant/                # AI助手核心
│   │   ├── assistant.go
│   │   ├── intent.go
│   │   └── tools.go
│   └── processor/                # 照片处理Pipeline
│       └── photo_processor.go
├── pkg/
│   ├── ai/                       # AI封装
│   │   ├── llm_client.go
│   │   └── vision_client.go
│   └── vectordb/                 # 向量数据库封装
│       └── milvus_client.go
├── api/
│   └── openapi.yaml              # API文档
├── config/
│   └── config.yaml               # 配置文件
├── migrations/                   # 数据库迁移
│   └── 001_init.sql
├── docker-compose.yaml           # 本地开发环境
├── Dockerfile
├── Makefile
└── go.mod
```

---

## 进度追踪

| Phase | 状态 | 开始日期 | 完成日期 | 备注 |
|-------|------|---------|---------|------|
| Phase 1 | ⬜ 待开始 | - | - | |
| Phase 2 | ✅ 已完成 | 2026-01-19 | 2026-01-20 | 数据库+向量库+对象存储 |
| Phase 3 | ✅ 已完成 | 2026-01-20 | 2026-01-20 | Vision+CLIP+人脸检测 |
| Phase 4 | ✅ 已完成 | 2026-01-20 | 2026-01-20 | 上传+EXIF+缩略图+处理流程 |
| Phase 5 | ✅ 已完成 | 2026-01-23 | 2026-01-25 | 结构化查询+混合检索+人物聚合 |
| Phase 6 | ✅ 已完成 | 2026-01-26 | 2026-01-26 | 统计分析服务全部接口 |
| Phase 7 | ✅ 已完成 | 2026-01-26 | 2026-01-26 | AI助手核心+工具执行+流式响应 |
| Phase 8 | ✅ 已完成 | 2026-01-26 | 2026-01-26 | 对话API+SSE+WebSocket |
| Phase 9 | ⬜ 待开始 | - | - | |
| Phase 10 | ⬜ 待开始 | - | - | |
