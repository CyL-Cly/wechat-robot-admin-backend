package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"wechat-robot-admin-backend/model"
	"wechat-robot-admin-backend/repository"
	"wechat-robot-admin-backend/vars"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func abortUnauthorized(c *gin.Context, message string) {
	c.AbortWithStatusJSON(http.StatusOK, gin.H{
		"code":    401,
		"message": message,
		"data": gin.H{
			"login_method": vars.LoginMethod,
		},
	})
}

func authHelper(c *gin.Context, minRole int) {
	user, ok := ResolveUserFromSessionOrToken(c)
	if !ok || user == nil {
		abortUnauthorized(c, "请先登陆或提供有效API Token")
		return
	}
	if user.Status == vars.UserStatusDisabled {
		abortUnauthorized(c, "用户已被封禁")
		return
	}
	if user.Role < minRole {
		abortUnauthorized(c, "无权进行此操作，权限不足")
		return
	}
	c.Next()
}

// ResolveUserFromSessionOrToken 按顺序从 Session、Authorization Header、X-API-Token Header、api_token Query 中解析用户
func ResolveUserFromSessionOrToken(c *gin.Context) (*model.User, bool) {
	session := sessions.Default(c)
	if sessionID := session.Get("id"); sessionID != nil {
		id, ok := sessionID.(int64)
		if !ok || id <= 0 {
			return nil, false
		}
		// Cookie 只作为身份标识，角色和状态始终以当前数据库记录为准。
		user, err := repository.NewUserRepo(c.Request.Context(), vars.DB).GetUserByID(id)
		if err != nil || user == nil {
			return nil, false
		}
		c.Set("login_user", user)
		return user, true
	}

	token := c.GetHeader("Authorization")
	if token != "" {
		lower := strings.ToLower(token)
		if strings.HasPrefix(lower, "bearer ") {
			token = token[7:]
		}
	}
	if token == "" {
		token = c.GetHeader("X-API-Token")
	}
	if token == "" {
		token = c.Query("api_token")
	}
	if token == "" {
		return nil, false
	}
	user, err := repository.NewUserRepo(c.Request.Context(), vars.DB).GetUserByApiToken(token)
	if err != nil || user == nil {
		return nil, false
	}
	c.Set("login_user", user)
	return user, true
}

func UserAuth() func(c *gin.Context) {
	return func(c *gin.Context) {
		authHelper(c, vars.RoleCommonUser)
	}
}

func AdminAuth() func(c *gin.Context) {
	return func(c *gin.Context) {
		authHelper(c, vars.RoleAdminUser)
	}
}

func RootAuth() func(c *gin.Context) {
	return func(c *gin.Context) {
		authHelper(c, vars.RoleRootUser)
	}
}

func UserOwnerAuth() func(c *gin.Context) {
	return func(c *gin.Context) {
		user, ok := ResolveUserFromSessionOrToken(c)
		if !ok || user == nil {
			abortUnauthorized(c, "请先登陆或提供有效API Token")
			return
		}
		idStr := c.Query("id") // 获取字符串
		robotId, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"code":    500,
				"message": "无效的机器人ID",
				"data":    nil,
			})
			c.Abort()
			return
		}
		robot, err := repository.NewRobotRepo(c.Request.Context(), vars.DB).GetByID(robotId)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"code":    500,
				"message": "获取机器人信息失败",
				"data":    nil,
			})
			c.Abort()
			return
		}
		if robot == nil {
			c.JSON(http.StatusOK, gin.H{
				"code":    500,
				"message": "机器人不存在",
				"data":    nil,
			})
			c.Abort()
			return
		}
		c.Set("robot", robot)
		if user.Role == vars.RoleRootUser {
			c.Next()
			return
		}
		if robot.Owner != user.WeChatId {
			c.JSON(http.StatusOK, gin.H{
				"code":    500,
				"message": "无权进行此操作，权限不足",
				"data":    nil,
			})
			c.Abort()
			return
		}
		c.Next()
	}
}
