#!/usr/bin/env python3
import redis
import time
import json
import os
import signal
import sys

# 配置 (可以从环境变量读取)
REDIS_HOST = os.getenv('REDIS_HOST', 'localhost')
REDIS_PORT = int(os.getenv('REDIS_PORT', 6379))
STREAM_IN = os.getenv('STREAM_IN', 'gateway:stream:in')
STREAM_OUT = os.getenv('STREAM_OUT', 'gateway:stream:out')
GROUP_NAME = os.getenv('CONSUMER_GROUP', 'python-workers')
CONSUMER_NAME = os.getenv('CONSUMER_NAME', f'worker-{os.getpid()}')

def process_message(message_data):
    """
    业务逻辑处理函数
    """
    try:
        sid = message_data[b'sid'].decode('utf-8')
        # uid = message_data.get(b'uid', b'0').decode('utf-8')
        payload = message_data[b'payload']
        
        # 模拟业务处理 (ASR -> LLM -> TTS)
        # 这里我们只是简单的返回一个确认字符串
        result_text = f"Processed: {payload.decode('utf-8', errors='replace')}"
        
        return {
            'sid': sid,
            'payload': result_text.encode('utf-8')
        }
    except Exception as e:
        print(f"Error processing message: {e}")
        return None

def main():
    r = redis.Redis(host=REDIS_HOST, port=REDIS_PORT)
    
    # 确保消费组存在
    try:
        r.xgroup_create(STREAM_IN, GROUP_NAME, id='0', mkstream=True)
    except redis.exceptions.ResponseError as e:
        if "already exists" not in str(e):
            print(f"Error creating group: {e}")
            sys.exit(1)

    print(f"🚀 Worker {CONSUMER_NAME} started. Listening on {STREAM_IN}...")

    def signal_handler(sig, frame):
        print("\n👋 Worker shutting down...")
        sys.exit(0)
    
    signal.signal(signal.SIGINT, signal_handler)
    signal.signal(signal.SIGTERM, signal_handler)

    while True:
        try:
            # 读取新消息 (使用 > 表示从未分配的消息，或者读取已分配但未 ACK 的消息)
            # 为了简单起见，我们这里直接读取
            streams = r.xreadgroup(GROUP_NAME, CONSUMER_NAME, {STREAM_IN: '>'}, count=1, block=2000)
            
            if not streams:
                continue

            for stream_name, messages in streams:
                for msg_id, data in messages:
                    # 处理业务
                    response = process_message(data)
                    
                    if response:
                        # 推送到输出流
                        r.xadd(STREAM_OUT, response)
                    
                    # 确认消息已处理
                    r.xack(STREAM_IN, GROUP_NAME, msg_id)
                    
        except Exception as e:
            print(f"Error in main loop: {e}")
            time.sleep(1)

if __name__ == "__main__":
    main()
