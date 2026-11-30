package admin

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
	api "xygo/api/admin"
	"xygo/internal/consts"
	"xygo/internal/library/contexts"
	"xygo/internal/middleware"
	"xygo/utility/ai"
)

func aiAdminOnly(ctx context.Context) error {
	if contexts.IsSuper(ctx) {
		roles, err := middleware.ActiveAdminRoles(ctx)
		if err != nil {
			return gerror.New("无法核验当前管理员权限")
		}
		for _, role := range roles {
			if consts.IsSuperRole(role.Key) {
				return nil
			}
		}
	}
	return gerror.NewCode(consts.CodeNoPermission, "仅超级管理员可管理 AI 模型连接")
}

func (*ControllerV1) AIConfig(ctx context.Context, _ *api.AIConfigReq) (*api.AIConfigRes, error) {
	if err := aiAdminOnly(ctx); err != nil {
		return nil, err
	}
	info, err := ai.Connection()
	if err != nil {
		return nil, err
	}
	return &api.AIConfigRes{ConnectionInfo: info}, nil
}

func (*ControllerV1) AIConfigSave(ctx context.Context, req *api.AIConfigSaveReq) (*api.AIConfigSaveRes, error) {
	if err := aiAdminOnly(ctx); err != nil {
		return nil, err
	}
	if err := ai.SaveConnection(req.Settings, req.APIKey, req.ClearAPIKey); err != nil {
		return nil, err
	}
	return &api.AIConfigSaveRes{}, nil
}

func (*ControllerV1) AIProbe(ctx context.Context, _ *api.AIProbeReq) (*api.AIProbeRes, error) {
	if err := aiAdminOnly(ctx); err != nil {
		return nil, err
	}
	if err := ai.Probe(ctx); err != nil {
		return nil, err
	}
	return &api.AIProbeRes{}, nil
}

func (*ControllerV1) AIModules(ctx context.Context, _ *api.AIModulesReq) (*api.AIModulesRes, error) {
	return &api.AIModulesRes{Modules: ai.Modules(ctx)}, nil
}

func (*ControllerV1) AIAsk(ctx context.Context, req *api.AIAskReq) (*api.AIAskRes, error) {
	answer, err := ai.Ask(ctx, req.Module, req.Question)
	if err != nil {
		return nil, err
	}
	return &api.AIAskRes{Answer: answer}, nil
}
