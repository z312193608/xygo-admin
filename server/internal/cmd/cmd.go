// +----------------------------------------------------------------------
// | XYGo Admin [ Vue3 + GoFrame 企业级中后台管理系统 ]
// +----------------------------------------------------------------------
// | Copyright (c) 2026 大连星韵网络科技有限公司 All rights reserved.
// +----------------------------------------------------------------------
// | Licensed ( https://opensource.org/licenses/MIT )
// +----------------------------------------------------------------------
// | Author: 喜羊羊 <751300685@qq.com>
// +----------------------------------------------------------------------

package cmd

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gres"

	"xygo/internal/controller/admin"
	"xygo/internal/controller/hello"
	"xygo/internal/controller/member"
	"xygo/internal/controller/site"
	"xygo/internal/controller/system"
	"xygo/internal/controller/wm"
	"xygo/internal/addon"
	"xygo/internal/library/cache"
	"xygo/internal/library/monitor"
	"xygo/internal/library/queue"
	cronlogic "xygo/internal/logic/cron"
	queuelogic "xygo/internal/logic/queue"
	"xygo/internal/middleware"
	"xygo/internal/service"
	"xygo/internal/websocket"
)

const (
	frontendDistRoot  = "resource/public/dist"
	frontendIndexFile = frontendDistRoot + "/index.html"

	// 启动后多久补发生成页没来得及发布的前端文件
	pendingFrontendFallbackDelay = 20 * time.Second
)

// mountFrontendStatic 挂载前端静态资源目录。
// develop：dist 未构建时跳过或仅挂载空目录并告警，不阻断 API 开发。
// product：必须有 index.html，否则拒绝启动并提示 pnpm build。
func mountFrontendStatic(ctx context.Context, s *ghttp.Server) {
	isDevelop := g.Cfg().MustGet(ctx, "system.mode", "develop").String() == "develop"
	hasIndex := gres.Contains(frontendIndexFile) || gfile.Exists(frontendIndexFile)
	hasDistDir := gres.Contains(frontendDistRoot) || gfile.IsDir(frontendDistRoot)

	switch {
	case hasIndex:
		s.SetServerRoot(frontendDistRoot)
	case isDevelop:
		if hasDistDir {
			s.SetServerRoot(frontendDistRoot)
		}
		g.Log().Warning(ctx, "前端 dist 未构建（缺少 index.html）；开发请另开终端执行 cd web && pnpm dev，"+
			"单体访问请先 cd web && pnpm build")
	case hasDistDir:
		g.Log().Fatalf(ctx, "生产模式缺少前端入口 %s，请先执行: cd web && pnpm install && pnpm build", frontendIndexFile)
	default:
		g.Log().Fatalf(ctx, "缺少前端目录 %s，请先执行: cd web && pnpm install && pnpm build", frontendDistRoot)
	}
}

