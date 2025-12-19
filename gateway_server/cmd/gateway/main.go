package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof" // 导入 pprof 用于性能诊断
	"time"

	"game-gateway/internal/config"
	"game-gateway/internal/logger"
	"game-gateway/internal/router"
	"game-gateway/internal/server"
	"game-gateway/internal/session"

	"github.com/go-redis/redis/v8"
)

func main() {
	// 首先初始化日志器
	logger.Init()
	// 启用调试日志以便排错
	logger.SetLevel(logger.DEBUG)
	logger.EnableTag(logger.TagRouter)
	logger.EnableTag(logger.TagMQ)
	logger.EnableTag(logger.TagProtocol)
	// 禁用噪音日志
	logger.DisableTag(logger.TagSession)

	// 1. 加载配置
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// 🆕 在非生产环境启用 pprof
	if cfg.Server.Env != "prod" {
		go func() {
			pprofPort := 6060 // 默认 pprof 端口
			log.Printf("📊 在端口 :%d 启动 pprof 服务器", pprofPort)
			if err := http.ListenAndServe(fmt.Sprintf(":%d", pprofPort), nil); err != nil {
				log.Printf("⚠️ pprof 服务器启动失败: %v", err)
			}
		}()
	}

	// 2. 初始化路由器（用于处理回调）
	r := router.NewRouter()

	// 4. 初始化会话管理器
	sm := session.NewManager()
	r.SetSessionManager(sm)

	// 5. 直接初始化 Redis
	log.Println("🚀 使用 Redis Stream 模式")
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
	})

	// 测试连接
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Fatalf("连接 Redis 失败: %v", err)
	}

	// 将 Redis 注入路由器
	r.SetRedis(rdb)

	// 启动 Stream 消费逻辑
	go func() {
		ctx := context.Background()
		streamName := "gateway:stream:out"
		lastID := "$" // 只读取新消息

		log.Printf("🎧 监听 Stream: %s", streamName)

		for {
			streams, err := rdb.XRead(ctx, &redis.XReadArgs{
				Streams: []string{streamName, lastID},
				Count:   10,
				Block:   0, // 无限期阻塞
			}).Result()

			if err != nil {
				log.Printf("读取 stream 出错: %v", err)
				time.Sleep(1 * time.Second) // 退避
				continue
			}

			for _, stream := range streams {
				for _, msg := range stream.Messages {
					lastID = msg.ID
					r.HandleStreamMessage(msg.Values)
				}
			}
		}
	}()

	// 6. 启动服务器
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := server.NewServer(addr, r, sm)

	if err := srv.Start(); err != nil {
		log.Fatal("服务器启动失败:", err)
	}
}
