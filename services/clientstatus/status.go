// Package clientstatus exports local runtime evidence for process supervisors.
package clientstatus

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"time"

	"github.com/VaalaCat/frp-panel/services/app"
)

var registered atomic.Bool

func SetRegistered(value bool) { registered.Store(value) }

type Tunnel struct {
	ClientID string `json:"client_id"`
	ServerID string `json:"server_id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
}

type Snapshot struct {
	PID           int       `json:"pid"`
	At            time.Time `json:"at"`
	RPCRegistered bool      `json:"rpc_registered"`
	Tunnels       []Tunnel  `json:"tunnels"`
}

func collect(instance app.Application) Snapshot {
	snapshot := Snapshot{PID: os.Getpid(), At: time.Now().UTC(), RPCRegistered: registered.Load(), Tunnels: []Tunnel{}}
	ctrl := instance.GetClientController()
	for _, id := range ctrl.List() {
		servers := ctrl.GetByClient(id)
		if servers == nil {
			continue
		}
		servers.Range(func(serverID string, handler app.ClientHandler) bool {
			for name := range handler.GetProxyCfgs() {
				status := "pending"
				if !handler.Running() {
					status = "stopped"
				} else if working, ok := handler.GetProxyStatus(name); ok {
					status = working.Phase
				}
				snapshot.Tunnels = append(snapshot.Tunnels, Tunnel{ClientID: id, ServerID: serverID, Name: name, Status: status})
			}
			return true
		})
	}
	sort.Slice(snapshot.Tunnels, func(i, j int) bool {
		a, b := snapshot.Tunnels[i], snapshot.Tunnels[j]
		return a.ClientID+a.ServerID+a.Name < b.ClientID+b.ServerID+b.Name
	})
	return snapshot
}

func writeSnapshot(path string, value Snapshot) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".frpp-runtime-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Run is opt-in; no runtime status file is created in existing deployments.
func Run(ctx context.Context, instance app.Application) {
	path := os.Getenv("FRPP_RUNTIME_STATUS_FILE")
	if path == "" {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		_ = writeSnapshot(path, collect(instance))
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
