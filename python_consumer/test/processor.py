import redis
import time
import sys

# Redis 配置
REDIS_HOST = 'localhost'
REDIS_PORT = 6379
STREAM_IN = 'gateway:stream:in'   # Gateway -> Python
STREAM_OUT = 'gateway:stream:out' # Python -> Gateway

def main():
    print(f"连接到 Redis: {REDIS_HOST}:{REDIS_PORT}...")
    try:
        r = redis.Redis(host=REDIS_HOST, port=REDIS_PORT, decode_responses=False) # 保持二进制以处理 payload
        r.ping()
        print("已连接到 Redis！")
    except Exception as e:
        print(f"连接 Redis 失败: {e}")
        sys.exit(1)

    last_id = '$'
    
    # 可以创建消费者组，但简单演示使用 XREAD 即可
    # 使用 XREAD BLOCK 0 监听新消息
    
    print(f"监听流: {STREAM_IN}")
    
    while True:
        try:
            # 读取新消息
            streams = r.xread({STREAM_IN: last_id}, count=1, block=0)
            
            for stream_name, messages in streams:
                for message_id, data in messages:
                    last_id = message_id
                    
                    # data 是字节字典
                    sid = data.get(b'sid', b'').decode('utf-8')
                    uid = data.get(b'uid', b'0').decode('utf-8')
                    payload = data.get(b'payload', b'')
                    route_val = data.get(b'route', b'0')
                    seq_val = data.get(b'seq', b'0')
                    
                    print(f"[接收] ID: {message_id} | SID: {sid} | 长度: {len(payload)}")
                    
                    # 处理: 回显并添加修改
                    # 例如，追加 " [已处理]"
                    
                    response_payload = payload + b" [Processed by Python]"
                    
                    # 发送回输出流
                    msg = {
                        'sid': sid,
                        'payload': response_payload,
                        'route': route_val,
                        'seq': seq_val
                    }
                    
                    out_id = r.xadd(STREAM_OUT, msg)
                    print(f"[发送] 返回到 {STREAM_OUT} | ID: {out_id}")
                    
        except Exception as e:
            print(f"错误: {e}")
            time.sleep(1)

if __name__ == "__main__":
    main()
