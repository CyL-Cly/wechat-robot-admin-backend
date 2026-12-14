package service

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-resty/resty/v2"
)

const downstreamRequestTimeout = 2 * time.Minute

var (
	downstreamRestyClient       = resty.New().SetTimeout(downstreamRequestTimeout)
	downstreamMediaHTTPClient   = &http.Client{Timeout: 5 * time.Minute}
	downstreamDownloadHTTPClient = &http.Client{Timeout: 300 * time.Second}
)

func downstreamContext(ctx context.Context) context.Context {
	if ginCtx, ok := ctx.(*gin.Context); ok {
		if ginCtx.Request != nil {
			return ginCtx.Request.Context()
		}
		return context.Background()
	}
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func newDownstreamRequest(ctx context.Context) *resty.Request {
	return downstreamRestyClient.R().SetContext(downstreamContext(ctx))
}
