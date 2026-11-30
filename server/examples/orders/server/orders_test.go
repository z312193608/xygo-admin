package orders

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/mysql/v2"
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"

	"xygo/internal/consts"
	"xygo/internal/library/contexts"
	"xygo/internal/model"
	"xygo/internal/model/entity"
)

func TestShopAccess(t *testing.T) {
	for _, roles := range [][]entity.AdminRole{nil, {{Key: "staff"}}} {
		if got := shopsForRoles(roles); len(got) != 0 {
			t.Fatalf("unexpected scope %v", got)
		}
	}
	for _, shop := range []string{"east", "west", "empty"} {
		scope := shopsForRoles([]entity.AdminRole{{Key: "orders_" + shop}})
		if !slices.Equal(scope, []string{shop}) {
			t.Fatalf("role for %s sees %v", shop, scope)
		}
	}
	if shops := shopsForRoles([]entity.AdminRole{{Key: "orders_west"}, {Key: "orders_east"}, {Key: "orders_west"}}); !slices.Equal(shops, []string{"east", "west"}) {
		t.Fatalf("unexpected multi-role scope %v", shops)
	}
	if canView(context.Background()) {
		t.Fatal("anonymous actor can view orders")
	}
}

// The DB account only needs SELECT. The given admin must currently have orders_west
// and the list menu. Its old login claims deliberately disagree with that assignment.
func TestReassignedShopToken(t *testing.T) {
	link, id := os.Getenv("ORDERS_DEMO_TEST_LINK"), os.Getenv("ORDERS_DEMO_WEST_USER_ID")
	if link == "" || id == "" {
		t.Skip("set fixture DB link and ORDERS_DEMO_WEST_USER_ID for a west-only admin")
	}
	userID, err := strconv.ParseUint(id, 10, 64)
	if err != nil || userID == 0 {
		t.Fatal("invalid ORDERS_DEMO_WEST_USER_ID")
	}
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link, Prefix: "xy_"}}); err != nil {
		t.Fatal("invalid fixture database configuration")
	}
	for _, stale := range []string{"orders_east", "super_admin"} {
		actor := &model.AuthUser{Id: userID, RoleKey: stale}
		ctx := context.WithValue(t.Context(), consts.ContextKey, &contexts.Context{User: actor})
		if !canView(ctx) {
			t.Fatal("expected live west role with order-list permission")
		}
		view, err := visibleOrders(ctx, all, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		res, err := view.list()
		if err != nil {
			t.Fatal(err)
		}
		count, err := view.count()
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(count.Shops, []string{"west"}) || count.Count != 3 || len(res.List) != 3 {
			t.Fatalf("stale role %s: scope %v, count %d, list size %d", stale, count.Shops, count.Count, len(res.List))
		}
		for _, order := range res.List {
			if order.Shop != "west" {
				t.Fatalf("stale role %s can access %s", stale, order.Shop)
			}
		}
	}
}

// Set ORDERS_DEMO_TEST_LINK to an installed fixture DB. This test only executes SELECT.
func TestInstalledOrderFixtures(t *testing.T) {
	link := os.Getenv("ORDERS_DEMO_TEST_LINK")
	if link == "" {
		t.Skip("set ORDERS_DEMO_TEST_LINK to test the installed fixture data")
	}
	db, err := gdb.New(gdb.ConfigNode{Link: link, Prefix: "xy_"})
	if err != nil {
		t.Fatal("invalid fixture database configuration")
	}
	// 2026-12-01 00:00:00 Beijing, still November in UTC.
	now := time.Date(2026, 11, 30, 16, 0, 0, 0, time.UTC)
	cases := []struct{ role, allRows, paidRows, awaitingRows string }{
		{"orders_east", "E-01 E-02 E-03 E-04 E-05 E-06", "E-01 E-02 E-03", "E-02 E-04"},
		{"orders_west", "W-01 W-02 W-03", "W-01", "W-02"},
		{"orders_empty", "", "", ""},
		{"super_admin", "E-01 E-02 E-03 E-04 E-05 E-06 W-01 W-02 W-03", "E-01 E-02 E-03 W-01", "E-02 E-04 W-02"},
	}
	for _, tc := range cases {
		for filter, expected := range map[string]string{all: tc.allRows, paidYesterday: tc.paidRows, awaitingShipment: tc.awaitingRows} {
			t.Run(tc.role+"/"+filter, func(t *testing.T) {
				shops := shopsForRoles([]entity.AdminRole{{Key: tc.role}})
				view, err := scopedOrders(t.Context(), db, shops, filter, now)
				if err != nil {
					t.Fatal(err)
				}
				res, err := view.list()
				if err != nil {
					t.Fatal(err)
				}
				metric, err := view.count()
				if err != nil {
					t.Fatal(err)
				}
				if metric.Count != len(res.List) || res.Count != metric.Count {
					t.Fatalf("metric %d, list total %d, returned %d", metric.Count, res.Count, len(res.List))
				}
				var ids []string
				for _, row := range res.List {
					ids = append(ids, row.OrderNo)
					if (row.Status == "cancelled") != (row.PaidAt == nil) {
						t.Fatalf("incorrect payment timestamp for %s", row.OrderNo)
					}
				}
				if strings.Join(ids, " ") != expected {
					t.Fatalf("got %v, wanted %q", ids, expected)
				}
				if filter == paidYesterday && (metric.From.Format(time.RFC3339) != "2026-11-30T00:00:00+08:00" || metric.Until.Format(time.RFC3339) != "2026-12-01T00:00:00+08:00") {
					t.Fatalf("incorrect local interval %v – %v", metric.From, metric.Until)
				}
			})
		}
	}
}
