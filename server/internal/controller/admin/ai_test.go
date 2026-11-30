package admin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/mysql/v2"
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/net/ghttp"
	_ "xygo/examples/orders/server"
	"xygo/internal/library/contexts"
	"xygo/internal/middleware"
	"xygo/internal/model"
)

// Exercise GoFrame's request binding and response flattening with the same
// controller methods the production router exposes. Test identities are local
// to this test server. Production continues to use AdminAuth.
func TestAIAdminConnectionHTTP(t *testing.T) {
	link := os.Getenv("XYGO_AI_TEST_LINK")
	if link == "" {
		t.Skip("set XYGO_AI_TEST_LINK to an isolated installation with the orders fixture")
	}
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal("invalid fixture configuration")
	}
	t.Setenv("XYGO_AI_CONFIG_FILE", filepath.Join(t.TempDir(), "connection.json"))
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Error("unexpected model destination or missing saved credential")
		}
		var body struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) == 0 {
			t.Error("invalid model request")
			http.Error(w, "invalid", http.StatusBadRequest)
			return
		}
		last := body.Messages[len(body.Messages)-1]
		if last.Role == "tool" {
			if strings.Contains(last.Content, "orders_count_awaiting_shipment") {
				fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"查询完成"}}]}`)
				return
			}
			var reply struct{ Data struct{ Receipt string } }
			if err := json.Unmarshal([]byte(last.Content), &reply); err != nil || reply.Data.Receipt == "" {
				t.Error("missing tool receipt")
			}
			fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":%q}}]}`, reply.Data.Receipt)
			return
		}
		if last.Content == "昨天支付多少单？现在待发货多少单？" {
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"paid","type":"function","function":{"name":"orders_count_paid","arguments":"{}"}},{"id":"pending","type":"function","function":{"name":"orders_count_awaiting_shipment","arguments":"{}"}}]}}]}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"test","type":"function","function":{"name":"connection_test","arguments":"{}"}}]}}]}`)
	}))
	defer upstream.Close()
	s := ghttp.GetServer(t.Name() + t.TempDir())
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Group("/", func(group *ghttp.RouterGroup) {
		group.Middleware(middleware.ResponseHandler, func(r *ghttp.Request) {
			role := r.Header.Get("X-Test-Role")
			id := uint64(1)
			if role == "revoked" {
				id, role = 99999999, "super_admin"
			}
			contexts.Init(r, &contexts.Context{User: &model.AuthUser{Id: id, RoleKey: role}})
			r.Middleware.Next()
		})
		controller := NewV1()
		group.Bind(controller.AIConfig, controller.AIConfigSave, controller.AIProbe, controller.AIModules, controller.AIAsk)
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Shutdown() })
	send := func(method, path, role, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d/admin/ai/%s", s.GetListenedPort(), path), strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", role)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			Code *int
			Data json.RawMessage
		}
		if json.Unmarshal(raw, &envelope) != nil || envelope.Code == nil {
			t.Fatalf("unexpected response from %s: %s", path, raw)
		}
		return *envelope.Code, string(envelope.Data)
	}
	settings := fmt.Sprintf(`{"enabled":true,"baseUrl":%q,"model":"fixture","timeoutSeconds":5,"apiKey":"fixture-key"}`, upstream.URL+"/v1")
	if code, _ := send("POST", "config/save", "operator", settings); code == 0 {
		t.Fatal("ordinary role could change connection")
	}
	if code, _ := send("POST", "config/save", "super_admin", settings); code != 0 {
		t.Fatal("could not save model connection")
	}
	code, data := send("GET", "config", "super_admin", "")
	if code != 0 || !strings.Contains(data, `"hasApiKey":true`) || !strings.Contains(data, `"model":"fixture"`) || strings.Contains(data, "fixture-key") {
		t.Fatalf("invalid public settings: %s", data)
	}
	if code, _ := send("POST", "probe", "super_admin", "{}"); code != 0 {
		t.Fatal("round-trip probe failed")
	}
	if code, _ := send("GET", "config", "operator", ""); code == 0 {
		t.Fatal("ordinary role could read model config")
	}
	if code, _ := send("GET", "config", "revoked", ""); code == 0 {
		t.Fatal("stale identity could read model config")
	}
	if code, _ := send("GET", "modules", "operator", ""); code != 0 {
		t.Fatal("ordinary role could not discover authorized modules")
	}
	code, data = send("POST", "ask", "super_admin", `{"module":"orders","question":"昨天支付多少单？现在待发货多少单？"}`)
	var answer struct {
		Results []struct {
			Name string
			Data struct{ Count int }
		}
	}
	if code != 0 || json.Unmarshal([]byte(data), &answer) != nil || len(answer.Results) != 2 ||
		answer.Results[0].Name != "orders_count_paid" || answer.Results[0].Data.Count != 4 ||
		answer.Results[1].Name != "orders_count_awaiting_shipment" || answer.Results[1].Data.Count != 3 {
		t.Fatalf("unexpected live order results: %s", data)
	}
}
