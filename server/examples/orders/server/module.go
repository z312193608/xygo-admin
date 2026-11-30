package orders

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"xygo/internal/addon"
	"xygo/internal/middleware"
	"xygo/utility/ai"
)

func init() {
	addon.Register(addon.Module{Name: "orders", Mount: func(s *ghttp.Server) {
		s.Group("/", func(group *ghttp.RouterGroup) {
			group.Middleware(middleware.CORS, middleware.ResponseHandler, middleware.AdminAuth)
			group.Bind(orderController{})
		})
	}})
	registerMetric("orders_count_paid", paidYesterday,
		"统计当前账号可见门店在北京时间昨天自然日内支付成功的订单数，含支付后退款的订单。仅支持昨天。")
	registerMetric("orders_count_awaiting_shipment", awaitingShipment,
		"统计当前账号可见门店截至现在完全未发货的已支付订单数，排除退款、取消和部分发货；不限支付日期。")
}

func registerMetric(name, filter, description string) {
	ai.RegisterTool(ai.Tool{
		Module: "orders", Name: name, Description: description, Authorize: canView,
		Handler: func(ctx context.Context, _ map[string]any) (any, error) {
			view, err := visibleOrders(ctx, filter, time.Now())
			if err != nil {
				return nil, err
			}
			return view.count()
		},
	})
}

type orderController struct{}

type ListReq struct {
	g.Meta `path:"/admin/orders/order/list" method:"get" tags:"订单示例" summary:"按当前账号的门店查看测试订单"`
	Filter string `json:"filter" d:"all" v:"in:all,paid_yesterday,awaiting_shipment"`
}

type ListRes struct {
	Metric
	List []Order `json:"list"`
}

func (orderController) List(ctx context.Context, req *ListReq) (*ListRes, error) {
	view, err := visibleOrders(ctx, req.Filter, time.Now())
	if err != nil {
		return nil, err
	}
	return view.list()
}
