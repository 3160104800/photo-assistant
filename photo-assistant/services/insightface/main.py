"""
InsightFace 人脸检测服务
提供人脸检测、特征提取、人脸比对功能
"""
import base64
import io
import logging
import time
from typing import List, Optional

import numpy as np
from fastapi import FastAPI, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from PIL import Image
from pydantic import BaseModel

# 配置日志
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

app = FastAPI(title="InsightFace Service", version="1.0.0")

# CORS配置
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

# 全局模型变量
face_analyzer = None


def load_model():
    """加载InsightFace模型"""
    global face_analyzer
    try:
        from insightface.app import FaceAnalysis
        
        logger.info("Loading InsightFace model...")
        # 使用buffalo_l模型，包含检测+识别+属性分析
        face_analyzer = FaceAnalysis(
            name='buffalo_l',
            providers=['CPUExecutionProvider']  # Mac M芯片用CPU
        )
        face_analyzer.prepare(ctx_id=0, det_size=(640, 640))
        logger.info("InsightFace model loaded successfully")
    except Exception as e:
        logger.error(f"Failed to load model: {e}")
        raise


@app.on_event("startup")
async def startup_event():
    """服务启动时加载模型"""
    load_model()


# ==================== 数据模型 ====================

class BoundingBox(BaseModel):
    x: int
    y: int
    width: int
    height: int


class FaceLandmarks(BaseModel):
    left_eye: List[float]
    right_eye: List[float]
    nose: List[float]
    left_mouth: List[float]
    right_mouth: List[float]


class DetectedFace(BaseModel):
    bounding_box: BoundingBox
    confidence: float
    embedding: Optional[List[float]] = None
    landmarks: Optional[FaceLandmarks] = None
    age: Optional[int] = None
    gender: Optional[str] = None
    quality: Optional[float] = None


class DetectionResult(BaseModel):
    faces: List[DetectedFace]
    image_width: int
    image_height: int
    process_time: float


class DetectionRequest(BaseModel):
    image: str  # Base64编码的图像
    return_embedding: bool = True
    return_landmarks: bool = True
    return_attributes: bool = True
    min_face_size: int = 20
    max_faces: int = 50


class CompareRequest(BaseModel):
    embedding1: List[float]
    embedding2: List[float]


class CompareResult(BaseModel):
    similarity: float
    is_match: bool
    threshold: float


# ==================== 工具函数 ====================

def decode_base64_image(image_base64: str) -> Image.Image:
    """解码Base64图像"""
    try:
        image_data = base64.b64decode(image_base64)
        image = Image.open(io.BytesIO(image_data))
        return image.convert("RGB")
    except Exception as e:
        raise HTTPException(status_code=400, detail=f"Invalid image data: {e}")


def cosine_similarity(emb1: np.ndarray, emb2: np.ndarray) -> float:
    """计算余弦相似度"""
    emb1 = emb1 / np.linalg.norm(emb1)
    emb2 = emb2 / np.linalg.norm(emb2)
    return float(np.dot(emb1, emb2))


# ==================== API接口 ====================

@app.get("/health")
async def health_check():
    """健康检查"""
    return {
        "status": "healthy",
        "model_loaded": face_analyzer is not None
    }


@app.post("/detect", response_model=DetectionResult)
async def detect_faces(request: DetectionRequest):
    """
    检测图像中的人脸
    
    返回:
    - bounding_box: 人脸位置
    - confidence: 检测置信度
    - embedding: 512维人脸特征向量
    - landmarks: 5个关键点
    - age: 预估年龄
    - gender: 性别
    """
    if face_analyzer is None:
        raise HTTPException(status_code=503, detail="Model not loaded")
    
    start_time = time.time()
    
    # 解码图像
    image = decode_base64_image(request.image)
    img_array = np.array(image)
    
    # 检测人脸
    faces = face_analyzer.get(img_array)
    
    # 限制返回数量
    if len(faces) > request.max_faces:
        # 按置信度排序，取前N个
        faces = sorted(faces, key=lambda x: x.det_score, reverse=True)[:request.max_faces]
    
    # 过滤小人脸
    faces = [f for f in faces if 
             (f.bbox[2] - f.bbox[0]) >= request.min_face_size and
             (f.bbox[3] - f.bbox[1]) >= request.min_face_size]
    
    # 构建返回结果
    detected_faces = []
    for face in faces:
        bbox = face.bbox.astype(int)
        
        face_data = DetectedFace(
            bounding_box=BoundingBox(
                x=int(bbox[0]),
                y=int(bbox[1]),
                width=int(bbox[2] - bbox[0]),
                height=int(bbox[3] - bbox[1])
            ),
            confidence=float(face.det_score)
        )
        
        # 返回embedding (512维)
        if request.return_embedding and face.embedding is not None:
            face_data.embedding = face.embedding.tolist()
        
        # 返回关键点
        if request.return_landmarks and face.kps is not None:
            kps = face.kps.astype(float)
            face_data.landmarks = FaceLandmarks(
                left_eye=kps[0].tolist(),
                right_eye=kps[1].tolist(),
                nose=kps[2].tolist(),
                left_mouth=kps[3].tolist(),
                right_mouth=kps[4].tolist()
            )
        
        # 返回属性
        if request.return_attributes:
            if hasattr(face, 'age') and face.age is not None:
                face_data.age = int(face.age)
            if hasattr(face, 'gender') and face.gender is not None:
                # gender: 0=女, 1=男
                face_data.gender = "male" if face.gender == 1 else "female"
        
        # 计算人脸质量分数 (基于人脸大小和置信度)
        face_area = (bbox[2] - bbox[0]) * (bbox[3] - bbox[1])
        image_area = image.width * image.height
        size_score = min(face_area / image_area * 10, 1.0)  # 人脸占比
        face_data.quality = float(face.det_score * 0.7 + size_score * 0.3)
        
        detected_faces.append(face_data)
    
    process_time = time.time() - start_time
    
    logger.info(f"Detected {len(detected_faces)} faces in {process_time:.3f}s")
    
    return DetectionResult(
        faces=detected_faces,
        image_width=image.width,
        image_height=image.height,
        process_time=process_time
    )


@app.post("/compare", response_model=CompareResult)
async def compare_faces(request: CompareRequest):
    """
    比对两个人脸特征向量
    
    返回:
    - similarity: 相似度 (0-1)
    - is_match: 是否为同一人 (阈值0.4)
    - threshold: 使用的阈值
    """
    threshold = 0.4  # InsightFace推荐阈值
    
    emb1 = np.array(request.embedding1)
    emb2 = np.array(request.embedding2)
    
    similarity = cosine_similarity(emb1, emb2)
    
    return CompareResult(
        similarity=similarity,
        is_match=similarity >= threshold,
        threshold=threshold
    )


@app.post("/search")
async def search_faces(request: dict):
    """
    人脸搜索 (需配合Milvus使用，此处仅返回格式示例)
    """
    return {
        "message": "Use Milvus for face search",
        "embedding_dim": 512
    }


if __name__ == "__main__":
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=8200)
