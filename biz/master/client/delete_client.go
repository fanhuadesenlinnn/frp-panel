package client

import (
	"context"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
	"github.com/VaalaCat/frp-panel/utils/logger"
)

func DeleteClientHandler(ctx *app.Context, req *pb.DeleteClientRequest) (*pb.DeleteClientResponse, error) {
	logger.Logger(ctx).Infof("delete client, req: [%+v]", req)

	userInfo := common.GetUserInfo(ctx)
	clientID := req.GetClientId()

	if !userInfo.Valid() {
		return &pb.DeleteClientResponse{
			Status: &pb.Status{Code: pb.RespCode_RESP_CODE_INVALID, Message: "invalid user"},
		}, nil
	}

	if len(clientID) == 0 {
		return &pb.DeleteClientResponse{
			Status: &pb.Status{Code: pb.RespCode_RESP_CODE_INVALID, Message: "invalid client id"},
		}, nil
	}

	if _, err := dao.NewQuery(ctx).GetClientByClientID(userInfo, clientID); err != nil {
		return &pb.DeleteClientResponse{
			Status: &pb.Status{Code: pb.RespCode_RESP_CODE_NOT_FOUND, Message: "client not found"},
		}, nil
	}

	if err := dao.NewMutation(ctx).DeleteClient(userInfo, clientID); err != nil {
		return nil, err
	}

	if err := dao.NewMutation(ctx).DeleteProxyConfigsByClientIDOrOriginClientID(userInfo, clientID); err != nil {
		return nil, err
	}

	appInstance := ctx.GetApp()
	go func() {
		bgCtx := context.Background()
		resp, err := rpc.CallClient(app.NewContext(bgCtx, appInstance), clientID, pb.Event_EVENT_REMOVE_FRPC, &pb.RemoveFRPCRequest{
			ClientId: &clientID,
		})
		if err != nil {
			logger.Logger(bgCtx).WithError(err).Errorf("remove event send to client error, client id: [%s]", clientID)
		}

		if resp == nil {
			logger.Logger(bgCtx).Errorf("cannot get response, client id: [%s]", clientID)
		}
		appInstance.GetClientsManager().Remove(clientID)
	}()

	return &pb.DeleteClientResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
	}, nil
}
