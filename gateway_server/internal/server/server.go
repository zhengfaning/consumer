package server

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"game-gateway/internal/logger"
	"game-gateway/internal/metrics"
	"game-gateway/internal/router"
	"game-gateway/internal/session"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Server struct {
	addr     string
	router   *router.Router
	sessions *session.Manager
	upgrader websocket.Upgrader
}

func NewServer(addr string, r *router.Router, s *session.Manager) *Server {
	return &Server{
		addr:     addr,
		router:   r,
		sessions: s,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  8192,
			WriteBufferSize: 8192,
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
	}
}

func (s *Server) Start() error {
	metrics.GlobalMetrics.StartPeriodicReport(30 * time.Second)

	http.HandleFunc("/ws", s.handleConnection)
	logger.Info(logger.TagSession, "Gateway listening on %s", s.addr)
	return http.ListenAndServe(s.addr, nil)
}

func (s *Server) handleConnection(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("升级错误:", err)
		return
	}

	// ⚠️ 重点修改位置：用户标识获取
	// 默认实现：从 URL 参数 "user_id" 获取
	// 您可以根据需要修改此处逻辑，例如从 Token 或 Header 中提取
	var userID int32 = 0
	if userIDStr := r.URL.Query().Get("user_id"); userIDStr != "" {
		if id, err := strconv.ParseInt(userIDStr, 10, 32); err == nil {
			userID = int32(id)
			log.Printf("[INFO][SESSION] [AUTH] User ID from URL: %d", userID)
		}
	}

	// 创建会话
	sess := &session.Session{
		ID:     uuid.New().String(),
		Conn:   conn,
		Send:   make(chan []byte, 1024),
		UserID: userID,
	}
	s.sessions.Add(sess)
	metrics.GlobalMetrics.IncrementConnections()

	log.Printf("[INFO][SESSION] [CONN] New connection | Session: %s | UserID: %d | RemoteAddr: %s", sess.ID, userID, r.RemoteAddr)

	go s.writePump(sess)
	go s.readPump(sess)
}

func (s *Server) readPump(sess *session.Session) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[ERROR][SESSION] [PANIC] ReadPump panic | Session: %s | UserID: %d | Panic: %v", sess.ID, sess.UserID, r)
		}
		metrics.GlobalMetrics.DecrementConnections()
		log.Printf("[INFO][SESSION] [DISCONN] Session closed | Session: %s | UserID: %d", sess.ID, sess.UserID)
		s.sessions.Remove(sess.ID)
		sess.Conn.Close()
	}()

	sess.Conn.SetReadLimit(16 * 1024 * 1024)
	sess.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	sess.Conn.SetPongHandler(func(string) error {
		sess.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		// 直接读取原始数据
		messageType, audioData, err := sess.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("[WARN][SESSION] [READ-ERR] Unexpected close | Session: %s | UserID: %d | Error: %v", sess.ID, sess.UserID, err)
			} else {
				log.Printf("[DEBUG][SESSION] [READ-CLOSE] Normal close | Session: %s | UserID: %d", sess.ID, sess.UserID)
			}
			break
		}

		if messageType != websocket.BinaryMessage {
			log.Printf("[WARN] Ignoring non-binary message")
			continue
		}

		metrics.GlobalMetrics.IncrementMessagesReceived()
		sess.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))

		// 直接转发到 Redis Stream
		if err := s.router.RouteAudioData(sess, audioData); err != nil {
			logger.Warn(logger.TagRouter, "Routing error: %v", err)
			metrics.GlobalMetrics.IncrementRoutingErrors()
		} else {
			metrics.GlobalMetrics.IncrementMessagesRouted()
		}
	}
}

func (s *Server) writePump(sess *session.Session) {
	ticker := time.NewTicker(50 * time.Second)
	defer func() {
		ticker.Stop()
		sess.Conn.Close()
		logger.Debug(logger.TagSession, "WritePump ended for Session %s", sess.ID)
	}()

	for {
		select {
		case message, ok := <-sess.Send:
			// 检查队列长度（监控背压）
			queueLen := len(sess.Send)
			if queueLen > 512 {
				log.Printf("[WARN][SESSION] [QUEUE-WARN] Send queue high | Session: %s | UserID: %d | QueueLen: %d/1024", sess.ID, sess.UserID, queueLen)
			}

			sess.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				sess.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			logger.Debug(logger.TagProtocol, "Sending %d bytes to Session %s", len(message), sess.ID)

			if err := sess.Conn.WriteMessage(websocket.BinaryMessage, message); err != nil {
				logger.Error(logger.TagSession, "Write error for Session %s: %v", sess.ID, err)
				return
			}
			metrics.GlobalMetrics.IncrementMessagesSent()

			logger.Debug(logger.TagProtocol, "Successfully sent to Session %s", sess.ID)

		case <-ticker.C:
			sess.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := sess.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
