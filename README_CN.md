# vecknit

> **在写入 Pinecone / Qdrant / pgvector / Milvus / Chroma 之前先给 Embedding 向量做全身体检：零依赖检测维度混杂、零向量/NaN、未归一化、近重复拥堵、表示坍缩（Anisotropy）与模型切换质心漂移。**

**`vecknit`** 纯 Go 1.22+ 零外部依赖，通过 `VK001`–`VK006` 6 项向量质量与漂移规则在 CI 拦截脏索引，并内置精确 Top-K 余弦近邻检索排障。

## 快速开始

```bash
go install github.com/zhaizhoux/vecknit/cmd/vecknit@latest
vecknit demo
vecknit audit new.jsonl --compare old.jsonl --fail-on-high --format md
```

## 开源协议

MIT License — 详见 [LICENSE](LICENSE)。
