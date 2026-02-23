FROM python:3.11-slim

WORKDIR /app

# 安装系统依赖 (OpenCV + 编译工具)
RUN apt-get update && apt-get install -y --no-install-recommends \
    libgl1 \
    libglib2.0-0 \
    libsm6 \
    libxext6 \
    libxrender1 \
    g++ \
    && rm -rf /var/lib/apt/lists/*

# 复制依赖文件
COPY requirements.txt .

# 安装Python依赖
RUN pip install --no-cache-dir -r requirements.txt

# 预下载模型 (buffalo_l)
RUN python -c "from insightface.app import FaceAnalysis; FaceAnalysis(name='buffalo_l')"

# 复制应用代码
COPY main.py .

# 暴露端口
EXPOSE 8200

# 启动服务
CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8200"]
