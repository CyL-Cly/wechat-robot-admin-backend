package controller

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"wechat-robot-admin-backend/dto"
	"wechat-robot-admin-backend/model"
	"wechat-robot-admin-backend/pkg/appx"
	"wechat-robot-admin-backend/service"
	"wechat-robot-admin-backend/vars"
)

type RobotManage struct {
}

func NewRobotManageController() *RobotManage {
	return &RobotManage{}
}

func (ct *RobotManage) validateProxy(p *dto.ProxyInput) error {
	if p == nil {
		return nil
	}
	allEmpty := p.ProxyIp == "" && p.ProxyUser == "" && p.ProxyPassword == ""
	allFilled := p.ProxyIp != "" && p.ProxyUser != "" && p.ProxyPassword != ""
	if !allEmpty && !allFilled {
		return errors.New("代理配置要么全部为空，要么全部填写")
	}
	return nil
}

func (ct *RobotManage) RobotList(c *gin.Context) {
	var req dto.RobotListRequest
	resp := appx.NewResponse(c)
	if ok, err := appx.BindAndValid(c, &req); !ok || err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	user, err := appx.GetLoginUser(c)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	if user.Role != vars.RoleRootUser {
		req.Owner = user.WeChatId
	}
	pager := appx.InitPager(c)
	list, total, err := service.NewRobotManageService(c).RobotList(req, pager)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponseList(list, total)
}

func (ct *RobotManage) RobotCreate(c *gin.Context) {
	var req dto.RobotCreateRequest
	resp := appx.NewResponse(c)
	if ok, err := appx.BindAndValid(c, &req); !ok || err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	if strings.TrimSpace(req.RobotName) == "" {
		resp.ToErrorResponse(errors.New("机器人名称不能为空"))
		return
	}
	if len(req.RobotName) > 255 {
		resp.ToErrorResponse(errors.New("机器人名称长度不能超过255个字符"))
		return
	}
	if err := ct.validateProxy(req.Proxy); err != nil {
		resp.ToErrorResponse(err)
		return
	}
	data, err := service.NewRobotManageService(c.Request.Context()).RobotCreate(c, req)
	if err != nil {
		resp.ToErrorResponseWithData(data, err)
		return
	}
	resp.ToResponse(data)
}

func (ct *RobotManage) RobotUpdate(c *gin.Context) {
	var req dto.RobotUpdateRequest
	resp := appx.NewResponse(c)
	if ok, err := appx.BindAndValid(c, &req); !ok || err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	robot, err := appx.GetRobot(c)
	if err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	if strings.TrimSpace(req.RobotName) == "" {
		resp.ToErrorResponse(errors.New("机器人名称不能为空"))
		return
	}
	if len(req.RobotName) > 255 {
		resp.ToErrorResponse(errors.New("机器人名称长度不能超过255个字符"))
		return
	}
	if err := ct.validateProxy(req.Proxy); err != nil {
		resp.ToErrorResponse(err)
		return
	}
	err = service.NewRobotManageService(c).RobotUpdate(req, robot)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(nil)
}

func (ct *RobotManage) RobotView(c *gin.Context) {
	var req dto.RobotCommonRequest
	resp := appx.NewResponse(c)
	if ok, err := appx.BindAndValid(c, &req); !ok || err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	robot, err := service.NewRobotManageService(c).RobotView(req.ID)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	if robot == nil {
		resp.ToErrorResponse(errors.New("机器人不存在"))
		return
	}
	resp.ToResponse(robot)
}

func getRobotForAction(c *gin.Context, req *dto.RobotCommonRequest) (*model.Robot, error) {
	robot, err := appx.GetRobot(c)
	if err != nil {
		return nil, errors.New("参数错误")
	}
	// query 中的 id 已由归属中间件鉴权；body 仅在提供时用于兼容性核对。
	req.ID = robot.ID
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBind(req); err != nil && !errors.Is(err, io.EOF) {
			return nil, errors.New("参数错误")
		}
	}
	if req.ID != robot.ID {
		return nil, errors.New("请求中的机器人ID不一致")
	}
	return robot, nil
}

