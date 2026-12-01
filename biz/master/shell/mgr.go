package shell

import (
	"sync"

	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
)

type sessionDone struct {
	ch   chan struct{}
	once sync.Once
}

func (s *sessionDone) close() {
	s.once.Do(func() {
		close(s.ch)
	})
}

type PTYMgr struct {
	*utils.SyncMap[string, pb.Master_PTYConnectServer]
	doneMap *utils.SyncMap[string, *sessionDone]
}

func (m *PTYMgr) IsSessionDone(sessionID string) bool {
	sd, ok := m.doneMap.Load(sessionID)
	if !ok {
		return true
	}
	<-sd.ch
	return true
}

func (m *PTYMgr) SetSessionDone(sessionID string) {
	m.Delete(sessionID)
	if sd, ok := m.doneMap.LoadAndDelete(sessionID); ok {
		sd.close()
	}
}

func (m *PTYMgr) Add(sessionID string, conn pb.Master_PTYConnectServer) {
	m.Store(sessionID, conn)
	m.doneMap.Store(sessionID, &sessionDone{ch: make(chan struct{})})
}

func NewPTYMgr() app.ShellPTYMgr {
	return &PTYMgr{
		SyncMap: &utils.SyncMap[string, pb.Master_PTYConnectServer]{},
		doneMap: &utils.SyncMap[string, *sessionDone]{},
	}
}
