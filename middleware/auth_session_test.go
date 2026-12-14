package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"wechat-robot-admin-backend/model"
	"wechat-robot-admin-backend/vars"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestSessionUsesCurrentUserStatusAndRole(t *testing.T) {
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
	user := &model.User{WeChatId: "session-user", Role: vars.RoleRootUser, Status: vars.UserStatusEnabled}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	originalDB := vars.DB
	vars.DB = db
	t.Cleanup(func() { vars.DB = originalDB })

	router := gin.New()
	router.Use(sessions.Sessions("session-auth-test", cookie.NewStore([]byte("session-auth-test-secret"))))
	router.GET("/establish", func(c *gin.Context) {
		session := sessions.Default(c)
		session.Set("id", user.ID)
		session.Set("wechat_id", user.WeChatId)
		session.Set("role", vars.RoleRootUser)
		session.Set("status", vars.UserStatusEnabled)
		if err := session.Save(); err != nil {
			t.Error(err)
		}
		c.Status(http.StatusNoContent)
	})
	router.GET("/root", RootAuth(), func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"code": 200}) })
	router.GET("/user", UserAuth(), func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"code": 200}) })

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/establish", nil))
	cookies := recorder.Result().Cookies()
	if recorder.Code != http.StatusNoContent || len(cookies) != 1 {
		t.Fatalf("establish session: HTTP %d, %d cookies", recorder.Code, len(cookies))
	}
	sessionCookie := cookies[0]
	requestProtected := func(path string) int {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.AddCookie(sessionCookie)
		router.ServeHTTP(recorder, request)
		var response struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response.Code
	}
	if code := requestProtected("/root"); code != 200 {
		t.Fatalf("initial root request code = %d, want 200", code)
	}

	updateUser := func(role, status int) {
		t.Helper()
		if err := db.Model(&model.User{}).Where("id = ?", user.ID).Updates(map[string]any{
			"role":   role,
			"status": status,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	updateUser(vars.RoleRootUser, vars.UserStatusDisabled)
	if code := requestProtected("/root"); code != 401 {
		t.Fatalf("disabled user request code = %d, want 401", code)
	}
	updateUser(vars.RoleCommonUser, vars.UserStatusEnabled)
	if code := requestProtected("/root"); code != 401 {
		t.Fatalf("downgraded root request code = %d, want 401", code)
	}
	if code := requestProtected("/user"); code != 200 {
		t.Fatalf("downgraded common-user request code = %d, want 200", code)
	}

}