func (ct *RobotManage) RobotRemove(c *gin.Context) {
	var req dto.RobotCommonRequest
	resp := appx.NewResponse(c)
	robot, err := getRobotForAction(c, &req)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	err = service.NewRobotManageService(c).RobotRemove(c, robot)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(nil)
}

func (ct *RobotManage) RobotRestartClient(c *gin.Context) {
	var req dto.RobotCommonRequest
	resp := appx.NewResponse(c)
	robot, err := getRobotForAction(c, &req)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	err = service.NewRobotManageService(c.Request.Context()).RobotRestartClient(robot)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(nil)
}

func (ct *RobotManage) RobotRestartServer(c *gin.Context) {
	var req dto.RobotCommonRequest
	resp := appx.NewResponse(c)
	robot, err := getRobotForAction(c, &req)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	err = service.NewRobotManageService(c).RobotRestartServer(robot)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(nil)
}

func (ct *RobotManage) RobotDockerImagePull(c *gin.Context) {
	var req dto.RobotCommonRequest
	resp := appx.NewResponse(c)
	if ok, err := appx.BindAndValid(c, &req); !ok || err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	// 设置SSE响应头
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("Transfer-Encoding", "chunked")
	c.Writer.Header().Set("X-Accel-Buffering", "no")

	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	progressChan := make(chan dto.PullProgress, 100)
	go func() {
		_ = service.NewRobotManageService(ctx).RobotDockerImagePull(progressChan)
	}()
	c.Stream(func(w io.Writer) bool {
		select {
		case progress, ok := <-progressChan:
			if !ok {
				return false
			}
			c.SSEvent("progress", progress)
			if progress.Status == "all_complete" {
				c.SSEvent("complete", "拉取完成")
				return false
			}
			return progress.Status != "error"
		case <-ctx.Done():
			return false
		case <-time.After(300 * time.Second):
			c.SSEvent("error", "操作超时")
			return false
		}
	})
}

func (ct *RobotManage) RobotStopAndRemoveClient(c *gin.Context) {
	var req dto.RobotCommonRequest
	resp := appx.NewResponse(c)
	robot, err := getRobotForAction(c, &req)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	err = service.NewRobotManageService(c).RobotStopAndRemoveWeChatClient(c, robot)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(nil)
}

func (ct *RobotManage) RobotStopAndRemoveServer(c *gin.Context) {
	var req dto.RobotCommonRequest
	resp := appx.NewResponse(c)
	robot, err := getRobotForAction(c, &req)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	err = service.NewRobotManageService(c).RobotStopAndRemoveWeChatServer(c, robot)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(nil)
}

func (ct *RobotManage) RobotStartClient(c *gin.Context) {
	var req dto.RobotCommonRequest
	resp := appx.NewResponse(c)
	robot, err := getRobotForAction(c, &req)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	err = service.NewRobotManageService(c.Request.Context()).RobotStartWeChatClient(c, robot)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(nil)
}

func (ct *RobotManage) RobotStartServer(c *gin.Context) {
	var req dto.RobotCommonRequest
	resp := appx.NewResponse(c)
	robot, err := getRobotForAction(c, &req)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	err = service.NewRobotManageService(c).RobotStartWeChatServer(c, robot)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(nil)
}

func (ct *RobotManage) ExportRobotLoginData(c *gin.Context) {
	resp := appx.NewResponse(c)
	robot, err := appx.GetRobot(c)
	if err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	data, err := service.NewRobotManageService(c).ExportRobotLoginData(robot)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(data)
}

func (ct *RobotManage) ImportRobotLoginData(c *gin.Context) {
	var req struct {
		Data string `json:"data" binding:"required"`
	}
	resp := appx.NewResponse(c)
	if ok, err := appx.BindAndValid(c, &req); !ok || err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	robot, err := appx.GetRobot(c)
	if err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	err = service.NewRobotManageService(c).ImportRobotLoginData(robot, req.Data)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(nil)
}
