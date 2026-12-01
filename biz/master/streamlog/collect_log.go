package streamlog

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/VaalaCat/frp-panel/biz/master/client"
	"github.com/VaalaCat/frp-panel/biz/master/server"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
)

const (
	CacheBufSize = 4096
)

type ClientLogManager struct {
	*utils.SyncMap[string, chan string]
	clientLocksMap *utils.SyncMap[string, *sync.Mutex]
}

func (c *ClientLogManager) GetClientLock(clientId string) *sync.Mutex {
	lock, _ := c.clientLocksMap.LoadOrStore(clientId, &sync.Mutex{})
	return lock
}

func NewClientLogManager() app.ClientLogManager {
	return &ClientLogManager{
		SyncMap:        &utils.SyncMap[string, chan string]{},
		clientLocksMap: &utils.SyncMap[string, *sync.Mutex]{},
	}
}

func PushClientStreamLog(ctx *app.Context, sender pb.Master_PushClientStreamLogServer) error {
	var validatedID string
	for {
		req, err := sender.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			logger.Logger(context.Background()).WithError(err).Errorf("cannot recv from client, id: [%+v]", req.GetBase())
			return err
		}

		clientID := req.GetBase().GetClientId()
		if validatedID == "" || validatedID != clientID {
			if _, err = client.ValidateClientRequest(ctx, req.GetBase()); err != nil {
				logger.Logger(context.Background()).WithError(err).Errorf("cannot validate client, id: [%s]", clientID)
				return err
			}
			validatedID = clientID
		}

		ch, ok := ctx.GetApp().GetClientLogManager().Load(clientID)
		if !ok {
			return fmt.Errorf("push client stream log cannot find client, id: [%s]", clientID)
		}

		select {
		case ch <- string(req.GetLog()):
		default:
		}
	}
	return nil
}

func PushServerStreamLog(ctx *app.Context, sender pb.Master_PushServerStreamLogServer) error {
	var validatedID string
	for {
		req, err := sender.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			logger.Logger(context.Background()).WithError(err).Errorf("cannot recv from server, req: [%+v]", req.GetBase())
			return err
		}

		serverID := req.GetBase().GetServerId()
		if validatedID == "" || validatedID != serverID {
			if _, err = server.ValidateServerRequest(ctx, req.GetBase()); err != nil {
				logger.Logger(context.Background()).WithError(err).Errorf("cannot validate server, id: [%s]", serverID)
				return err
			}
			validatedID = serverID
		}

		ch, ok := ctx.GetApp().GetClientLogManager().Load(serverID)
		if !ok {
			return fmt.Errorf("push server stream log cannot find server, id: [%s]", serverID)
		}

		select {
		case ch <- string(req.GetLog()):
		default:
		}
	}
	return nil
}
