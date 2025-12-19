#!/usr/bin/env python3
"""
简化的测试客户端
直接发送原始二进制数据到 Go Gateway（与 FastAPI 模式一致）

用法:
    # 不带用户 ID
    python3 simple_client.py
    
    # 带用户 ID
    python3 simple_client.py --user_id 12345
"""
import websocket
import time
import threading
import argparse

# ⚠️ 重要：配置用户 ID（可选）
# 如果设置了 user_id，Gateway 会将其传递给 Python Worker
USER_ID = None  # 默认不设置，可以通过命令行参数传入

# 网关地址
GATEWAY_HOST = "localhost"
GATEWAY_PORT = 8090

def on_message(ws, message):
    """接收网关返回的消息"""
    try:
        if isinstance(message, bytes):
            print(f"📥 收到二进制响应: {len(message)} bytes")
            # 尝试解码为文本
            try:
                text = message.decode('utf-8')
                print(f"   内容: {text}")
            except:
                print(f"   二进制数据（无法解码为文本）")
        else:
            print(f"📥 收到文本: {message}")
    except Exception as e:
        print(f"❌ 解析错误: {e}")

def on_error(ws, error):
    print(f"❌ 错误: {error}")

def on_close(ws, close_status_code, close_msg):
    print(f"🔌 连接关闭 | 状态: {close_status_code}")

def on_open(ws):
    print("✅ 连接成功")
    
    def run(*args):
        # 发送几条测试消息（模拟语音数据）
        for i in range(3):
            # 直接发送原始二进制数据（模拟语音）
            test_data = f"测试语音数据 {i}".encode('utf-8')
            print(f"📤 发送: {len(test_data)} bytes")
            ws.send(test_data, opcode=websocket.ABNF.OPCODE_BINARY)
            time.sleep(1)
        
        print("⏳ 等待响应...")
        time.sleep(2)
        ws.close()
        
    threading.Thread(target=run).start()

def main():
    global USER_ID
    
    # 解析命令行参数
    parser = argparse.ArgumentParser(description='WebSocket 测试客户端')
    parser.add_argument('--user_id', type=int, help='用户 ID（可选）')
    args = parser.parse_args()
    
    USER_ID = args.user_id
    
    # 构造 WebSocket URL
    if USER_ID:
        url = f"ws://{GATEWAY_HOST}:{GATEWAY_PORT}/ws?user_id={USER_ID}"
        print(f"🚀 连接到 Gateway（带用户 ID: {USER_ID}）...")
    else:
        url = f"ws://{GATEWAY_HOST}:{GATEWAY_PORT}/ws"
        print(f"🚀 连接到 Gateway（无用户 ID）...")
    
    print(f"   URL: {url}")
    
    websocket.enableTrace(False)
    ws = websocket.WebSocketApp(
        url,
        on_open=on_open,
        on_message=on_message,
        on_error=on_error,
        on_close=on_close
    )
    ws.run_forever()

if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        print("\n👋 退出")
