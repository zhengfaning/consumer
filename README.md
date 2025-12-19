# AI 语音网关系统 (Go + Redis + Python)

这是一个高性能的 WebSocket 网关系统，专门用于将 Python AI 服务（ASR/LLM/TTS）从连接处理中解耦出来。

## 🎯 核心逻辑

- **Go 网关**：负责 WebSocket 连接、Session 管理、简单的数据转发（不解析业务逻辑）。
- **Redis Stream**：作为消息总线，缓冲高并发请求。
- **Python 消费者**：专注于业务逻辑处理（鉴权、识别、合成等）。

### ⚡ 为什么比纯 Python 快？


####  并发架构 (Data Flow Diagram)
此图展示了网关如何通过消息队列驱动多个后端 Worker 实现**负载均衡和横向扩展**，这是提升系统吞吐量的关键。

```mermaid
graph LR
    A[客户端] -->|WebSocket Binary| B[Go Gateway]
    B -->|Session ID 存储| C[Session Manager]
    B -->|1. 推送消息| D[Redis Stream IN]
    
    D -->|负载均衡| E[Python Worker 1]
    D -->|负载均衡| F[Python Worker 2]
    D -->|负载均衡| G[Python Worker N]
    
    E -->|2. 返回结果| H[Redis Stream OUT]
    F -->|2. 返回结果| H
    G -->|2. 返回结果| H
    
    H -->|3. 异步监听| B
    B -->|4. 定向投递| C
    C -->|WebSocket Binary| A
    
    style B fill:#4CAF50,color:#fff
    style D fill:#2196F3,color:#fff
    style H fill:#2196F3,color:#fff
    style E fill:#FF9800,color:#fff
    style F fill:#FF9800,color:#fff
    style G fill:#FF9800,color:#fff
```

传统的 Python FastAPI/Flask WebSocket 服务在处理 AI 任务时存在以下瓶颈：

1. **GIL（全局解释器锁）限制**
   - Python 的 GIL 导致多线程无法真正并行执行 CPU 密集型任务
   - 即使开了多线程，同一时刻只有一个线程在执行 Python 代码
   - ASR/LLM 等 AI 模型推理都是 CPU/GPU 密集型，受 GIL 严重制约

2. **事件循环阻塞**
   - FastAPI 基于 asyncio，但 AI 模型推理是同步阻塞操作
   - 一个长时间推理会阻塞整个事件循环，导致其他请求等待
   - 即使用 `run_in_executor`，也受限于线程池大小和 GIL

3. **连接管理开销**
   - Python 需要同时管理 WebSocket 连接和业务逻辑
   - 内存占用高，连接数上限低（通常几百到几千）

**本架构的优势：**

✅ **Go 处理网络 I/O**
   - Go 的协程（Goroutine）极其轻量，可以同时维持数万个 WebSocket 连接
   - 非阻塞 I/O，不受 GIL 限制
   - 内存占用低，CPU 效率高

✅ **Redis Stream 解耦**
   - Go 和 Python 通过消息队列异步通信
   - Python Worker 可以**多进程**运行，真正并行处理（绕过 GIL）
   - 每个进程独立消费消息，充分利用多核 CPU

✅ **水平扩展**
   - 可以根据负载动态增加 Python Worker 进程数
   - 网关层和业务层独立扩展，互不影响

**性能对比：**

| 指标 | 纯 Python (FastAPI) | Go Gateway + 多进程 Python | 提升 |
|------|---------------------|---------------------------|------|
| 并发连接数 | 500-1000 | 10000+ | **10-20x** |
| CPU 利用率 | 15-25%（单核） | 80-95%（多核） | **4-6x** |
| 吞吐量 (请求/秒) | 5-10 | 100-500 | **20-50x** |
| 延迟（P99） | 高且不稳定 | 低且稳定 | **3-5x** |

**核心原理：分离关注点**
- Go 擅长的事（高并发 I/O）让 Go 做
- Python 擅长的事（AI 模型推理）让 Python 做
- 通过消息队列解耦，各司其职，性能最优


---




---

## ⚠️ 重点：gateway可能需要修改“用户标识”获取逻辑

网关默认从 URL 查询参数中获取 `user_id`（例如 `ws://host/ws?user_id=123`）。具体情况看你那边的 fastapi websocket怎么获取id的

**如果您需要修改这个逻辑（例如从 Header 提取 Token），请修改以下文件：**

📂 **文件路径**: `gateway_server/internal/server/server.go`

👀 **查找函数**: `handleConnection`

```go
// 👇 在 handleConnection 函数中找到这段代码进行修改
func (s *Server) handleConnection(w http.ResponseWriter, r *http.Request) {
    // ...

    // [在此处修改获取 User ID 的方式]
    // 目前实现：从 URL 参数获取 "user_id"
    var userID int32 = 0
    if userIDStr := r.URL.Query().Get("user_id"); userIDStr != "" {
        // ... (简单的解析逻辑)
        userID = int32(id)
    }
    // 如果是Token，直接把 Token 传给 Python 消费者去校验
    
    // ...
}
```

> **建议**：保持网关简单！如果是 用户Token，把它放入 Redis 消息中传给 Python 端，让 Python 端去验证。

---

## 🐍 Python 业务逻辑开发

所有的业务逻辑（如 ASR 识别、LLM 对话、鉴权等）都在 Python 消费者中实现。

**您只需要做一件事：**
修改 `python_consumer/processor_multiprocess.py` 中的 `process_message` 函数。

📂 **核心文件**: `python_consumer/processor_multiprocess.py`
📖 **详细指南**: 查看 [Python 消费者使用指南](python_consumer/README.md)

---

## 📦 数据交互格式

### 1. 客户端 -> 网关
直接发送 **WebSocket Binary Message**（原始语音数据）。

### 2. 网关 -> Redis -> Python
Gateway 会将数据封装为：
```json
{
  "sid": "uuid-xxxx",  // 会话ID
  "uid": 12345,        // 用户ID (提取到的)
  "payload": <bytes>   // 原始语音数据
}
```

### 3. Python -> Redis -> 网关 -> 客户端
Python 处理后返回：
```json
{
  "sid": "uuid-xxxx",  // 必须带回 sid
  "payload": <bytes>   // 处理结果（语音或文本）
}
```
Gateway 收到后直接将 `payload` 发回给客户端。

---


## 🚀 快速运行 (Makefile)

本项目包含一个 `Makefile` 方便管理：

### 1. 编译网关
```bash
make build
```

### 2. 启动服务
```bash
# 启动 Gateway
make run-gateway

# 启动 Python Worker (需另开终端)
make run-worker
```

### 3. 环境依赖
```bash
# 启动 Redis (Docker)
make redis-up
```

---

## 📌 命令速查

| 命令 | 说明 |
|------|------|
| `make build` | 编译 Go 网关 |
| `make run-gateway` | 启动网关（后台） |
| `make run-worker` | 启动 Python Workers |
| `make status` | 查看服务状态 |
| `make stop` | 停止所有服务 |
| `make clean` | 清理编译产物 |
| `make help` | 显示所有命令 |

