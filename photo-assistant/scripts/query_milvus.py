#!/usr/bin/env python3
"""查询Milvus向量数据"""

from pymilvus import connections, Collection

def main():
    # 连接Milvus
    connections.connect('default', host='localhost', port='19530')
    
    # 查询photo_embeddings
    print("=== photo_embeddings ===")
    col = Collection('photo_embeddings')
    col.load()
    res = col.query(expr='id != ""', output_fields=['id'], limit=100)
    print(f"总数: {len(res)}")
    for r in res:
        print(f"  - {r['id']}")
    
    # 查询face_embeddings
    print("\n=== face_embeddings ===")
    try:
        col2 = Collection('face_embeddings')
        col2.load()
        res2 = col2.query(expr='id != ""', output_fields=['id'], limit=100)
        print(f"总数: {len(res2)}")
        for r in res2:
            print(f"  - {r['id']}")
    except Exception as e:
        print(f"查询失败: {e}")

if __name__ == '__main__':
    main()
