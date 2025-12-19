#!/bin/bash

# ========================================================
# 批量启动 Python 消费者脚本
# ========================================================

# 1. 设置你想要的消费者数量 (建议根据 CPU 核心数设置)
NUM_WORKERS=32

# 2. 如果需要，设置环境变量
export REDIS_HOST="localhost"
export REDIS_PORT=6379

echo "🚀 正在启动 $NUM_WORKERS 个消费者进程..."

# 3. 循环启动进程
for i in $(seq 1 $NUM_WORKERS); do
    # 使用 nohup 或后台运行，并将日志分开保存
    python3 processor_multiprocess.py > "worker_$i.log" 2>&1 &
    PID=$!
    echo $PID > "worker_$i.pid"
    echo "  [OK] 进程 $i 已启动 (PID: $PID)，日志请看 worker_$i.log"
done

echo "--------------------------------------------------------"
echo "✅ 所有消费者已启动。"
echo "💡 提示：使用 'make stop' 可以停止所有服务。"
