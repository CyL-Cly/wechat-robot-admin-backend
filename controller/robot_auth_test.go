package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"wechat-robot-admin-backend/dto"
	"wechat-robot-admin-backend/middleware"
	"wechat-robot-admin-backend/model"
	"wechat-robot-admin-backend/vars"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type robotAuthTestEnvironment struct {
	db     *gorm.DB
	router *gin.Engine
}

func setupRobotAuthTest(t *testing.T, users []*model.User, robots []*model.Robot) *robotAuthTestEnvironment {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.User{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("robot").AutoMigrate(&struct {
		model.Robot
		Status string `gorm:"column:status;type:text"`
	}{}); err != nil {
		t.Fatal(err)
	}
	for _, user := range users {
		if err := db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, robot := range robots {
		if err := db.Create(robot).Error; err != nil {
			t.Fatal(err)
		}
	}
	originalDB := vars.DB
	vars.DB = db
	t.Cleanup(func() { vars.DB = originalDB })

	router := gin.New()
	router.Use(sessions.Sessions("robot-auth-test", cookie.NewStore([]byte("robot-auth-test-secret"))))
	router.GET("/test/session", func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Query("user_id"), 10, 64)
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		session := sessions.Default(c)
		session.Set("id", id)
		// 模拟旧版本 Cookie 中保存的权限字段，鉴权不能信任这些副本。
		session.Set("wechat_id", "stale-owner")
		session.Set("role", vars.RoleRootUser)
		session.Set("status", vars.UserStatusEnabled)
		if err := session.Save(); err != nil {
			t.Error(err)
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusNoContent)
	})
	return &robotAuthTestEnvironment{db: db, router: router}
}

func (env *robotAuthTestEnvironment) sessionCookie(t *testing.T, user *model.User) *http.Cookie {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/test/session?user_id="+strconv.FormatInt(user.ID, 10), nil)
	env.router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("create test session: HTTP %d", recorder.Code)
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("create test session: got %d cookies", len(cookies))
	}
	return cookies[0]
}

func applyRobotTestAuth(request *http.Request, mode string, user *model.User, sessionCookie *http.Cookie) {
	switch mode {
	case "session":
		request.AddCookie(sessionCookie)
	case "bearer":
		request.Header.Set("Authorization", "Bearer "+*user.ApiToken)
	case "x-api-token":
		request.Header.Set("X-API-Token", *user.ApiToken)
	default:
		panic("unknown test auth mode")
	}
}

