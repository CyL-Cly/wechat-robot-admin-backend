package controller

import (
	"errors"
	"wechat-robot-admin-backend/pkg/appx"
	"wechat-robot-admin-backend/service"

	"github.com/gin-gonic/gin"
)

type CodexModels struct{}

func NewCodexModelsController() *CodexModels {
	return &CodexModels{}
}

func (ct *CodexModels) ListModels(c *gin.Context) {
	resp := appx.NewResponse(c)
	if _, err := appx.GetRobot(c); err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	list, err := service.ListCodexChatModels(c)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(list)
}
