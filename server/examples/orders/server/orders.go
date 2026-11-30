package orders

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"xygo/internal/consts"
	"xygo/internal/middleware"
	"xygo/internal/model/entity"
)

const (
	all              = "all"
	paidYesterday    = "paid_yesterday"
	awaitingShipment = "awaiting_shipment"
	listPermission   = "GET /admin/orders/order/list"
)

// All fixture shops use Beijing time. Offsets in the fixture table are relative to today's midnight.
var shopZone = time.FixedZone("UTC+08:00", 8*60*60)

func shopsForRoles(roles []entity.AdminRole) []string {
	var shops []string
	for _, role := range roles {
		if consts.IsSuperRole(role.Key) {
			return []string{"east", "west", "empty"}
		}
		switch role.Key {
		case "orders_east", "orders_west", "orders_empty":
			shops = append(shops, strings.TrimPrefix(role.Key, "orders_"))
		}
	}
	slices.Sort(shops)
	return slices.Compact(shops)
}

func authorizedShops(ctx context.Context) []string {
	if !middleware.CanAccessAdminAPI(ctx, listPermission) {
		return nil
	}
	roles, err := middleware.ActiveAdminRoles(ctx)
	if err != nil {
		return nil
	}
	return shopsForRoles(roles)
}

func canView(ctx context.Context) bool {
	return len(authorizedShops(ctx)) != 0
}

type orderView struct {
	model    *gdb.Model
	metric   Metric
	midnight time.Time
}

type Metric struct {
	Filter string     `json:"filter"`
	Label  string     `json:"label"`
	Count  int        `json:"count"`
	Shops  []string   `json:"shops"`
	AsOf   time.Time  `json:"asOf"`
	From   *time.Time `json:"from,omitempty"`
	Until  *time.Time `json:"until,omitempty"`
}

type Order struct {
	OrderNo string     `json:"orderNo"`
	Shop    string     `json:"shop"`
	Status  string     `json:"status"`
	PaidAt  *time.Time `json:"paidAt"`
}

func visibleOrders(ctx context.Context, filter string, now time.Time) (*orderView, error) {
	shops := authorizedShops(ctx)
	if len(shops) == 0 {
		return nil, gerror.NewCode(consts.CodeNoPermission, "无权查看示例订单")
	}
	return scopedOrders(ctx, g.DB(), shops, filter, now)
}

func scopedOrders(ctx context.Context, db gdb.DB, shops []string, filter string, now time.Time) (*orderView, error) {
	if len(shops) == 0 {
		return nil, gerror.NewCode(consts.CodeNoPermission, "账号未分配示例门店")
	}
	now = now.In(shopZone)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, shopZone)
	query := db.Model("xy_orders_fixture").Safe().Ctx(ctx).WhereIn("shop", shops)
	metric := Metric{Filter: filter, Shops: shops, AsOf: now}
	switch filter {
	case all:
		metric.Label = "全部订单"
	case paidYesterday:
		start := midnight.AddDate(0, 0, -1)
		metric.Label = "昨天支付成功"
		metric.From, metric.Until = &start, &midnight
		query = query.Where("paid_offset >= ? AND paid_offset < ?", start.Unix()-midnight.Unix(), 0)
	case awaitingShipment:
		metric.Label = "当前待发货"
		query = query.Where("status", "awaiting_shipment")
	default:
		return nil, errors.New("未知订单筛选条件")
	}
	return &orderView{model: query, metric: metric, midnight: midnight}, nil
}

func (v *orderView) count() (*Metric, error) {
	count, err := v.model.Count()
	if err != nil {
		return nil, err
	}
	result := v.metric
	result.Count = count
	return &result, nil
}

func (v *orderView) list() (*ListRes, error) {
	rows, err := v.model.Fields("order_no,shop,status,paid_offset").OrderAsc("order_no").All()
	if err != nil {
		return nil, err
	}
	result := &ListRes{Metric: v.metric, List: make([]Order, 0, len(rows))}
	for _, row := range rows {
		order := Order{OrderNo: row["order_no"].String(), Shop: row["shop"].String(), Status: row["status"].String()}
		if paid := row["paid_offset"]; paid != nil && !paid.IsNil() {
			at := v.midnight.Add(time.Duration(paid.Int64()) * time.Second)
			order.PaidAt = &at
		}
		result.List = append(result.List, order)
	}
	result.Count = len(result.List)
	return result, nil
}
