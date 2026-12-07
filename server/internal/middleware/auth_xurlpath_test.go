package middleware_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/net/gtcp"
	"github.com/gogf/gf/v2/util/guid"

	"xygo/internal/middleware"
)

// 鉴权中间件按 r.URL.Path 判断白名单和权限。
// GoFrame v2.10.6 及以下，路由匹配会采用客户端传来的 X-Url-Path 请求头，
// 于是「请求登录路径 + X-Url-Path 指向受保护接口」可以不带 token 调到受保护接口。
// v2.10.7 起路由忽略该请求头。这条测试锁住这个行为，框架降级或回退时会失败。
func TestAdminAuthIgnoresClientXUrlPath(t *testing.T) {
	const (
		loginBody  = "login-handler"
		secretBody = "secret-handler"
	)

	port, err := gtcp.GetFreePort()
	if err != nil {
		t.Fatalf("get free port: %v", err)
	}
	s := g.Server(guid.S())
	s.SetPort(port)
	s.SetDumpRouterMap(false)
	s.SetAccessLogEnabled(false)
	s.SetErrorLogEnabled(false)
	s.Group("/", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.AdminAuth, middleware.AdminPermission)
		group.ALL("/admin/auth/login", func(r *ghttp.Request) { r.Response.Write(loginBody) })
		group.ALL("/admin/secret", func(r *ghttp.Request) { r.Response.Write(secretBody) })
	})
	if err = s.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() { _ = s.Shutdown() }()
	time.Sleep(200 * time.Millisecond)

	ctx := context.Background()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)

	// 对照：不带 token 直接访问受保护接口必须被拦下，证明测试服务的鉴权是生效的。
	if body := g.Client().GetContent(ctx, base+"/admin/secret"); strings.Contains(body, secretBody) {
		t.Fatalf("protected route is reachable without a token: %q", body)
	}

	// 对照：登录路径本身放行。
	if body := g.Client().GetContent(ctx, base+"/admin/auth/login"); body != loginBody {
		t.Fatalf("login route should be reachable without a token, got %q", body)
	}

	// 请求登录路径，同时用 X-Url-Path 指向受保护接口：必须仍然落在登录接口上。
	body := g.Client().Header(map[string]string{"X-Url-Path": "/admin/secret"}).
		GetContent(ctx, base+"/admin/auth/login")
	if strings.Contains(body, secretBody) {
		t.Fatalf("X-Url-Path header rerouted an unauthenticated request to a protected route: %q", body)
	}
	if body != loginBody {
		t.Fatalf("request with X-Url-Path should still be served by the login route, got %q", body)
	}
}
