# vecknit

> **Audit embedding JSONL exports before upserting into Pinecone, Qdrant, pgvector, Milvus, or Chroma — catch dimension mismatches, zero/NaN vectors, unnormalized norms, near-duplicates, representation cone collapse, and model-upgrade centroid drift with zero dependencies.**

Production RAG retrieval silently degrades when an indexing pipeline mixes embedding models, inserts zero-norm empty chunks, duplicates identical chunks into top-K, or suffers embedding cone collapse. **`vecknit`** is a zero-dependency Go 1.22+ CLI that runs 6 deterministic vector-DB health checks (`VK001`–`VK006`), computes centroid cosine drift against a baseline snapshot (`--compare`), and includes exact top-K nearest-neighbor sanity search (`search`).

## Install

```bash
go install github.com/zhaizhoux/vecknit/cmd/vecknit@latest
```

## Quick Start

```bash
# Run 100% offline embedding health, collapse & model-drift demo
vecknit demo

# Audit an embedding JSONL against a previous snapshot in CI
vecknit audit new_embeddings.jsonl --compare old_embeddings.jsonl --fail-on-high --format md

# Exact top-K cosine sanity search
vecknit search embeddings.jsonl --id doc-01 --k 5
```

## Rules Reference

| Rule | Severity | Description |
|---|---|---|
| `VK001` | HIGH | Vector dimension mismatch or malformed numeric array |
| `VK002` | HIGH | Zero-norm or NaN/Inf dead vector |
| `VK003` | LOW | Unnormalized L2 vector norm (deviating > 0.02 from 1.0) |
| `VK004` | MEDIUM | Near-duplicate vector pair (`cosine >= 0.985`) crowding top-K |
| `VK005` | MEDIUM | Duplicate record ID causing silent upsert overwrite |
| `VK006` | HIGH | Representation cone collapse (`avg pairwise cosine >= 0.75`) or severe centroid drift vs baseline (`>= 15%`) |

## License

MIT — see [LICENSE](LICENSE).
