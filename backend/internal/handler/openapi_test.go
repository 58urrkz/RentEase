package handler

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"rentease/internal/job"
	"rentease/internal/middleware"
	"rentease/internal/model"
)

// Only compiled in tests. The generated document is checked in so clients
// can consume it without building Go or connecting to the database.
var writePlatformAPI = flag.Bool("write-platform-api", false, "regenerate the platform OpenAPI document")

const platformFile = "../../../docs/openapi-platform.json"

type spec map[string]any
type definitions map[string]spec

func ref(name string) spec         { return spec{"$ref": "#/components/schemas/" + name} }
func choice(values ...string) spec { return spec{"type": "string", "enum": values} }
func bounds(low, high int) spec    { return spec{"type": "integer", "minimum": low, "maximum": high} }
func object(properties spec, required string) spec {
	s := spec{"type": "object", "properties": properties}
	if required != "" {
		s["required"] = strings.Fields(required)
	}
	return s
}
func exact(properties spec) spec {
	keys := make([]string, 0, len(properties))
	for name := range properties {
		keys = append(keys, name)
	}
	slices.Sort(keys)
	s := object(properties, strings.Join(keys, " "))
	s["additionalProperties"] = false
	return s
}

// Response structs follow encoding/json, including promoted fields, nullable
// slices and omitempty. For commands, nested records may be partial.
func (d definitions) schema(t reflect.Type, input bool) spec {
	switch t.Kind() {
	case reflect.String:
		return spec{"type": "string"}
	case reflect.Int, reflect.Int64, reflect.Uint64:
		return spec{"type": "integer", "format": "int64"}
	case reflect.Float64:
		return spec{"type": "number"}
	case reflect.Bool:
		return spec{"type": "boolean"}
	case reflect.Pointer:
		return spec{"anyOf": []spec{d.schema(t.Elem(), input), {"type": "null"}}}
	case reflect.Slice:
		return spec{"type": []string{"array", "null"}, "items": d.schema(t.Elem(), input)}
	case reflect.Struct:
		name := strings.ToUpper(t.Name()[:1]) + t.Name()[1:]
		if input {
			name += "Input"
		}
		if _, ok := d[name]; !ok {
			d[name] = nil // model.Action.Rows is recursive
			props := spec{}
			var required []string
			for _, f := range reflect.VisibleFields(t) {
				if f.Anonymous || !f.IsExported() {
					continue
				}
				key, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
				if key == "-" {
					continue
				}
				if key == "" {
					key = f.Name
				}
				props[key] = d.schema(f.Type, input)
				if !input && !strings.Contains(opts, "omitempty") {
					required = append(required, key)
				}
			}
			d[name] = object(props, strings.Join(required, " "))
			if !input {
				d[name]["additionalProperties"] = false
			}
		}
		return ref(name)
	default:
		panic("unsupported wire type " + t.String())
	}
}

