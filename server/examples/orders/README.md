# 可安装的订单 AI 示例

这个扩展把两个现有订单列表筛选注册为只读 AI 工具。安装后，在后台「订单示例 → 订单列表」可以直接筛选、提问，并从每个工具的结果打开对应订单。扩展使用独立的 `xy_orders_fixture` 表，支持 MySQL 和 PostgreSQL。

## 安装

以下命令从仓库根目录执行，适用于安装了 Go、pnpm 和 Windows 自带 tar 的开发环境。先使用已完成数据库初始化的 XYGo Admin 1.5.3。

```powershell
cd server
tar -a -cf addons/orders.zip -C examples/orders addon.yaml server web install uninstall
go run tools.go addon install orders
go run main.go
```

在另一终端从仓库根目录启动前端。

```powershell
cd web
pnpm install
pnpm dev
```

在 Linux/macOS 上，从 `server/examples/orders` 运行 `zip -r ../../addons/orders.zip addon.yaml server web install uninstall`，然后回到 `server` 运行相同的安装命令。安装器注册菜单、复制前后端和更新 Go 导入。发布静态前端时重新执行 `pnpm build`。保留 `server/addons/orders.zip`，卸载命令会从中读取清表脚本。

由超级管理员打开「开发工具 → AI 引擎」，启用并配置支持工具调用的模型，保存后点击「测试工具调用」。回到「订单示例 → 订单列表」输入「昨天卖了多少单？现在还有多少单待发货？」。每项结果的「查看订单」都能在本页核对订单号和总数。列表查询可独立于模型连接运行。

## 两个门店账号如何核对

在后台角色管理中分别创建角色标识 `orders_east`、`orders_west`，给每个角色授权「订单示例 → 订单列表」。创建两个专用测试用户，每个用户只分配对应的一个角色后分别登录。需要核对零单时，以相同方式创建 `orders_empty` 角色和测试用户。列表和工具每次都从数据库核对账号状态、当前有效角色及列表 API 权限。分配多个门店角色时，结果覆盖这些角色对应的门店。

| 登录角色 | 可见门店 | 全部订单 | 昨天支付成功 | 当前待发货 |
| --- | --- | ---: | ---: | ---: |
| `orders_east` | 东店 | 6 | 3 | 2 |
| `orders_west` | 西店 | 3 | 1 | 1 |
| `orders_empty` | 新店 | 0 | 0 | 0 |
| 超级管理员 | 全部门店 | 9 | 4 | 3 |

验证角色改派时，让东店用户保持登录。由管理员把其角色替换为西店角色后，在原页面重新查询，应只看到 W 开头的订单。撤销列表权限或禁用账号后，再次查询应返回无权限。问答页只使用本次成功工具返回的计数、标签和时间，失败项会单独显示。

**昨天支付成功**按北京时间昨天 00:00（含）至今天 00:00（不含）筛选，每个主键代表一笔订单。东店命中 E-01、E-02、E-03，分别覆盖昨天零点、昨天最后一秒、支付后退款。E-04 在今天零点支付，E-05 取消且未支付，E-06 支付时间是前天最后一秒。西店命中 W-01，虽然它已部分发货，仍计入支付统计。

**当前待发货**只看当前状态为 `awaiting_shipment` 的订单，包含今天和更早支付的订单。东店命中 E-02、E-04，西店命中 W-02。部分发货和退款均有独立状态。

测试表保存支付时间相对于门店今天零点的秒数。读取时服务端按 UTC+08:00 计算日期，换天后仍可重复核对上表。同一个数据库主键每天显示相对当天的示例支付时间。真实业务接入时直接查询自己的支付时间、状态和账号门店授权数据。

## 接入代码与回归测试

- `server/module.go` 注册模块 `orders` 的 `orders_count_paid`、`orders_count_awaiting_shipment`。两项工具以服务端当前时间和登录上下文计算，均无需模型参数。
- `server/orders.go` 中的 `visibleOrders` 是订单列表和两项工具的共同入口。`scopedOrders` 将门店、支付时间或发货状态条件加到数据库查询上。端点 `GET /admin/orders/order/list` 的 `filter` 支持 `all`、`paid_yesterday`、`awaiting_shipment`。
- `web/views/list/index.vue` 通过框架的 `askAiModule('orders', question)` 调用 `POST /admin/ai/ask`。页面按服务端返回的筛选条件下钻，分别展示每项成功结果或错误。

从仓库根目录进入 `server` 后可运行以下测试。数据库测试从已安装的示例表读取数据，会在未提供连接串时跳过。对 MySQL 和 PostgreSQL 测试库各运行一次即可核对两种方言的结果。在当前终端设置环境变量、使用可读示例表的账号。

```powershell
go test ./examples/orders/server
$env:ORDERS_DEMO_TEST_LINK = 'pgsql:USER:PASSWORD@tcp(127.0.0.1:5432)/DB'
go test ./examples/orders/server -run TestInstalledOrderFixtures -count=1 -v
$env:ORDERS_DEMO_TEST_LINK = 'mysql:USER:PASSWORD@tcp(127.0.0.1:3306)/DB'
go test ./examples/orders/server -run TestInstalledOrderFixtures -count=1 -v
Remove-Item Env:ORDERS_DEMO_TEST_LINK
```

在装有完整后台和示例的测试库中，还可以将 `ORDERS_DEMO_TEST_LINK` 指向该库，设置 `ORDERS_DEMO_WEST_USER_ID` 为仅有西店角色且已获订单列表权限的用户 ID，运行 `go test ./examples/orders/server -run TestReassignedShopToken -count=1 -v`。测试会用旧东店和旧超管角色声明分别读取数据，断言当前西店范围立即生效。

移除示例时，在 `server` 目录运行 `go run tools.go addon uninstall orders`。确认后会移除演示表、菜单和已安装的代码。重新构建或重启前后端即可生效。
