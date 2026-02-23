-- Photo Assistant Database Schema
-- Version: 001
-- Description: Initial database schema

-- 启用UUID扩展
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- ============================================
-- 人物表 (persons)
-- ============================================
CREATE TABLE persons (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(100) NOT NULL,
    avatar_url TEXT,
    relation VARCHAR(50),  -- 关系：family, friend, colleague等
    notes TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_persons_name ON persons(name);

COMMENT ON TABLE persons IS '人物信息表';
COMMENT ON COLUMN persons.name IS '人物名称';
COMMENT ON COLUMN persons.avatar_url IS '头像URL';
COMMENT ON COLUMN persons.relation IS '与用户的关系';

-- ============================================
-- 照片表 (photos)
-- ============================================
CREATE TABLE photos (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    file_path TEXT NOT NULL,
    file_name VARCHAR(255) NOT NULL,
    file_size BIGINT,
    file_hash VARCHAR(64),  -- SHA256哈希，用于去重
    mime_type VARCHAR(50),
    width INT,
    height INT,
    
    -- EXIF元数据
    taken_at TIMESTAMP WITH TIME ZONE,
    camera_make VARCHAR(100),
    camera_model VARCHAR(100),
    lens_model VARCHAR(100),
    focal_length DECIMAL(10,2),
    aperture DECIMAL(5,2),
    shutter_speed VARCHAR(20),
    iso INT,
    
    -- 地理位置
    latitude DECIMAL(10,8),
    longitude DECIMAL(11,8),
    altitude DECIMAL(10,2),
    location_name VARCHAR(255),
    city VARCHAR(100),
    province VARCHAR(100),
    country VARCHAR(100),
    
    -- AI分析结果
    description TEXT,               -- GPT-4V生成的描述
    objects JSONB,                  -- 检测到的物体列表
    scene VARCHAR(100),             -- 场景分类
    tags TEXT[],                    -- 标签数组
    quality_score DECIMAL(3,2),     -- 质量评分 0-1
    ocr_text TEXT,                  -- OCR识别的文字
    
    -- 缩略图
    thumbnail_path TEXT,
    
    -- 向量ID (Milvus)
    vector_id VARCHAR(100),
    
    -- 状态
    status VARCHAR(20) DEFAULT 'pending',  -- pending, processing, completed, failed
    process_error TEXT,
    
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_photos_taken_at ON photos(taken_at);
CREATE INDEX idx_photos_location ON photos(city, province, country);
CREATE INDEX idx_photos_scene ON photos(scene);
CREATE INDEX idx_photos_status ON photos(status);
CREATE INDEX idx_photos_file_hash ON photos(file_hash);
CREATE INDEX idx_photos_tags ON photos USING GIN(tags);
CREATE INDEX idx_photos_objects ON photos USING GIN(objects);

COMMENT ON TABLE photos IS '照片信息表';
COMMENT ON COLUMN photos.file_hash IS 'SHA256文件哈希，用于去重';
COMMENT ON COLUMN photos.description IS 'AI生成的照片描述';
COMMENT ON COLUMN photos.vector_id IS 'Milvus向量数据库中的ID';

-- ============================================
-- 人脸表 (faces)
-- ============================================
CREATE TABLE faces (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    photo_id UUID NOT NULL REFERENCES photos(id) ON DELETE CASCADE,
    person_id UUID REFERENCES persons(id) ON DELETE SET NULL,
    
    -- 人脸位置 (bounding box)
    bbox_x INT NOT NULL,
    bbox_y INT NOT NULL,
    bbox_width INT NOT NULL,
    bbox_height INT NOT NULL,
    
    -- 人脸特征
    embedding BYTEA,                -- 人脸特征向量(二进制存储)
    confidence DECIMAL(5,4),        -- 检测置信度
    
    -- 人脸属性
    age_estimate INT,
    gender VARCHAR(10),
    emotion VARCHAR(20),
    
    -- 向量ID (Milvus)
    vector_id VARCHAR(100),
    
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_faces_photo_id ON faces(photo_id);
CREATE INDEX idx_faces_person_id ON faces(person_id);

COMMENT ON TABLE faces IS '人脸信息表';
COMMENT ON COLUMN faces.embedding IS '人脸特征向量，用于人脸识别';
COMMENT ON COLUMN faces.confidence IS '人脸检测置信度';

-- ============================================
-- 对话会话表 (conversations)
-- ============================================
CREATE TABLE conversations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id VARCHAR(100),           -- 用户标识
    title VARCHAR(255),             -- 会话标题
    summary TEXT,                   -- 会话摘要
    message_count INT DEFAULT 0,
    
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_conversations_user_id ON conversations(user_id);
CREATE INDEX idx_conversations_created_at ON conversations(created_at DESC);

COMMENT ON TABLE conversations IS 'AI助手对话会话表';

-- ============================================
-- 对话消息表 (messages)
-- ============================================
CREATE TABLE messages (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    
    role VARCHAR(20) NOT NULL,      -- user, assistant, system, tool
    content TEXT NOT NULL,
    
    -- Function Calling相关
    tool_calls JSONB,               -- 工具调用记录
    tool_call_id VARCHAR(100),      -- 工具调用ID (tool role时使用)
    
    -- 关联的照片
    photo_ids UUID[],               -- 关联的照片ID列表
    
    -- Token统计
    prompt_tokens INT,
    completion_tokens INT,
    
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_messages_conversation_id ON messages(conversation_id);
CREATE INDEX idx_messages_created_at ON messages(created_at);

COMMENT ON TABLE messages IS '对话消息表';
COMMENT ON COLUMN messages.role IS '消息角色：user/assistant/system/tool';
COMMENT ON COLUMN messages.tool_calls IS 'Function Calling的工具调用记录';

-- ============================================
-- 相册表 (albums) - 可选扩展
-- ============================================
CREATE TABLE albums (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(100) NOT NULL,
    description TEXT,
    cover_photo_id UUID REFERENCES photos(id) ON DELETE SET NULL,
    is_auto_generated BOOLEAN DEFAULT FALSE,  -- 是否AI自动生成
    
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_albums_name ON albums(name);

-- 照片-相册关联表
CREATE TABLE album_photos (
    album_id UUID NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
    photo_id UUID NOT NULL REFERENCES photos(id) ON DELETE CASCADE,
    sort_order INT DEFAULT 0,
    added_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    PRIMARY KEY (album_id, photo_id)
);

CREATE INDEX idx_album_photos_photo_id ON album_photos(photo_id);

COMMENT ON TABLE albums IS '相册表';
COMMENT ON TABLE album_photos IS '照片-相册关联表';

-- ============================================
-- 更新时间戳触发器
-- ============================================
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

CREATE TRIGGER update_persons_updated_at
    BEFORE UPDATE ON persons
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_photos_updated_at
    BEFORE UPDATE ON photos
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_conversations_updated_at
    BEFORE UPDATE ON conversations
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_albums_updated_at
    BEFORE UPDATE ON albums
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- ============================================
-- 初始化数据 (可选)
-- ============================================
-- INSERT INTO persons (name, relation) VALUES ('未知人物', 'unknown');
