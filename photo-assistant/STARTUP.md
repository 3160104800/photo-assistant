# Photo Assistant 启动指南

## 服务架构

```
┌─────────────────────────────────────────────────────────────┐
│                    Go Server (:8080)                        │
│              go run cmd/server/main.go                      │
└─────────────────────────────────────────────────────────────┘
        │              │              │              │
        ▼              ▼              ▼              ▼
┌──────────┐   ┌──────────┐   ┌──────────┐   ┌──────────┐
│PostgreSQL│   │  MinIO   │   │  Milvus  │   │  Redis   │
│  :5432   │   │:9000/9001│   │  :19530  │   │  :6379   │
└──────────┘   └──────────┘   └──────────┘   └──────────┘
                                    │
                              ┌─────┴─────┐
                              ▼           ▼
                         ┌────────┐  ┌────────┐
                         │  etcd  │  │ minio  │
                         │ :2379  │  │(内部)  │
                         └────────┘  └────────┘
        │              │
        ▼              ▼
┌──────────────┐  ┌──────────────┐
│ CLIP Service │  │ InsightFace  │
│    :8100     │  │    :8200     │
└──────────────┘  └──────────────┘
```

## 快速启动 (推荐)

```bash
# 1. 启动基础服务
docker-compose up -d postgres minio etcd milvus redis insightface

# 2. 等待服务就绪 (约30秒)
sleep 30

# 3. 启动CLIP服务 (本地Python)
cd services/clip
source venv/bin/activate
python main.py &
cd ../..

# 4. 启动InsightFace (可选，用Docker)
docker-compose up -d insightface

# 5. 启动Go服务
go run cmd/server/main.go
```

## 分步启动详解

### Step 1: 启动基础设施服务

```bash
docker-compose up -d postgres minio etcd milvus redis
```

**验证服务状态:**
```bash
docker-compose ps
```

预期输出所有服务状态为 `Up` 或 `healthy`

### Step 2: 等待Milvus初始化

Milvus依赖etcd和minio，需要等待它们完全启动。

```bash
# 检查Milvus健康状态
curl http://localhost:9091/healthz
```

预期返回: `{"status":"ok"}`

### Step 3: 启动CLIP服务

**方式一: 本地Python启动 (推荐)**
```bash
cd services/clip
source venv/bin/activate
python main.py
```
监听端口: 8000 (映射到8100则修改CLIP_SERVICE_URL)

**方式二: Docker启动**
```bash
docker-compose up -d clip
```

**首次启动说明:**
- 首次构建需要下载模型 (~400MB)
- 启动时间约60-90秒
- 内存占用约4-8GB

**验证:**
```bash
curl http://localhost:8100/health
```

预期返回: `{"status":"healthy","model":"openai/clip-vit-base-patch32"}`

### Step 4: 启动InsightFace服务 (可选)

```bash
docker-compose up -d insightface
```

**首次启动说明:**
- 首次构建需要下载buffalo_l模型 (~500MB)
- 启动时间约90-120秒
- 内存占用约2-4GB

**验证:**
```bash
curl http://localhost:8200/health
```

预期返回: `{"status":"healthy","model_loaded":true}`

### Step 5: 启动Go主服务

```bash
go run cmd/server/main.go
```

**预期日志:**
```
Connected to PostgreSQL
Connected to MinIO
Connected to Milvus
EnableVision: true
EnableCLIP: true, URL: http://localhost:8100
EnableFace: true, URL: http://localhost:8200
Server starting on :8080
```

## 端口清单

| 服务 | 端口 | 说明 |
|------|------|------|
| Go Server | 8080 | 主API服务 |
| PostgreSQL | 5432 | 关系数据库 |
| MinIO API | 9000 | 对象存储API |
| MinIO Console | 9001 | 对象存储Web控制台 |
| Milvus | 19530 | 向量数据库 |
| Milvus Health | 9091 | Milvus健康检查 |
| Redis | 6379 | 缓存 |
| CLIP | 8100 | 图像向量化服务 |
| InsightFace | 8200 | 人脸检测服务 |

## 环境变量

Go服务支持以下环境变量自定义配置:

```bash
# 数据库
DATABASE_DSN="host=localhost port=5432 user=photo_user password=photo_pass dbname=photo_assistant sslmode=disable"

# 对象存储
MINIO_ENDPOINT="localhost:9000"
MINIO_ACCESS_KEY="minioadmin"
MINIO_SECRET_KEY="minioadmin"

# 向量数据库
MILVUS_ADDR="localhost:19530"

# AI服务
CLIP_SERVICE_URL="http://localhost:8100"
FACE_SERVICE_URL="http://localhost:8200"

# 功能开关
ENABLE_VISION="true"   # GPT-4V图像分析
ENABLE_CLIP="true"     # CLIP向量化
ENABLE_FACE="true"     # 人脸检测
```

## 停止服务

```bash
# 停止Go服务: Ctrl+C

# 停止Docker服务
docker-compose down

# 停止并删除数据卷 (慎用!)
docker-compose down -v
```

## 常见问题

### Q: Milvus启动失败
确保etcd和minio先启动完成:
```bash
docker-compose up -d etcd minio
sleep 15
docker-compose up -d milvus
```

### Q: CLIP服务内存不足
本地Python启动 (推荐):
```bash
cd services/clip
source venv/bin/activate
python main.py  # 监听8000端口
```

然后修改环境变量:
```bash
CLIP_SERVICE_URL="http://localhost:8000" go run cmd/server/main.go
```

### Q: 如何只启动部分功能
通过环境变量禁用不需要的功能:
```bash
ENABLE_FACE=false go run cmd/server/main.go
```

## MinIO Web控制台

访问 http://localhost:9001
- 用户名: minioadmin
- 密码: minioadmin