func TestRobotListAlwaysScopesCommonUserAndGroupsKeyword(t *testing.T) {
	tokenA, tokenB, tokenRoot := "test-token-a", "test-token-b", "test-token-root"
	userA := &model.User{WeChatId: "owner-a", Role: vars.RoleCommonUser, Status: vars.UserStatusEnabled, ApiToken: &tokenA}
	userB := &model.User{WeChatId: "owner-b", Role: vars.RoleCommonUser, Status: vars.UserStatusEnabled, ApiToken: &tokenB}
	root := &model.User{WeChatId: "root-owner", Role: vars.RoleRootUser, Status: vars.UserStatusEnabled, ApiToken: &tokenRoot}
	robotA := &model.Robot{RobotCode: "robot-a", RobotName: "alpha", Nickname: "alpha", Owner: userA.WeChatId, Status: model.RobotStatusOffline, RedisDB: 1}
	robotB := &model.Robot{RobotCode: "robot-b", RobotName: "beta", Nickname: "beta", Owner: userB.WeChatId, Status: model.RobotStatusOffline, RedisDB: 2}
	env := setupRobotAuthTest(t, []*model.User{userA, userB, root}, []*model.Robot{robotA, robotB})
	env.router.GET("/robot/list", middleware.UserAuth(), NewRobotManageController().RobotList)

	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"","data":{}}`))
	}))
	t.Cleanup(downstream.Close)
	t.Setenv("DEV_ROBOT_CLIENT_URL", downstream.URL)

	cookieA := env.sessionCookie(t, userA)
	cookieRoot := env.sessionCookie(t, root)
	tests := []struct {
		name      string
		user      *model.User
		mode      string
		cookie    *http.Cookie
		query     string
		wantRobot map[int64]bool
	}{
		{name: "普通用户 Session 不能覆盖 owner 且通配关键词不能绕过", user: userA, mode: "session", cookie: cookieA, query: "owner=owner-b&keyword=%25&status=offline", wantRobot: map[int64]bool{robotA.ID: true}},
		{name: "普通用户 Bearer owner 被强制覆盖", user: userA, mode: "bearer", query: "owner=owner-b", wantRobot: map[int64]bool{robotA.ID: true}},
		{name: "普通用户 X-API-Token 下划线关键词仍限定 owner", user: userA, mode: "x-api-token", query: "keyword=_", wantRobot: map[int64]bool{robotA.ID: true}},
		{name: "普通用户 owner keyword status 组合", user: userA, mode: "bearer", query: "owner=owner-b&keyword=beta&status=offline", wantRobot: map[int64]bool{}},
		{name: "root 可以按 owner 过滤", user: root, mode: "session", cookie: cookieRoot, query: "owner=owner-b", wantRobot: map[int64]bool{robotB.ID: true}},
		{name: "root Token 可以全量查询", user: root, mode: "bearer", wantRobot: map[int64]bool{robotA.ID: true, robotB.ID: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/robot/list", nil)
			if tt.query != "" {
				request.URL.RawQuery = tt.query
			}
			applyRobotTestAuth(request, tt.mode, tt.user, tt.cookie)
			env.router.ServeHTTP(recorder, request)

			var response struct {
				Code int `json:"code"`
				Data struct {
					Items []struct {
						ID    int64  `json:"id"`
						Owner string `json:"owner"`
					} `json:"items"`
					Total int64 `json:"total"`
				} `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != http.StatusOK || response.Code != 200 {
				t.Fatalf("unexpected response: HTTP %d, code %d", recorder.Code, response.Code)
			}
			if response.Data.Total != int64(len(tt.wantRobot)) || len(response.Data.Items) != len(tt.wantRobot) {
				t.Fatalf("got %d items total %d, want %d", len(response.Data.Items), response.Data.Total, len(tt.wantRobot))
			}
			for _, item := range response.Data.Items {
				if !tt.wantRobot[item.ID] {
					t.Fatalf("unexpected robot %d owned by %q", item.ID, item.Owner)
				}
			}
		})
	}
}

func TestRobotCreateSupportsSessionAndAPITokenWithoutSessionAssertions(t *testing.T) {
	for _, role := range []struct {
		name  string
		value int
	}{{name: "common", value: vars.RoleCommonUser}, {name: "root", value: vars.RoleRootUser}} {
		for _, mode := range []string{"session", "bearer", "x-api-token"} {
			t.Run(role.name+"/"+mode, func(t *testing.T) {
				token := "test-create-token-" + role.name + "-" + mode
				user := &model.User{WeChatId: "create-owner", Role: role.value, Status: vars.UserStatusEnabled, ApiToken: &token}
				env := setupRobotAuthTest(t, []*model.User{user}, nil)
				env.router.POST("/robot/create", middleware.UserAuth(), NewRobotManageController().RobotCreate)
				sessionCookie := env.sessionCookie(t, user)

				recorder := httptest.NewRecorder()
				request := httptest.NewRequest(http.MethodPost, "/robot/create", strings.NewReader(`{"robot_name":"token create","version":"8.0.59"}`))
				request.Header.Set("Content-Type", "application/json")
				applyRobotTestAuth(request, mode, user, sessionCookie)
				env.router.ServeHTTP(recorder, request)

				var response dto.Response[*dto.RobotCreateResponse]
				if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
					t.Fatal(err)
				}
				// SQLite 不支持后续 MySQL CREATE DATABASE；到达这里即证明鉴权和创建参数处理无 panic。
				if recorder.Code != http.StatusOK || response.Code != 500 || response.Data == nil || response.Data.ID <= 0 {
					t.Fatalf("expected persisted ID with isolated initialization failure: HTTP %d, response %+v", recorder.Code, response)
				}
				var robot model.Robot
				if err := env.db.First(&robot, response.Data.ID).Error; err != nil {
					t.Fatal(err)
				}
				if robot.Owner != user.WeChatId {
					t.Fatalf("robot owner = %q, want %q", robot.Owner, user.WeChatId)
				}
			})
		}
	}
}

