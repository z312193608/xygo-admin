package admin

import (
	"github.com/gogf/gf/v2/frame/g"
	"xygo/utility/ai"
)

type AIConfigReq struct {
	g.Meta `path:"/admin/ai/config" method:"get" tags:"AI" summary:"读取模型连接配置"`
}
type AIConfigRes struct{ ai.ConnectionInfo }

type AIConfigSaveReq struct {
	g.Meta `path:"/admin/ai/config/save" method:"post" tags:"AI" summary:"保存模型连接配置"`
	ai.Settings
	APIKey      string `json:"apiKey"`
	ClearAPIKey bool   `json:"clearApiKey"`
}
type AIConfigSaveRes struct{}

type AIProbeReq struct {
	g.Meta `path:"/admin/ai/probe" method:"post" tags:"AI" summary:"测试模型工具调用能力"`
}
type AIProbeRes struct{}

type AIModulesReq struct {
	g.Meta `path:"/admin/ai/modules" method:"get" tags:"AI" summary:"列出可用业务模块"`
}
type AIModulesRes struct {
	Modules []string `json:"modules"`
}

type AIAskReq struct {
	g.Meta   `path:"/admin/ai/ask" method:"post" tags:"AI" summary:"向业务模块提问"`
	Module   string `json:"module" v:"required|length:1,64"`
	Question string `json:"question" v:"required|length:1,4000"`
}
type AIAskRes struct{ *ai.Answer }
