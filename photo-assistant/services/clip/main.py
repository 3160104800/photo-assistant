"""
CLIP Embedding Service - 本地CLIP服务
提供图像和文本的向量化API
"""
import base64
import io
import logging
from typing import List, Optional

import numpy as np
import requests
import torch
from PIL import Image
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel
from transformers import CLIPModel, CLIPProcessor

# 配置日志
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

# FastAPI应用
app = FastAPI(
    title="CLIP Embedding Service",
    description="本地CLIP向量化服务",
    version="1.0.0"
)

# 全局模型和处理器
model: Optional[CLIPModel] = None
processor: Optional[CLIPProcessor] = None
device: str = "cpu"


# ==================== 请求/响应模型 ====================

class ImageEmbeddingRequest(BaseModel):
    image: str  # Base64编码的图像


class ImageURLRequest(BaseModel):
    url: str  # 图像URL


class TextEmbeddingRequest(BaseModel):
    text: str  # 文本内容


class EmbeddingResponse(BaseModel):
    embedding: List[float]
    dim: int


class BatchImageRequest(BaseModel):
    images: List[str]  # Base64图像列表


class BatchTextRequest(BaseModel):
    texts: List[str]  # 文本列表


class BatchEmbeddingResponse(BaseModel):
    embeddings: List[List[float]]
    dim: int


class HealthResponse(BaseModel):
    status: str
    model: str
    device: str


class ClassifyRequest(BaseModel):
    image: str  # Base64编码的图像
    labels: List[str]  # 候选标签列表
    top_k: int = 5  # 返回前几个标签


class ClassifyResult(BaseModel):
    label: str
    score: float


class ClassifyResponse(BaseModel):
    results: List[ClassifyResult]


# ==================== 模型加载 ====================

def load_model():
    """加载CLIP模型"""
    global model, processor, device
    
    # 检测设备
    if torch.cuda.is_available():
        device = "cuda"
    elif torch.backends.mps.is_available():
        device = "mps"
    else:
        device = "cpu"
    
    logger.info(f"Loading CLIP model on device: {device}")
    
    # 使用中文CLIP或多语言CLIP (可选)
    # model_name = "OFA-Sys/chinese-clip-vit-base-patch16"
    # 使用标准OpenAI CLIP
    model_name = "openai/clip-vit-base-patch32"
    
    try:
        processor = CLIPProcessor.from_pretrained(model_name)
        model = CLIPModel.from_pretrained(model_name).to(device)
        model.eval()  # 设置为评估模式
        logger.info(f"Model loaded successfully: {model_name}")
    except Exception as e:
        logger.error(f"Failed to load model: {e}")
        raise


@app.on_event("startup")
async def startup_event():
    """应用启动时加载模型"""
    load_model()


# ==================== 图像处理工具 ====================

def decode_base64_image(base64_str: str) -> Image.Image:
    """解码Base64图像"""
    try:
        # 处理可能的data URL前缀
        if "," in base64_str:
            base64_str = base64_str.split(",")[1]
        
        image_data = base64.b64decode(base64_str)
        image = Image.open(io.BytesIO(image_data)).convert("RGB")
        return image
    except Exception as e:
        raise HTTPException(status_code=400, detail=f"Invalid base64 image: {e}")


def load_image_from_url(url: str) -> Image.Image:
    """从URL加载图像"""
    try:
        response = requests.get(url, timeout=30)
        response.raise_for_status()
        image = Image.open(io.BytesIO(response.content)).convert("RGB")
        return image
    except Exception as e:
        raise HTTPException(status_code=400, detail=f"Failed to load image from URL: {e}")


# ==================== Embedding生成 ====================

def get_image_embedding(image: Image.Image) -> np.ndarray:
    """获取图像Embedding"""
    with torch.no_grad():
        inputs = processor(images=image, return_tensors="pt").to(device)
        image_features = model.get_image_features(**inputs)
        # 归一化
        image_features = image_features / image_features.norm(dim=-1, keepdim=True)
        return image_features.cpu().numpy()[0]


def get_text_embedding(text: str) -> np.ndarray:
    """获取文本Embedding"""
    with torch.no_grad():
        inputs = processor(text=text, return_tensors="pt", padding=True, truncation=True).to(device)
        text_features = model.get_text_features(**inputs)
        # 归一化
        text_features = text_features / text_features.norm(dim=-1, keepdim=True)
        return text_features.cpu().numpy()[0]