var (
	Main = gcmd.Command{
		Name:  "main",
		Usage: "main",
		Brief: "start http server",
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
			// ✨ 初始化缓存系统（对齐 HotGo）
			cache.Init(ctx)

			// ✨ 初始化性能监控
			monitor.InitPerformanceMonitor(ctx)

			// ✨ 启动 WebSocket Hub
			websocket.Start()

			// 生成页会在确认新进程就绪后自己发布前端文件。
			// 这里只兜底页面已关闭或等待超时的情况，所以延后执行：
			// 启动瞬间就写前端文件会让 Vite 在接口还没监听时整页刷新。
			go func() {
				time.Sleep(pendingFrontendFallbackDelay)
				if err := service.GenCodes().PublishFrontend(ctx); err != nil {
					g.Log().Warningf(ctx, "[GenCodes] publish pending frontend: %v", err)
				}
			}()

			// ✨ 启动定时任务调度
			cronlogic.StartAll(ctx)

			// ✨ 初始化消息队列 & 启动消费者
			queue.Init(ctx)
			if err := queuelogic.Bootstrap(ctx); err != nil {
				g.Log().Errorf(ctx, "[queue] bootstrap failed: %v", err)
			}

			s := g.Server()

			// =============== 前台模板页面路由（GoFrame 模板渲染，SEO 友好） ===============
			// 暂时禁用纯 HTML 模板页面，恢复 SPA 默认首页
			// s.BindHandler("GET:/", site.PageIndex)
			// site.RegisterNavRoutes(s)

			// 静态文件服务（develop 未 build 时不 FATAL，见 mountFrontendStatic）
			mountFrontendStatic(ctx, s)
			// s.SetIndexFiles([]string{}) // 纯 HTML 模式时禁用，现已恢复 SPA 默认
			s.AddStaticPath("/attachment", "resource/public/attachment")
			s.AddStaticPath("/m", "resource/public/mobile")
			s.SetIndexFolder(false)

			// SPA 回退：/admin 下的子路由返回后台前端入口，让 Vue Router 接管
			s.BindStatusHandler(http.StatusNotFound, func(r *ghttp.Request) {
				path := r.RequestURI
				if strings.HasPrefix(path, "/admin") {
					indexPath := frontendIndexFile
					r.Response.ClearBuffer()
					r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
					var content string
					if gres.Contains(indexPath) {
						content = string(gres.GetContent(indexPath))
					} else if gfile.Exists(indexPath) {
						content = gfile.GetContents(indexPath)
					}
					if content != "" {
						r.Response.WriteStatus(http.StatusOK, content)
					}
				}
			})

			// =============== 前端对接路由（受 CORS 白名单保护） ===============
			s.Group("/", func(group *ghttp.RouterGroup) {
				group.Middleware(
					middleware.CORS,            // CORS 白名单（配置化）
					middleware.SlowApiMonitor,  // 慢接口监控
					middleware.ResponseHandler, // 统一响应包装
				)

				// 示例接口（无鉴权）
				group.Bind(
					hello.NewV1(),
				)

				// 系统基础接口（无鉴权）
				group.Bind(
					system.NewV1(),
					site.NewV1(),
				)

			// 后台管理接口（带鉴权）
			group.Group("/", func(ag *ghttp.RouterGroup) {
				ag.Middleware(middleware.AdminAuth)
				ag.Middleware(middleware.AdminPermission)
				ag.Middleware(middleware.DemoGuard)
				ag.Middleware(middleware.OperationLog)
					ag.Bind(
						admin.NewV1(),
					)
				})

			// 会员接口（前台用户，使用 Xy-User-Token）
			group.Group("/member", func(mg *ghttp.RouterGroup) {
				mg.Middleware(middleware.MemberAuth)
				mg.Middleware(middleware.DemoGuard)
				mg.Bind(
					member.NewV1(),
				)
			})
			// 微信小程序接口（复用 MemberAuth 体系，/wm/auth/login 已在白名单）
			group.Group("/wm", func(wg *ghttp.RouterGroup) {
				wg.Middleware(middleware.MemberAuth)
				wg.Bind(
					wm.NewV1(),
				)
			})
			})

			// =============== WebSocket 端点 ===============
			s.Group("/socket", func(group *ghttp.RouterGroup) {
				group.Middleware(middleware.CORS)
				group.Middleware(middleware.WsAuth)
				group.GET("/", websocket.WsHandler)
			})

			// =============== 开放 API 路由（不受 CORS 白名单限制） ===============
			// 用于第三方系统对接（支付回调、订单推送、开放平台等）
			// 安全性通过 API Key / 签名验证保证，而非 CORS
			// s.Group("/api", func(group *ghttp.RouterGroup) {
			// 	group.Middleware(
			// 		middleware.CORSOpen,        // 开放跨域（允许任何来源）
			// 		middleware.ResponseHandler, // 统一响应包装
			// 	)
			// 	// TODO: 添加 API Key / 签名验证中间件
			// 	// group.Middleware(middleware.ApiAuth)
			// 	// group.Bind(openapi.NewV1())
			// })

			// =============== 扩展模块路由（由 addon installer 自动管理） ===============
			addon.MountAll(s)

			s.Run()
			return nil
		},
	}
)
