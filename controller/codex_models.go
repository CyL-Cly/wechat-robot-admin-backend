package controller

import (
	"errors"
	"io"
	"net/http"
	"wechat-robot-admin-backend/pkg/appx"
	"wechat-robot-admin-backend/service"

	"github.com/gin-gonic/gin"
)

type CodexModels struct{}

func NewCodexModelsController() *CodexModels {
	return &CodexModels{}
}

type CodexModelListRequest struct {
	ChatBaseURL string `json:"chat_base_url"`
	ChatAPIKey  string `json:"chat_api_key"`
}

func (ct *CodexModels) ListModels(c *gin.Context) {
	resp := appx.NewResponse(c)
	if _, err := appx.GetRobot(c); err != nil {
		resp.ToErrorResponse(errors.New("参数错误"))
		return
	}
	var req CodexModelListRequest
	if c.Request.Method != http.MethodGet && c.Request.Body != nil {
		if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
			// Empty or missing body is fine; credentials are optional.
		}
	}
	list, err := service.ListCodexChatModels(c, req.ChatBaseURL, req.ChatAPIKey)
	if err != nil {
		resp.ToErrorResponse(err)
		return
	}
	resp.ToResponse(list)
}
