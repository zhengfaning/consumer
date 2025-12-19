package router

import (
	"context"
	"fmt"

	"game-gateway/internal/logger"
	"game-gateway/internal/session"

	"github.com/go-redis/redis/v8"
)

type SessionManager interface {
	Get(id string) *session.Session
	GetByUserID(userID int32) *session.Session
	Bind(userID int32, sessionID string)
}

type Router struct {
	sessionManager SessionManager
	redisClient    *redis.Client
}

func NewRouter() *Router {
	return &Router{}
}

func (r *Router) SetSessionManager(sm SessionManager) {
	r.sessionManager = sm
}

func (r *Router) SetRedis(client *redis.Client) {
	r.redisClient = client
}

// RouteAudioData 直接转发语音数据到 Redis Stream
func (r *Router) RouteAudioData(s *session.Session, audioData []byte) error {
	if r.redisClient == nil {
		return fmt.Errorf("redis client not initialized")
	}

	// 构造消息：只包含必要的元数据和负载
	values := map[string]interface{}{
		"sid":     s.ID,      // 会话 ID (必填)
		"uid":     s.UserID,  // 用户 ID (可选，由 handleConnection 提取)
		"payload": audioData, // 原始语音数据
	}

	ctx := context.Background()
	topic := "gateway:stream:in"

	// 推送到 Redis Stream
	cmd := r.redisClient.XAdd(ctx, &redis.XAddArgs{
		Stream: topic,
		Values: values,
	})

	if err := cmd.Err(); err != nil {
		logger.Error(logger.TagMQ, "Push failed: %v", err)
		return err
	}

	return nil
}

// HandleStreamMessage 处理从 Python 返回的消息
func (r *Router) HandleStreamMessage(msg map[string]interface{}) {
	// 期望: sid, payload
	sidProxy, ok := msg["sid"]
	if !ok {
		return
	}
	sid, _ := sidProxy.(string)

	payloadProxy, ok := msg["payload"]
	if !ok {
		return
	}

	var payload []byte
	switch v := payloadProxy.(type) {
	case string:
		payload = []byte(v)
	case []byte:
		payload = v
	default:
		return
	}

	// 直接转发回客户端，不做任何解析
	r.routeToClient(payload, sid)
}

func (r *Router) routeToClient(data []byte, sessionID string) error {
	if r.sessionManager == nil {
		return fmt.Errorf("session manager not set")
	}

	sess := r.sessionManager.Get(sessionID)
	if sess == nil {
		return fmt.Errorf("session not found")
	}

	select {
	case sess.Send <- data:
		return nil
	default:
		return fmt.Errorf("send buffer full")
	}
}
