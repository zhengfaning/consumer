package session

import (
	"github.com/gorilla/websocket"
	cmap "github.com/orcaman/concurrent-map/v2"
)

type Session struct {
	ID        string
	Conn      *websocket.Conn
	Send      chan []byte
	UserID    int32
	AuthToken string
}

type Manager struct {
	sessions     cmap.ConcurrentMap[string, *Session]
	userSessions cmap.ConcurrentMap[int32, *Session]
}

func NewManager() *Manager {
	return &Manager{
		sessions: cmap.New[*Session](),
		userSessions: cmap.NewWithCustomShardingFunction[int32, *Session](func(key int32) uint32 {
			return uint32(key)
		}),
	}
}

func (m *Manager) Add(s *Session) {
	m.sessions.Set(s.ID, s)
}

func (m *Manager) Bind(userID int32, sessionID string) {
	s, ok := m.sessions.Get(sessionID)
	if !ok {
		return
	}
	s.UserID = userID
	m.userSessions.Set(userID, s)
}

func (m *Manager) Remove(id string) {
	s, ok := m.sessions.Get(id)
	if ok {
		if s.UserID != 0 {
			m.userSessions.Remove(s.UserID)
		}
		m.sessions.Remove(id)
	}
}

func (m *Manager) Get(id string) *Session {
	s, _ := m.sessions.Get(id)
	return s
}

func (m *Manager) GetByUserID(userID int32) *Session {
	s, _ := m.userSessions.Get(userID)
	return s
}
