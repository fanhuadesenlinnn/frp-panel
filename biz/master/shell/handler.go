package shell

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/fatedier/golib/log"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/samber/lo"
	"github.com/sourcegraph/conc"
	"google.golang.org/protobuf/proto"
)

func PTYHandler(appInstance app.Application) func(*gin.Context) {
	return func(ctx *gin.Context) {
		ptyHandler(ctx, appInstance)
	}
}

func ptyHandler(c *gin.Context, appInstance app.Application) {
	connectionErrorLimit := 10
	keepalivePingTimeout := 10 * time.Second

	clientID := c.Param("clientID")
	if len(clientID) == 0 {
		logger.Logger(c).Errorf("invalid client id")
		c.JSON(http.StatusBadRequest, common.Err("invalid client id"))
		return
	}

	userInfo := common.GetUserInfo(c)
	appCtx := app.NewContext(c, appInstance)
	if !userInfo.Valid() {
		c.JSON(http.StatusUnauthorized, common.Err("unauthorized"))
		return
	}
	if _, err := dao.NewQuery(appCtx).GetClientByClientID(userInfo, clientID); err != nil {
		if _, err2 := dao.NewQuery(appCtx).GetServerByServerID(userInfo, clientID); err2 != nil {
			logger.Logger(c).Warnf("user [%d] denied pty access to [%s]", userInfo.GetUserID(), clientID)
			c.JSON(http.StatusForbidden, common.Err("permission denied"))
			return
		}
	}

	var (
		initHeight    = c.Query("height")
		initWidth     = c.Query("width")
		initWidthInt  = 0
		initHeightInt = 0
		err           error
	)

	if initHeight != "" {
		initHeightInt, err = strconv.Atoi(initHeight)
		if err != nil {
			logger.Logger(c).WithError(err).Infof("invalid height")
			c.JSON(http.StatusBadRequest, common.Err("invalid height"))
			return
		}
	}

	if initWidth != "" {
		initWidthInt, err = strconv.Atoi(initWidth)
		if err != nil {
			logger.Logger(c).WithError(err).Infof("invalid width")
			c.JSON(http.StatusBadRequest, common.Err("invalid width"))
			return
		}
	}

	upgrader := getUpgrader(c)
	webConn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.Logger(c).WithError(err).Infof("websocket connect error")
		return
	}

	cliMsg, err := rpc.CallClient(appCtx, clientID, pb.Event_EVENT_START_PTY_CONNECT, &pb.CommonRequest{})
	if err != nil {
		logger.Logger(c).WithError(err).Errorf("start pty connect error")
		webConn.Close()
		return
	}

	commonResp := &pb.CommonResponse{}
	if err := proto.Unmarshal(cliMsg.GetData(), commonResp); err != nil {
		logger.Logger(c).WithError(err).Errorf("cannot unmarshal")
		webConn.Close()
		return
	}

	sessionID := string(commonResp.GetData())

	cliConn, ok := appInstance.GetShellPTYMgr().Load(sessionID)
	if !ok {
		logger.Logger(c).Errorf("cannot get client, session id: [%s]", sessionID)
		webConn.Close()
		return
	}

	var wsWriteMu sync.Mutex
	var grpcSendMu sync.Mutex
	var closeOnce sync.Once
	var connectionClosed atomic.Bool

	safeWSWrite := func(msgType int, data []byte) error {
		wsWriteMu.Lock()
		defer wsWriteMu.Unlock()
		return webConn.WriteMessage(msgType, data)
	}
	safeGRPCSend := func(msg *pb.PTYServerMessage) error {
		grpcSendMu.Lock()
		defer grpcSendMu.Unlock()
		return cliConn.Send(msg)
	}
	cleanup := func() {
		closeOnce.Do(func() {
			connectionClosed.Store(true)
			logger.Logger(c).Info("gracefully stopping spawned tty...")
			if err := safeGRPCSend(&pb.PTYServerMessage{Data: []byte("bye!"), Done: true}); err != nil {
				logger.Logger(c).Warnf("failed to send close message: %s", err)
			}
			appInstance.GetShellPTYMgr().SetSessionDone(sessionID)
			if err := webConn.Close(); err != nil {
				logger.Logger(c).Warnf("failed to close websocket connection: %s", err)
			}
		})
	}
	defer cleanup()

	_ = safeGRPCSend(&pb.PTYServerMessage{
		Height: lo.ToPtr(int32(initHeightInt)),
		Width:  lo.ToPtr(int32(initWidthInt)),
	})

	var wg conc.WaitGroup

	// this is a keep-alive loop that ensures connection does not hang-up itself
	var lastPongUnixNano atomic.Int64
	lastPongUnixNano.Store(time.Now().UnixNano())
	webConn.SetPongHandler(func(msg string) error {
		lastPongUnixNano.Store(time.Now().UnixNano())
		return nil
	})

	stopKeepalive := make(chan struct{})
	defer close(stopKeepalive)

	wg.Go(func() {
		defer cleanup()
		ticker := time.NewTicker(keepalivePingTimeout / 2)
		defer ticker.Stop()
		for {
			if err := safeWSWrite(websocket.PingMessage, []byte("keepalive")); err != nil {
				logger.Logger(c).Warn("failed to write ping message")
				return
			}
			select {
			case <-stopKeepalive:
				return
			case <-ticker.C:
			}
			if time.Since(time.Unix(0, lastPongUnixNano.Load())) > keepalivePingTimeout {
				logger.Logger(c).Warn("failed to get response from ping, triggering disconnect now...")
				return
			}
			logger.Logger(c).Debug("received response from ping successfully")
		}
	})

	// client >> xterm.js
	wg.Go(func() {
		defer cleanup()
		errorCounter := 0
		for {
			if errorCounter > connectionErrorLimit {
				break
			}
			cliMsg, err := cliConn.Recv()
			if err != nil {
				logger.Logger(c).Warnf("failed to read from client sender: %s", err)
				_ = safeWSWrite(websocket.BinaryMessage, []byte("bye!"))
				return
			}

			readLength := len(cliMsg.GetData())

			if err := safeWSWrite(websocket.BinaryMessage, []byte(cliMsg.GetData())); err != nil {
				logger.Logger(c).Warnf("failed to send %v bytes from client sender to xterm.js", readLength)
				errorCounter++
				continue
			}
			logger.Logger(c).Tracef("sent message of size %v bytes from client sender to xterm.js", readLength)
			errorCounter = 0
		}
	})

	// client << xterm.js
	wg.Go(func() {
		defer cleanup()
		for {
			messageType, data, err := webConn.ReadMessage()
			if err != nil {
				if !connectionClosed.Load() {
					logger.Logger(c).Warnf("failed to get next reader: %s", err)
				}
				return
			}
			payload := struct {
				Data   *string `json:"data,omitempty"`
				Height *uint16 `json:"height,omitempty"`
				Width  *uint16 `json:"width,omitempty"`
			}{}
			if err := json.Unmarshal(data, &payload); err != nil {
				continue
			}

			msg := &pb.PTYServerMessage{}
			if payload.Data != nil {
				msg.Data = []byte(*payload.Data)
			}
			if payload.Height != nil {
				msg.Height = lo.ToPtr(int32(*payload.Height))
			}
			if payload.Width != nil {
				msg.Width = lo.ToPtr(int32(*payload.Width))
			}

			err = safeGRPCSend(msg)
			if err != nil {
				logger.Logger(c).Warn(fmt.Sprintf("failed to write bytes to client: %s", err))
				continue
			}
			logger.Logger(c).Tracef("messageType [%v] bytes written to client...", messageType)
		}
	})

	wg.Wait()
	log.Info("closing conn...")
}

func getUpgrader(c *gin.Context) websocket.Upgrader {
	subprotocols := []string{}
	if proto := c.GetHeader("Sec-WebSocket-Protocol"); proto != "" {
		subprotocols = []string{proto}
	}
	return websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			origin := r.Header.Get("Origin")
			if origin == "" {
				return true
			}
			u, err := url.Parse(origin)
			if err != nil {
				return false
			}
			return strings.EqualFold(u.Host, r.Host)
		},
		Subprotocols: subprotocols,
	}
}