func TestRobotActionsRejectDifferentBodyIDBeforeInvokingServices(t *testing.T) {
	userA := &model.User{WeChatId: "action-owner-a", Role: vars.RoleCommonUser, Status: vars.UserStatusEnabled}
	userB := &model.User{WeChatId: "action-owner-b", Role: vars.RoleCommonUser, Status: vars.UserStatusEnabled}
	robotA := &model.Robot{RobotCode: "action-a", RobotName: "A", Owner: userA.WeChatId, Status: model.RobotStatusOffline, RedisDB: 1}
	robotB := &model.Robot{RobotCode: "action-b", RobotName: "B", Owner: userB.WeChatId, Status: model.RobotStatusOffline, RedisDB: 2}
	env := setupRobotAuthTest(t, []*model.User{userA, userB}, []*model.Robot{robotA, robotB})
	controller := NewRobotManageController()
	routes := []struct {
		method  string
		path    string
		handler gin.HandlerFunc
	}{
		{method: http.MethodDelete, path: "/robot/remove", handler: controller.RobotRemove},
		{method: http.MethodPost, path: "/robot/restart-client", handler: controller.RobotRestartClient},
		{method: http.MethodPost, path: "/robot/restart-server", handler: controller.RobotRestartServer},
		{method: http.MethodDelete, path: "/robot/docker/container/client/remove", handler: controller.RobotStopAndRemoveClient},
		{method: http.MethodDelete, path: "/robot/docker/container/server/remove", handler: controller.RobotStopAndRemoveServer},
		{method: http.MethodPost, path: "/robot/docker/container/client/start", handler: controller.RobotStartClient},
		{method: http.MethodPost, path: "/robot/docker/container/server/start", handler: controller.RobotStartServer},
	}
	for _, route := range routes {
		env.router.Handle(route.method, route.path, middleware.UserAuth(), middleware.UserOwnerAuth(), route.handler)
	}
	sessionCookie := env.sessionCookie(t, userA)

	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			target := route.path + "?id=" + strconv.FormatInt(robotA.ID, 10)
			request := httptest.NewRequest(route.method, target, strings.NewReader(`{"id":`+strconv.FormatInt(robotB.ID, 10)+`}`))
			request.Header.Set("Content-Type", "application/json")
			request.AddCookie(sessionCookie)
			env.router.ServeHTTP(recorder, request)

			var response dto.Response[any]
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != http.StatusOK || response.Code != 500 || !strings.Contains(response.Message, "ID不一致") {
				t.Fatalf("mismatched body ID was not rejected: HTTP %d, code %d, message %q", recorder.Code, response.Code, response.Message)
			}
			for _, robot := range []*model.Robot{robotA, robotB} {
				if err := env.db.First(&model.Robot{}, robot.ID).Error; err != nil {
					t.Fatalf("robot %d changed during rejected request: %v", robot.ID, err)
				}
			}
		})
	}
}

func TestGetRobotForActionAcceptsMatchingAndOmittedBodyID(t *testing.T) {
	robot := &model.Robot{ID: 41, RobotCode: "compatible"}
	tests := []struct {
		name        string
		body        string
		contentType string
	}{
		{name: "matching JSON", body: `{"id":41}`, contentType: "application/json"},
		{name: "matching form", body: "id=41", contentType: "application/x-www-form-urlencoded"},
		{name: "empty JSON object", body: `{}`, contentType: "application/json"},
		{name: "no body"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/robot/action?id=41", strings.NewReader(tt.body))
			if tt.contentType != "" {
				c.Request.Header.Set("Content-Type", tt.contentType)
			}
			c.Set("robot", robot)
			var req dto.RobotCommonRequest
			got, err := getRobotForAction(c, &req)
			if err != nil {
				t.Fatal(err)
			}
			if got != robot || req.ID != robot.ID {
				t.Fatalf("got robot %p and request ID %d, want %p and %d", got, req.ID, robot, robot.ID)
			}
		})
	}
}
