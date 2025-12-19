# 项目配置
GATEWAY_DIR := gateway_server
PYTHON_DIR := python_consumer
BIN_DIR := bin
TMP_DIR := tmp

# 编译目标
GATEWAY_BIN := $(BIN_DIR)/gateway
GATEWAY_PID := $(TMP_DIR)/gateway.pid

.PHONY: all help build run-gateway run-worker clean redis-up status stop

all: help

help: ## 显示帮助信息
	@echo "AI 语音网关项目 - 管理命令"
	@echo ""
	@echo "使用方法: make [命令]"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

# --- 构建命令 ---

build: ## 编译 Go 网关服务器
	@echo "🚀 正在编译 Gateway..."
	@mkdir -p $(BIN_DIR)
	cd $(GATEWAY_DIR) && go build -o ../$(GATEWAY_BIN) ./cmd/gateway/main.go
	@echo "✅ 编译完成: $(GATEWAY_BIN)"

# --- 运行命令 ---

run-gateway: build ## 启动 Gateway 服务器（后台运行）
	@mkdir -p $(TMP_DIR)
	@echo "🟢 启动 Gateway (ws://localhost:8090)..."
	@nohup ./$(GATEWAY_BIN) -config gateway_server/configs/gateway.yaml > $(TMP_DIR)/gateway.log 2>&1 & echo $$! > $(GATEWAY_PID)
	@echo "✅ Gateway 已启动 (PID: $$(cat $(GATEWAY_PID)))"

run-worker: ## 启动 Python 消费者进程
	@echo "🐍 启动 Python Worker..."
	@cd $(PYTHON_DIR) && ./start_workers.sh

status: ## 检查服务运行状态
	@echo "📊 服务状态检查："
	@echo ""
	@echo "🔹 Go Gateway:"
	@if [ -f $(GATEWAY_PID) ]; then \
		PID=$$(cat $(GATEWAY_PID)); \
		if kill -0 $$PID 2>/dev/null; then \
			echo "   ✅ 运行中 (PID: $$PID)"; \
		else \
			echo "   ❌ 未运行 (PID 文件存在但进程不存在)"; \
			rm -f $(GATEWAY_PID); \
		fi; \
	else \
		echo "   ❌ 未运行"; \
	fi
	@echo ""
	@echo "🔹 Python Workers:"
	@if [ -d $(PYTHON_DIR) ]; then \
		WORKER_PIDS=$$(find $(PYTHON_DIR) -name "worker_*.pid" 2>/dev/null); \
		if [ -n "$$WORKER_PIDS" ]; then \
			ACTIVE=0; \
			TOTAL=0; \
			for pidfile in $$WORKER_PIDS; do \
				TOTAL=$$((TOTAL + 1)); \
				if [ -f $$pidfile ]; then \
					PID=$$(cat $$pidfile); \
					if kill -0 $$PID 2>/dev/null; then \
						ACTIVE=$$((ACTIVE + 1)); \
					fi; \
				fi; \
			done; \
			if [ $$ACTIVE -gt 0 ]; then \
				echo "   ✅ 运行中 ($$ACTIVE/$$TOTAL 个进程)"; \
			else \
				echo "   ❌ 未运行 ($$TOTAL 个 PID 文件但无活跃进程)"; \
			fi; \
		else \
			echo "   ❌ 未运行"; \
		fi; \
	else \
		echo "   ❌ 未运行"; \
	fi
	@echo ""
	@echo "🔹 Redis:"
	@if docker ps | grep -q game-redis 2>/dev/null; then \
		echo "   ✅ 运行中"; \
	else \
		echo "   ❌ 未运行"; \
	fi

stop: ## 停止所有服务
	@echo "🛑 正在停止服务..."
	@if [ -f $(GATEWAY_PID) ]; then \
		PID=$$(cat $(GATEWAY_PID)); \
		echo "  停止 Gateway (PID: $$PID)..."; \
		kill $$PID 2>/dev/null || true; \
		rm -f $(GATEWAY_PID); \
	else \
		echo "  Gateway 未在运行"; \
	fi
	@if [ -d $(PYTHON_DIR) ]; then \
		WORKER_PIDS=$$(find $(PYTHON_DIR) -name "worker_*.pid" 2>/dev/null); \
		if [ -n "$$WORKER_PIDS" ]; then \
			echo "  停止 Python Workers..."; \
			for pidfile in $$WORKER_PIDS; do \
				if [ -f $$pidfile ]; then \
					PID=$$(cat $$pidfile); \
					kill $$PID 2>/dev/null || true; \
					rm -f $$pidfile; \
				fi; \
			done; \
		else \
			echo "  Workers 未在运行"; \
		fi; \
	fi
	@echo "✅ 服务已停止"

redis-up: ## 启动 Redis (Docker)
	@echo "📦 启动 Redis..."
	@docker run -d -p 6379:6379 --name game-redis redis:latest 2>/dev/null || docker start game-redis 2>/dev/null

# --- 清理命令 ---

clean: ## 清理编译产物
	rm -rf $(BIN_DIR) $(TMP_DIR)
	@echo "🧹 清理完成"
