#!/usr/bin/env python3
"""
压力测试客户端: 直接发送原始二进制数据以测试网关性能和负载均衡
"""
import websocket
import time
import threading
from concurrent.futures import ThreadPoolExecutor

class TestClient:
    def __init__(self, client_id, message_count=10, user_id=None):
        self.client_id = client_id
        self.message_count = message_count
        self.user_id = user_id
        self.received_count = 0
        self.ws = None
        self.start_time = 0
        self.end_time = 0
        
    def on_message(self, ws, message):
        self.received_count += 1
        if self.received_count % 5 == 0: # 减少打印，只打印关键进度
             print(f"[客户端-{self.client_id}] 处理进度: {self.received_count}/{self.message_count}")
    
    def on_error(self, ws, error):
        print(f"[客户端-{self.client_id}] 错误: {error}")
    
    def on_close(self, ws, close_status_code, close_msg):
        self.end_time = time.time()
        # print(f"[客户端-{self.client_id}] 已关闭")
    
    def on_open(self, ws):
        self.start_time = time.time()
        
        def send_messages():
            for i in range(self.message_count):
                # 发送原始字符串编码后的字节 (模拟语音或文本原始流)
                text = f"Data from client-{self.client_id} msg-{i}"
                ws.send(text.encode('utf-8'), opcode=websocket.ABNF.OPCODE_BINARY)
                # 稍微增加间隔，确保持续稳定的流控
                time.sleep(0.02) 
            
            # ⚠️ 增加等待时间，确保所有响应都能从网关收回
            time.sleep(3.0)
            ws.close()
        
        threading.Thread(target=send_messages, daemon=True).start()
    
    def run(self):
        url = "ws://localhost:8090/ws"
        if self.user_id:
            url += f"?user_id={self.user_id}"
            
        self.ws = websocket.WebSocketApp(
            url,
            on_open=self.on_open,
            on_message=self.on_message,
            on_error=self.on_error,
            on_close=self.on_close
        )
        self.ws.run_forever()
        return self.received_count

def run_stress_test(num_clients=10, messages_per_client=50):
    print(f"\n🚀 {'='*60}")
    print(f"开始压力测试 (极简原始二进制模式):")
    print(f"  - 客户端并发数: {num_clients}")
    print(f"  - 每个客户端发送消息数: {messages_per_client}")
    print(f"  - 预期总消息数: {num_clients * messages_per_client}")
    print(f"{'='*60}\n")
    
    total_start = time.time()
    
    results = []
    with ThreadPoolExecutor(max_workers=num_clients) as executor:
        futures = []
        for i in range(num_clients):
            # 模拟一半带UserID，一半不带
            uid = 1000 + i if i % 2 == 0 else None
            client = TestClient(i, messages_per_client, user_id=uid)
            futures.append(executor.submit(client.run))
        
        for future in futures:
            results.append(future.result())
    
    total_end = time.time()
    elapsed = total_end - total_start
    total_received = sum(results)
    total_expected = num_clients * messages_per_client
    
    print(f"\n📊 {'='*60}")
    print(f"测试完成!")
    print(f"耗时: {elapsed:.2f} 秒")
    print(f"总成功接收: {total_received} / {total_expected}")
    print(f"成功率: {(total_received/total_expected)*100:.2f}%")
    print(f"平均吞吐量 (网关): {total_received/elapsed:.2f} 响应/秒")
    print(f"{'='*60}\n")

if __name__ == "__main__":
    import sys
    
    # 默认 20 个客户端，每个发 100 条
    clients = int(sys.argv[1]) if len(sys.argv) > 1 else 20
    msgs = int(sys.argv[2]) if len(sys.argv) > 2 else 100
    
    websocket.enableTrace(False)
    try:
        run_stress_test(clients, msgs)
    except KeyboardInterrupt:
        print("\n测试强制停止")