# ==================== API端点 ====================

@app.get("/health", response_model=HealthResponse)
async def health_check():
    """健康检查"""
    return HealthResponse(
        status="healthy",
        model="openai/clip-vit-base-patch32",
        device=device
    )


@app.post("/embed/image", response_model=EmbeddingResponse)
async def embed_image(request: ImageEmbeddingRequest):
    """从Base64图像生成Embedding"""
    try:
        image = decode_base64_image(request.image)
        embedding = get_image_embedding(image)
        return EmbeddingResponse(
            embedding=embedding.tolist(),
            dim=len(embedding)
        )
    except HTTPException:
        raise
    except Exception as e:
        logger.error(f"Error processing image: {e}")
        raise HTTPException(status_code=500, detail=str(e))


@app.post("/embed/image/url", response_model=EmbeddingResponse)
async def embed_image_url(request: ImageURLRequest):
    """从URL图像生成Embedding"""
    try:
        image = load_image_from_url(request.url)
        embedding = get_image_embedding(image)
        return EmbeddingResponse(
            embedding=embedding.tolist(),
            dim=len(embedding)
        )
    except HTTPException:
        raise
    except Exception as e:
        logger.error(f"Error processing image URL: {e}")
        raise HTTPException(status_code=500, detail=str(e))


@app.post("/embed/text", response_model=EmbeddingResponse)
async def embed_text(request: TextEmbeddingRequest):
    """从文本生成Embedding"""
    try:
        embedding = get_text_embedding(request.text)
        return EmbeddingResponse(
            embedding=embedding.tolist(),
            dim=len(embedding)
        )
    except Exception as e:
        logger.error(f"Error processing text: {e}")
        raise HTTPException(status_code=500, detail=str(e))


@app.post("/embed/image/batch", response_model=BatchEmbeddingResponse)
async def embed_images_batch(request: BatchImageRequest):
    """批量图像Embedding"""
    try:
        embeddings = []
        for img_base64 in request.images:
            image = decode_base64_image(img_base64)
            embedding = get_image_embedding(image)
            embeddings.append(embedding.tolist())
        
        dim = len(embeddings[0]) if embeddings else 0
        return BatchEmbeddingResponse(embeddings=embeddings, dim=dim)
    except HTTPException:
        raise
    except Exception as e:
        logger.error(f"Error processing batch images: {e}")
        raise HTTPException(status_code=500, detail=str(e))


@app.post("/embed/text/batch", response_model=BatchEmbeddingResponse)
async def embed_texts_batch(request: BatchTextRequest):
    """批量文本Embedding"""
    try:
        embeddings = []
        for text in request.texts:
            embedding = get_text_embedding(text)
            embeddings.append(embedding.tolist())
        
        dim = len(embeddings[0]) if embeddings else 0
        return BatchEmbeddingResponse(embeddings=embeddings, dim=dim)
    except Exception as e:
        logger.error(f"Error processing batch texts: {e}")
        raise HTTPException(status_code=500, detail=str(e))


@app.post("/classify", response_model=ClassifyResponse)
async def classify_image(request: ClassifyRequest):
    """零样本图像分类"""
    try:
        # 解码图片
        image = decode_base64_image(request.image)
        
        # 获取图像embedding
        with torch.no_grad():
            image_inputs = processor(images=image, return_tensors="pt").to(device)
            image_features = model.get_image_features(**image_inputs)
            image_features = image_features / image_features.norm(dim=-1, keepdim=True)
            
            # 获取所有标签的embedding
            text_inputs = processor(text=request.labels, return_tensors="pt", padding=True, truncation=True).to(device)
            text_features = model.get_text_features(**text_inputs)
            text_features = text_features / text_features.norm(dim=-1, keepdim=True)
            
            # 计算相似度
            similarity = (image_features @ text_features.T).softmax(dim=-1)
            scores = similarity[0].cpu().numpy()
        
        # 排序并返回 top_k
        indices = scores.argsort()[::-1][:request.top_k]
        results = [
            ClassifyResult(label=request.labels[i], score=float(scores[i]))
            for i in indices
        ]
        
        return ClassifyResponse(results=results)
    except HTTPException:
        raise
    except Exception as e:
        logger.error(f"Error classifying image: {e}")
        raise HTTPException(status_code=500, detail=str(e))


# ==================== 启动入口 ====================

if __name__ == "__main__":
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=8100)