func platformSpec() spec {
	d := definitions{}
	out := func(v any) spec { return d.schema(reflect.TypeOf(v), false) }
	str, num, boolean := out(""), out(0), out(false)
	empty := exact(spec{})
	secret := spec{"type": "string", "format": "password", "writeOnly": true}
	key := spec{"type": "string", "description": "16 至 80 字节，每个操作唯一。原样重试时复用。"}
	id := exact(spec{"ID": str})
	roomState := out(workspace{})
	d["Problem"] = exact(spec{"code": str, "message": str, "requestId": str})
	d["Action"] = spec{"allOf": []spec{d.schema(reflect.TypeOf(model.Action{}), true),
		object(spec{"Key": key, "Op": choice(strings.Fields("归档 恢复 批量处理 设置 批量 房源 费率 租客 入住 出账 续签调租 抄表 换表 退租 换房 公摊 历史账单 杂费 收款 减免 退款 押金抵扣 退押金 冲正 报修 完工")...), "Revision": num}, "Op Key Revision")}}
	d["ResidentBill"] = exact(spec{"ID": str, "Kind": str, "Date": str, "Lines": out([]model.Line{}), "Due": num})
	d["ResidentState"] = spec{"oneOf": []spec{
		exact(spec{"Links": spec{"type": "array", "maxItems": 0}, "Notices": out([]notice{})}),
		exact(spec{
			"Links":   spec{"type": "array", "minItems": 1, "items": out(residentLink{})},
			"Current": out(residentLink{}), "Start": str, "End": str, "Closed": str,
			"Versions": out([]model.Version{}), "Deposit": num, "Meters": out([]model.Meter{}),
			"Bills":    spec{"type": "array", "items": ref("ResidentBill")},
			"Requests": out([]residentRequest{}), "Notices": out([]notice{}),
		}),
	}}
	d["Commerce"] = exact(spec{"Paid": num, "Refunded": num, "Difference": num, "Plans": out([]plan{}), "Orders": out([]serviceOrder{}), "Campaigns": out([]promotion{}), "Payments": out([]payment{})})
	d["SupportState"] = exact(spec{"Name": str, "Role": choice("客服"), "Tickets": out([]ticket{})})
	d["AdminState"] = exact(spec{
		"Name": str, "Role": choice("管理员"), "Tickets": out([]ticket{}), "Commerce": ref("Commerce"), "Growth": out(growth{}), "Channels": out([]source{}),
		"Counts": spec{"type": "object", "additionalProperties": num}, "Users": out([]directoryRow{}), "Organizations": out([]directoryRow{}),
		"NoticePage": num, "NoticeTotal": num, "Notices": out([]notice{}), "Templates": out([]noticeTemplate{}), "Events": out([]event{}),
		"LoginAlerts": out(middleware.LoginAlerts()), "Latency": out([]middleware.Latency{}),
		"Pool":   exact(spec{"Waits": num, "WaitMs": num, "Idle": num, "Closed": num}),
		"Health": exact(spec{"Requests": num, "Errors": num, "MeanMs": out(float64(0)), "Open": num, "InUse": num, "Max": num, "Heap": num, "Billing": num, "Failures": num, "LatestBilling": out(job.BillingRun{})}),
	})
	d["OperatorState"] = spec{"oneOf": []spec{ref("SupportState"), ref("AdminState")}}
	paths := spec{}
	cookie := func(name string) spec { return spec{"type": "apiKey", "in": "cookie", "name": name} }
	security := spec{"Landlord": cookie("rent_platform"), "Resident": cookie("rent_resident"), "Operator": cookie("rent_ops"), "MeterDevice": spec{"type": "http", "scheme": "bearer"}}
	parameter := func(in, name string, required bool, s spec) spec {
		return spec{"in": in, "name": name, "required": required, "schema": s}
	}
	rent := parameter("header", "X-Rent", true, choice("1"))
	queryID := parameter("query", "id", true, str)
	jsonMedia := func(s spec) spec { return spec{"application/json": spec{"schema": s}} }
	files := spec{}
	for _, mime := range []string{"image/jpeg", "image/png", "application/pdf"} {
		files[mime] = spec{"schema": spec{"type": "string", "format": "binary"}}
	}
	headers := spec{"X-Request-ID": spec{"schema": str, "description": "请求追踪编号"}}
	errorContent := jsonMedia(ref("Problem"))
	errorContent["text/plain"] = spec{"schema": str}
	components := spec{"schemas": d, "securitySchemes": security, "responses": spec{"Error": spec{"description": "应用错误返回 JSON。跨来源保护或代理可能直接返回纯文本。", "headers": headers, "content": errorContent}}}
	add := func(path, title, auth string, body, result spec, params ...spec) {
		method := "post"
		if collections[path] {
			method = "get"
		}
		tag := map[string]string{"Landlord": "房东", "Resident": "租客", "Operator": "运营", "MeterDevice": "设备", "": "公开"}[auth]
		sec := []spec{}
		if auth != "" {
			sec = append(sec, spec{auth: []string{}})
		}
		parameters := []spec{rent}
		if auth == "Landlord" {
			parameters = append(parameters, parameter("header", "X-Organization", path != "state", str))
		}
		parameters = append(parameters, params...)
		content := jsonMedia(result)
		if path == "proof" || path == "download" {
			content = files
		}
		responses := spec{"200": spec{"description": "成功", "headers": headers, "content": content}, "default": spec{"$ref": "#/components/responses/Error"}}
		op := spec{"summary": title, "operationId": strings.NewReplacer("/", "_", "-", "_").Replace(path), "tags": []string{tag}, "security": sec, "parameters": parameters, "responses": responses}
		if body != nil {
			media := jsonMedia(body)
			if path == "upload" {
				media = files
			}
			op["requestBody"] = spec{"required": true, "content": media}
		}
		paths["/api/v2/"+path] = spec{method: op}
	}
	for _, probe := range []string{"healthz", "readyz"} {
		r := spec{"204": spec{"description": "正常"}}
		if probe == "readyz" {
			r["503"] = spec{"description": "数据库不可用", "content": spec{"text/plain": spec{"schema": str}}}
		}
		paths["/"+probe] = spec{"get": spec{"operationId": probe, "tags": []string{"健康检查"}, "responses": r}}
	}
	add("trial", "隔离试算，金额单位为分，水电为千分单位", "", object(spec{"Rent": bounds(1, 100000000), "Water": bounds(0, 10000000), "Power": bounds(0, 10000000), "Paid": boolean}, "Rent"), exact(spec{"Lines": out([]model.Line{}), "Total": num, "Received": num, "Due": num}))
	token := spec{"type": "string", "pattern": listingToken.String()}
	add("listing-public/show", "获取公开房源", "", exact(spec{"Token": token}), out(publicListing{}))
	add("listing-public/book", "预约看房，仅首次预约回执可撤销", "", exact(spec{"Token": token, "Visitor": spec{"type": "string", "maxLength": 40}, "Phone": spec{"type": "string", "pattern": contactNumber.String()}, "Day": spec{"type": "string", "format": "date"}, "Slot": choice("上午", "下午", "晚上"), "Consent": spec{"const": true}}), exact(spec{"Receipt": token}))
	add("listing-public/cancel", "使用回执撤销预约", "", exact(spec{"Token": token, "Receipt": token}), empty)
	add("device/report", "上报候选读数，Observed 为 Unix 秒，Reading 为千分单位", "MeterDevice", exact(spec{"Observed": num, "Reading": bounds(0, 1000000000)}), empty)

	const owner = "Landlord"
	add("register", "创建组织并登录", "", object(spec{"Name": str, "Password": secret, "Organization": str, "Channel": str}, "Name Password Organization"), roomState)
	add("login", "房东登录或接受邀请", "", object(spec{"Name": str, "Password": secret, "Code": str, "OrganizationID": str}, "Name Password"), roomState)
	add("state", "恢复房东工作台", owner, nil, roomState)
	add("switch", "切换组织，成功后重新获取 state", owner, exact(spec{"OrganizationID": str}), empty)
	add("password", "修改密码并注销所有房东会话", owner, exact(spec{"Current": secret, "Password": secret}), empty)
	add("transfer", "管理员转交组织", owner, exact(spec{"Name": str, "Current": secret, "Confirm": choice("转交管理员")}), empty)
	for _, prefix := range []string{"", "resident/"} {
		auth := owner
		var logoutBody spec
		if prefix != "" {
			auth = "Resident"
			logoutBody = empty
		}
		add(prefix+"logout", "退出当前会话", auth, logoutBody, empty)
		add(prefix+"close", "注销账号", auth, exact(spec{"Current": secret, "Confirm": choice("注销账号")}), empty)
		add(prefix+"recover", "使用一次性恢复码重置密码", "", exact(spec{"Name": str, "Recovery": secret, "Password": secret}), empty)
		add(prefix+"recovery-code", "替换并返回一次性恢复码", auth, exact(spec{"Current": secret}), exact(spec{"Recovery": str}))
		add(prefix+"notice-read", "确认已读", auth, id, exact(spec{"Notices": out([]notice{})}))
	}
	member := exact(spec{"Name": str, "Role": choice("经办", "只读")})
	add("invite", "管理员邀请成员", owner, member, roomState)
	add("role", "管理员修改成员权限", owner, member, roomState)
	add("remove", "管理员移除成员", owner, exact(spec{"Name": str}), roomState)
	add("feedback", "提交反馈", owner, exact(spec{"Category": choice("使用问题", "功能建议", "故障反馈"), "Body": spec{"type": "string", "maxLength": 1000}}), roomState)
	add("preview", "预览账本变更，不写入", owner, ref("Action"), roomState)
	add("save", "按版本和幂等编号保存账本", owner, ref("Action"), roomState)
	add("upload", "上传原始文件，最多 8 MiB", owner, empty, roomState, queryID, parameter("query", "name", true, spec{"type": "string", "minLength": 1, "maxLength": 128}))
	add("identity", "管理员读取租客证件号", owner, nil, str, queryID)
	add("download", "管理员下载附件", owner, nil, nil, queryID)
	add("proof", "管理员按申请编号下载凭证", owner, nil, nil, queryID)
	bindingBody := exact(spec{"Lease": str, "Tenant": str})
	add("resident-invite", "管理员生成租客邀请", owner, bindingBody, roomState)
	add("unlink", "管理员解除租客绑定", owner, bindingBody, roomState)
	add("review", "管理员审核申请，明确选择受理或拒绝", owner, object(spec{"ID": str, "Approve": boolean, "Reply": spec{"type": "string", "maxLength": 512}}, "ID Approve"), roomState)
	add("device", "管理员管理抄表设备", owner, spec{"oneOf": []spec{
		exact(spec{"Op": choice("绑定"), "Lease": str, "Kind": choice("水表", "电表")}),
		exact(spec{"Op": choice("解除"), "ID": str}),
	}}, roomState)
	add("listing", "管理员管理招租和预约", owner, spec{"oneOf": []spec{
		object(spec{"Op": choice("发布"), "Room": str, "Title": str, "District": str, "Description": str, "Rent": bounds(1, 100000000)}, "Op Room Title District Rent"),
		exact(spec{"Op": choice("撤回"), "Token": token}),
		exact(spec{"Op": choice("处理预约"), "ID": str, "Status": choice("已联系", "已取消")}),
	}}, roomState)
	add("subscription", "管理员管理订阅，支付仅在本机模拟", owner, spec{"oneOf": []spec{
		object(spec{"Op": choice("试用", "下单"), "Key": key, "Tier": num, "Revision": num, "Coupon": str}, "Op Key Tier Revision"),
		exact(spec{"Op": choice("支付", "取消"), "ID": str}),
	}}, roomState)
	for path, v := range map[string]any{"rooms": model.Room{}, "tenants": model.Tenant{}, "leases": model.Lease{}, "meters": model.Meter{}, "bills": model.Bill{}, "entries": model.Entry{}, "repairs": model.Repair{}} {
		page, size := bounds(1, 1000000), bounds(1, 100)
		page["default"], size["default"] = 1, 20
		result := exact(spec{"Page": page, "Size": size, "Total": num, "Revision": num, "Items": spec{"type": "array", "items": out(v)}, "Versions": spec{"type": "array", "items": num}})
		add(path, "按组织分页查询 "+path, owner, nil, result, parameter("query", "page", false, page), parameter("query", "size", false, size), parameter("query", "id", false, str))
	}

	resident := ref("ResidentState")
	add("resident/login", "租客登录，首次绑定需要 Code", "", object(spec{"Name": str, "Password": secret, "Code": str}, "Name Password"), resident)
	add("resident/state", "查询当前或指定租约", "Resident", object(spec{"Org": str, "Lease": str, "Tenant": str}, ""), resident)
	add("resident/submit", "在租期间提交申请", "Resident", spec{"oneOf": []spec{
		object(spec{"Org": str, "Lease": str, "Tenant": str, "Key": key, "Kind": choice("缴费"), "Note": str, "Bill": str, "Amount": spec{"type": "integer", "minimum": 1}, "Proof": spec{"type": "string", "contentEncoding": "base64", "description": "原文件最多 4 MiB，支持 JPEG、PNG 和 PDF"}}, "Org Lease Tenant Key Kind Bill Amount Proof"),
		object(spec{"Org": str, "Lease": str, "Tenant": str, "Key": key, "Kind": choice("报修", "续租", "退租"), "Note": spec{"type": "string", "minLength": 1, "maxLength": 512}}, "Org Lease Tenant Key Kind Note"),
	}}, resident)
	operator := ref("OperatorState")
	add("admin/reconcile", "运营管理员逐单核对订单及支付退款流水", "Operator", object(spec{"ID": str, "Page": bounds(0, 1000000), "IssuesOnly": boolean}, ""), out(reconciliation{}))
	add("admin/statement", "运营管理员读取北京时间自然日的订阅流水，金额为有符号整数分", "Operator", exact(spec{"Day": spec{"type": "string", "format": "date"}}), out(dailyStatement{}))
	admin := func(path, title string, fields spec, required string) {
		fields["Search"], fields["NoticePage"] = str, bounds(0, 1000000)
		auth, result := "Operator", ref("AdminState")
		if path == "login" || path == "state" || path == "reply" {
			result = operator
		}
		if path == "login" {
			auth = ""
		}
		if path == "logout" {
			result = empty
		}
		add("admin/"+path, title, auth, object(fields, required), result)
	}
	admin("login", "运营登录，非演示环境需要六位动态码", spec{"Name": str, "Password": secret, "Code": str}, "Name Password")
	admin("state", "运营工作台、搜索和公告分页", spec{}, "")
	admin("logout", "退出运营会话", spec{}, "")
	admin("user", "管理员启停房东账号", spec{"ID": str, "Enabled": boolean}, "ID Enabled")
	admin("organization", "管理员启停组织", spec{"ID": str, "Enabled": boolean}, "ID Enabled")
	admin("reply", "按版本回复工单", spec{"ID": str, "Status": choice("处理中", "已解决"), "Reply": str, "Revision": num}, "ID Status Reply Revision")
	for path, title := range map[string]string{"publish": "管理员发布公告", "template": "管理员新增消息模板"} {
		fields := spec{"Title": spec{"type": "string", "maxLength": 80}, "Body": spec{"type": "string", "maxLength": 1000}, "Audience": choice("房东", "租客", "全部")}
		if path == "publish" {
			fields["Key"] = key
		}
		admin(path, title, fields, "Title Body")
	}
	for path, title := range map[string]string{"withdraw": "管理员撤回公告", "remove-template": "管理员删除模板", "refund": "管理员模拟退款", "disable-promotion": "管理员停用优惠码"} {
		admin(path, title, spec{"ID": str}, "ID")
	}
	admin("plan", "管理员调整套餐", spec{"Plan": object(spec{"Tier": num, "Revision": num, "Price": bounds(0, 10000000), "Trial": bounds(0, 90), "Rooms": bounds(1, 100000), "Members": bounds(1, 5000), "Storage": bounds(1, 100000)}, "Tier Revision Price Trial Rooms Members Storage")}, "Plan")
	admin("promotion", "管理员创建优惠活动", spec{"Campaign": object(spec{"Code": str, "Discount": bounds(1, 10000000), "Capacity": bounds(1, 1000000), "Days": bounds(1, 365), "Bonus": bounds(0, 90)}, "Code Discount Capacity Days")}, "Campaign")
	return spec{"openapi": "3.1.0", "info": spec{"title": "租易居多组织平台", "version": "2", "description": "金额单位为分，表数为千分单位。Cookie 由登录响应设置。平台不代收租金。错误及权限说明见 API接口文档.md。"}, "paths": paths, "components": components}
}

func TestPlatformOpenAPI(t *testing.T) {
	doc := platformSpec()
	checkPlatformRoutes(t, doc["paths"].(spec))
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if *writePlatformAPI {
		if err := os.WriteFile(platformFile, raw, 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	current, err := os.ReadFile(platformFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(current, []byte("\r\n"), []byte("\n")), raw) {
		t.Fatal("platform OpenAPI changed, run go -C backend test -count=1 ./internal/handler -run TestPlatformOpenAPI -args -write-platform-api")
	}
}
