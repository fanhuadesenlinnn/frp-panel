package streamlog

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/gin-gonic/gin"
	"github.com/sourcegraph/conc"
)

func GetLogHandler(appInstance app.Application) func(*gin.Context) {
	return func(c *gin.Context) {
		getLogHander(c, appInstance)
	}
}

func getLogHander(c *gin.Context, appInstance app.Application) {
	id := c.Query("id")
	pkgsQuery := c.Query("pkgs")
	pkgs := strings.Split(pkgsQuery, ",")
	logger.Logger(c).Infof("user try to get stream log, id: [%s], pkgs: [%s]", id, pkgsQuery)

	if id == "" {
		c.JSON(http.StatusBadRequest, common.Err("id is empty"))
		return
	}

	userInfo := common.GetUserInfo(c)
	appCtx := app.NewContext(c, appInstance)
	if !userInfo.Valid() {
		c.JSON(http.StatusUnauthorized, common.Err("unauthorized"))
		return
	}
	if _, err := dao.NewQuery(appCtx).GetClientByClientID(userInfo, id); err != nil {
		if _, err2 := dao.NewQuery(appCtx).GetServerByServerID(userInfo, id); err2 != nil {
			logger.Logger(c).Warnf("user [%d] denied streamlog access to [%s]", userInfo.GetUserID(), id)
			c.JSON(http.StatusForbidden, common.Err("permission denied"))
			return
		}
	}

	if len(pkgs) != 0 {
		if pkgs[0] == "all" {
			pkgs = make([]string, 0)
		}
	}

	appInstance.GetClientLogManager().GetClientLock(id).Lock()
	defer appInstance.GetClientLogManager().GetClientLock(id).Unlock()

	ch := make(chan string, CacheBufSize)
	appInstance.GetClientLogManager().Store(id, ch)

	_, err := rpc.CallClient(appCtx, id, pb.Event_EVENT_START_STREAM_LOG, &pb.StartSteamLogRequest{Pkgs: pkgs})
	if err != nil {
		appInstance.GetClientLogManager().Delete(id)
		c.JSON(http.StatusInternalServerError, common.Err(err.Error()))
		return
	}

	defer func() {
		appInstance.GetClientLogManager().Delete(id)
		rpc.CallClient(app.NewContext(context.Background(), appInstance), id, pb.Event_EVENT_STOP_STREAM_LOG, &pb.CommonRequest{})
	}()

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("Content-Encoding", "none")
	c.Writer.Flush()

	done := make(chan struct{})
	var wg conc.WaitGroup

	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			case l := <-ch:
				k, _ := json.Marshal(l)
				_, err := c.Writer.WriteString(string(k) + "\r\n")
				if err != nil {
					logger.Logger(c).Errorf("write log error: %v", err)
					return
				}
				c.Writer.Flush()
			}
		}
	})

	select {
	case <-c.Request.Context().Done():
	case <-c.Writer.CloseNotify():
	}
	close(done)
	wg.Wait()
}
