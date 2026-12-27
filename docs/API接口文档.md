# 租易居 HTTP 接口

平台开发请导入 [OpenAPI 3.1 文档](openapi-platform.json)，家庭版使用[独立文档](openapi.json)。两套应用分别启动，账号、会话和数据库独立。

## 平台接入约定

在本机 8095 平台演示环境中，浏览器使用同源请求并保存 HttpOnly Cookie。测试工具需启用 Cookie 管理。房东工作台使用 `rent_platform`，租客使用 `rent_resident`，运营使用 `rent_ops`。三者不能互换。设备上报使用独立 Bearer 密钥。切勿在日志、地址或共享的接口示例中保存会话和密钥。

1. 先请求 `GET /readyz`，数据库可用时返回 204。健康检查无需业务请求头。
2. 平台 API 请求统一带 `X-Rent: 1`。除原始文件上传外，按文档使用 JSON。租客和运营端即使无参数也提交 `{}`。
3. 房东登录后保存响应的 `OrganizationID` 并放入后续请求头 `X-Organization`。切换组织后先不带旧组织头请求 `state`。账本写入使用新的 `Revision`，同一次写入重试保留原请求体和 `Key`。
4. 审核申请的 `Approve` 和运营启停账号、组织的 `Enabled` 都必须显式传 JSON 布尔值。传 `false` 分别表示拒绝或停用，缺省和 `null` 返回 422，保留原状态。
5. 业务错误返回 `code`、`message` 和 `requestId`，后者与响应头 `X-Request-ID` 一致。401 需登录，403 需检查权限或来源，409 需核对当前组织，422 需核对输入、角色和版本，429 按 `Retry-After` 等待。代理和跨来源保护可能返回纯文本。

## 维护平台接口文档

在仓库根目录运行以下命令。字段模型来自 Go 类型，路径、动作和权限说明在[生成器](../backend/internal/handler/openapi_test.go)中维护。更新接口时同步修改生成器及集成用例，重新生成并提交 JSON。常规 Go 测试只比对文档和现有路由，不写文件。

```powershell
go -C backend test -count=1 ./internal/handler -run TestPlatformOpenAPI -args -write-platform-api
go -C backend test -count=1 ./...
npm.cmd --prefix frontend ci
npm.cmd --prefix frontend run types:generate
npm.cmd --prefix frontend run types:check
npm.cmd --prefix frontend run build
node tests/integration/contract.mjs
```

`types:generate` 从平台 OpenAPI 生成 [TypeScript 声明](../frontend/src/types/platform.d.ts)，和 JSON 一并提交。普通构建读取已提交的声明，持续集成先用 `types:check` 检查是否过期。前端以严格模式编译，[编译用例](../frontend/types.test.ts)检查错误金额类型、缺失的版本、审核决定、凭证及权限越界读取。类型检查只覆盖开发阶段，运行时数据仍由服务端校验和集成测试核对。

家庭版与平台版共用房源、合同、账单等字段。前端在[会话存储](../frontend/src/stores/session.ts)中将两版共用的空集合转为空数组，组织和订阅等平台专属字段允许缺省。租客账单仅在返回 Current 时读取，运营财务与监控数据仅在角色为管理员时读取。

完整校验需要 Docker Desktop、Go、Node 和 Edge。以下步骤向 8095 演示库写入虚构数据，另建临时 HTTPS 环境验证全局套餐调整等操作。每轮使用独立编号，覆盖记录在 `.local`，仅保存请求方法和规范路径。接口覆盖要求每个业务入口至少有一次成功调用。JSON 结构与文件响应类型参与检查。权限、限额和金额计算仍由各场景断言核对。

```powershell
$env:RENT_CONTRACT_RUN = [guid]::NewGuid().ToString("N")
try {
    ./scripts/demo.ps1 start -Platform
    node scripts/tls-test.mjs
    if ($LASTEXITCODE) { throw "HTTPS 验收失败" }
    ./scripts/demo.ps1 test -Platform
    node tests/integration/contract.mjs --coverage
    if ($LASTEXITCODE) { throw "接口覆盖不完整" }
} finally {
    Remove-Item Env:RENT_CONTRACT_RUN
}
```

## 公开体验

平台根路径为官网，/trial 为试算，/help 为帮助中心。POST `/api/v2/trial` 带 X-Rent 请求头，无需会话。Rent 为分，Water 和 Power 为千分之一吨和千分之一度，Paid 为是否模拟全额收款。响应含 Lines、Total、Received、Due。每次请求仅在内存中构造一间虚构房并通过家庭版业务模型计算。

## 多组织平台

前缀为 `/api/v2/`。全部请求带 `X-Rent: 1`。注册、登录后保存 HttpOnly 会话 Cookie，后续请求带响应的 OrganizationID 作为 X-Organization。首次恢复会话可直接 POST state。组织不一致返回 409，未登录返回 401。请求体里的组织 ID 不能改变业务归属。

| 方法与路径 | 输入与行为 |
| --- | --- |
| POST register | Name、Password、Organization，可选 Channel。创建组织和管理员并登录。 |
| POST login | Name、Password，可选 OrganizationID。接受邀请时提供 Code，原账号须使用原密码。 |
| POST switch | OrganizationID。校验已激活成员关系，更新会话后重新获取 state。 |
| POST invite、role、remove | 管理员管理本组织成员。邀请或改权用 Name 与 Role，移除只用 Name。邀请有效 24 小时，改权和移除注销对应组织会话。 |
| POST password、logout | 修改本人密码并注销所有会话，或仅退出当前会话。平台没有家庭版的管理员重置接口。 |
| POST preview、save | 与下方家庭版 Action 结构相同。Key 为 16～80 字节。同组织同账号原样重试返回当前状态，改动请求内容须换新 Key。 |
| POST upload、download、identity | 参数沿用家庭版，上传目标须存在于当前组织，下载和查看证件限本组织管理员。 |
| GET rooms、tenants、leases、meters、bills、entries、repairs | 支持 page、size 和可选 id。默认每页 20 条，上限 100。返回 Page、Size、Total、Revision、Items 和逐行 Versions。 |

## 账号注销与权限交接

以下均用 POST 和 X-Rent 请求头，房东请求同时携带 X-Organization。

- `/api/v2/transfer` 提交 Current 本人密码、Name 目标成员账号、Confirm 固定为「转交管理员」。仅当前管理员可转交给已激活且启用的其他成员。成功后原管理员变为经办，双方当前组织会话失效。
- `/api/v2/close` 和 `/api/v2/resident/close` 提交 Current 与 Confirm，确认文字为「注销账号」。前者退出全部组织，仍管理有其他成员、房源或订单的组织时整体拒绝。后者解除所有租约授权，不变更合同状态。成功返回空对象，清除该身份的全部会话和恢复码。
- 运营管理员响应中的 LoginAlerts 为最近 15 分钟最多 100 条异常记录，包含 Portal、RequestID、Status 和时间戳 At。客服无权查看。

## 自动出账监控

运营管理员调用 `POST /api/v2/admin/state` 获取 `Health`。客服没有此字段。以下数据仅反映当前服务进程，重启后清零。时间为 Unix 秒。

| 字段 | 含义 |
| --- | --- |
| Billing | 最近一次完成组织扫描且没有任何组织失败的结束时间，零表示尚无成功记录 |
| Failures | 累计失败的组织处理次数，加上读取组织列表失败的次数。后续成功不会清零 |
| LatestBilling.StartedAt、FinishedAt | 本轮起止时间。都为零表示等待首次扫描，只有开始时间表示正在扫描 |
| LatestBilling.Scanned、Failed | 本轮尝试处理的组织数及其中失败数，后者包含事务已回滚的组织 |
| LatestBilling.Issued | 本轮已确认事务提交成功的新增房租账单数 |
| LatestBilling.ScanFailed | 组织列表读取中断时为 true。此时可能有组织尚未检查 |

开始时发布起始时间，结束后一次性发布整轮计数。没有结束时间时不能把零错误解释为成功。接口不返回组织标识、租约内容或金额。

## 自助找回密码

房东使用 `/api/v2/`，租客使用 `/api/v2/resident/`。两端都使用 POST 并提供 X-Rent 请求头。运营和家庭账号不使用这组接口。

- 登录后调用 `recovery-code`，提供 Current 当前密码，房东需携带 X-Organization。成功返回仅本次可见的 Recovery，响应禁止缓存。新码替换旧码。
- 无需登录调用 `recover`，提供 Name、Recovery 和 Password 新密码。成功返回空对象并使该身份全部会话失效，需重新登录。无效、已使用、过期或停用统一拒绝。重置请求受频率限制，禁止在 URL 或日志中传递恢复码。

## 设备读数

组织管理员 POST `/api/v2/device`，沿用组织会话和请求头。绑定提交 Op 为“绑定”、Lease 为在租合同 ID、Kind 为“水表”或“电表”。响应仅当次携带 DeviceSecret。解除提交 Op 为“解除”和设备 ID。设备列表 Devices 返回 ID、Lease、Kind、Observed 和 Reading。

网关 POST `/api/v2/device/report`，带 `X-Rent: 1` 和 `Authorization: Bearer <设备密钥>`。JSON 中 Observed 为 Unix 秒，允许过去 24 小时至未来 60 秒。Reading 为累计吨数或度数乘以 1000 的整数，范围 0 至 1000000000。相同时间相同值可重试，拒绝倒序、同一时刻不同值和读数回退。上报仅更新候选读数，入账仍走 preview 和 save。

## 招租与预约

房东管理员 POST `/api/v2/listing`，沿用组织请求头。发布传 Op 为“发布”、Room、Title、District、Description 和 Rent（分）。撤回传 Op 为“撤回”和 Token。处理预约传 Op 为“处理预约”、ID 和 Status（已联系或已取消）。只有本组织管理员可在工作台的 Listings 和 Viewings 中获取分享标识和预约资料。

匿名 POST `/api/v2/listing-public/show` 和 `/api/v2/listing-public/book` 需要 X-Rent 请求头和 JSON 字段 Token。前者仅返回四个公开字段，后者另传 Visitor、Phone、Day、Slot 和 Consent。未发布、停用或下架统一返回 404。重复与首次提交均返回新的 Receipt 字符串，只有首次提交的回执能撤销该预约。回执应私密保存，禁止放入 URL 或日志。

匿名 POST `/api/v2/listing-public/cancel` 带 X-Rent、Token 和 Receipt。有效格式的回执无论是否匹配都返回空对象，重复调用不会影响其他预约。房东可将已联系的预约改为已取消。取消、下架或超过看房日后 7 天的预约不再出现在 Viewings 中。

## 会员与交易

未启用本地支付模拟时，付费下单请求返回 422，不写入待支付订单。试用仍按套餐规则校验。平台 SECURE=1 模式禁止启用模拟支付。

房东管理员 POST `/api/v2/subscription`，沿用组织请求头。Op 取试用、下单、支付、取消。前两项需传 Tier、套餐 Revision 和唯一 Key，下单可附 Coupon。支付与取消仅传订单 ID 和 Op，金额只按服务器报价。待支付订单 30 分钟有效。工作台 Subscription 返回当前套餐、用量、试用状态与最近 100 笔订单。到期时间为 UTC。

运营管理员 POST `/api/v2/admin/` 下的 plan、promotion、disable-promotion、refund。Plan 包含 Tier、Revision、Price（分）、Trial（天）、Rooms、Members、Storage（MB）。Campaign 包含 Code、Discount（分）、Capacity、Days、Bonus（天）。停止活动与退款使用 ID。Commerce 返回套餐、活动、最近 200 笔订单与流水及全量核对差额。支付和退款只支持显式启用的本地模拟，不提供外部支付回调。

### 订阅对账

以下两个接口使用运营管理员会话。缺少有效会话返回 401，客服调用返回 403。金额均为整数分。每次请求读取独立快照，翻页期间若有新交易，应重新核对。

- `POST /api/v2/admin/reconcile` 接受可选的 `ID`、`Page` 和 `IssuesOnly`。ID 为空时查全部，否则按完整 32 位十六进制订单号查询。Page 允许 0 至 1000000，默认第 1 页，越过末页时返回末页。每页 20 笔，按创建时间、订单号倒序排列。Checked 和 Problems 分别为筛选异常前的订单数和异常数。Total 是应用 IssuesOnly 后的记录数。Items 中的 Paid 和 Refunded 按支付与退款正向金额展示，Difference 为实际流水净额减去订单应留净额。Issue 非空时显示首个异常原因。模拟退款在组织和订单加锁后重新核对，异常返回 422。
- `POST /api/v2/admin/statement` 提交 `{"Day":"2025-02-02"}`，按北京时间当日零时至次日零时前读取流水。返回 Day 和 Items，每条含 Order、Kind（支付或退款）、Amount（支付为正，退款为负）。日期限 1900 至 2199 年。无效日期、数据库当前时间与 UTC 不符、流水格式异常或单日超过 10000 条时返回 422，不返回截断结果。成功读取后记录操作和日期。CSV 解析和差异导出见[操作说明](../README.md#核对订阅订单与日流水)。

## 站内通知

运营管理员使用 POST `/api/v2/admin/` 下列操作。客服不可管理模板、发布或查看回执统计。

| 操作 | 参数与行为 |
| --- | --- |
| template | 提交 Title、Body 和 Audience，保存独立模板。标题最多 80 字，正文最多 1000 字。 |
| remove-template | 提交模板 ID。已发布内容不受影响。 |
| publish | 提交 Title、Body、Audience 和 Key。Audience 取房东、租客或全部，缺省为房东。同一发布者以相同 Key 和内容重试只发布一条，改动内容须使用新 Key。Key 为 16 到 80 字节，兼容旧客户端时缺省由服务端生成，无法跨请求去重。 |
| state | NoticePage 从 1 开始，返回 Templates、NoticeTotal、NoticePage 和每页最多 50 条 Notices。每条含范围、发布时间、撤回状态，Readers 缺省为 0。 |
| withdraw | 提交公告 ID，撤回后保留运营记录，停止向用户返回。 |

房东 POST `/api/v2/notice-read`，租客 POST `/api/v2/resident/notice-read`，携带各自登录会话和公告 ID。房东另需 X-Organization。返回当前账号的 Notices，Read 表示是否主动确认，重复提交不增加已读人数。无权查看、已撤回或不存在的公告统一拒绝。两个入口的 state 均返回当前身份可见的最新 50 条有效公告。

## 运营后台

管理员响应的 Growth 提供以下汇总值，客服无权访问。时间窗口以数据库当前时间为准。

| 字段 | 口径 |
| --- | --- |
| Organizations、Billed、Paid | 至少有一个已激活成员的组织数、其中存在账单的组织数、其中有金额大于零且状态为已支付的订阅订单的组织数。按组织去重，包括暂时停用的组织。 |
| Active、Previous、Retained | 最近 7 天有人工操作的组织数、此前 7 天活跃的组织数、两者交集。留存分母为 Previous。 |
| Payments30、Refunds30 | 近 30 天模拟支付与模拟退款流水总额，均为正向金额，单位分。包含对更早支付的退款。 |

Channels 按来源返回 Channel、Registrations、Billed、Paid。Registrations 统计组织数，最多返回 50 个渠道。Growth 使用全量数据。

管理员响应的 Latency 按固定业务分组返回 Group、Samples、Errors 和 P95ms。每组统计当前进程最近 15 分钟最多 512 个已完成请求，Errors 只统计 HTTP 5xx，P95ms 为服务端第 95 百分位处理时间。Pool 返回累计等待次数 Waits、累计等待毫秒 WaitMs、当前空闲连接 Idle 和因超过空闲上限关闭的累计连接数 Closed。客服不返回这两项。进程重启会重置指标。

平台模式下 POST `/api/v2/admin/` 后接操作名，沿用 X-Rent 请求头。login 接收 Name、Password、Code。Code 为六位动态码字符串，保留前导零，允许相邻一个时间步，同一账号同一时间步只接受一次。仅本机显式演示模式下未配置且未成功启用双因素的账号可留空。失败返回 401。

state 可传 Search 按名称或编号查询。logout 撤销运营会话。客服仅可查看工单和调用 reply，提交 ID、Status、Reply 与 Revision。管理员可调用 user 或 organization，提交 ID、Enabled，或用 publish 提交 Title、Body，用 withdraw 提交公告 ID。房东通过 `/api/v2/feedback` 提交 Category 和 Body。房东工作台返回本人最近 50 条工单与有效公告。

## 租客服务

使用 POST 和 X-Rent 请求头。房东管理员通过 `/api/v2/resident-invite` 和 `/api/v2/unlink` 提交 Lease、Tenant。通过 proof?id=申请编号 下载凭证，通过 review 提交 ID、Approve 和 Reply。合同授权仅限所选入住人。

租客使用独立 Cookie，前缀为 `/api/v2/resident/`。login 提交 Name、Password，首次绑定还需 Code。state 可带 Org、Lease 和 Tenant 选择已绑定租约。submit 提交上述三项、Key、Kind 和 Note。缴费另带 Bill、Amount（分）和 Proof（Base64，原文件不超过 4 MB）。logout 注销租客会话。

## 家庭版

批处理使用 Op 为“批量处理”的 Action，Rows 提交 1 至 500 条同类抄表、出账或已有房源修改操作。同一对象不可重复，任一行失败整批回滚。归档和恢复使用单独的 Op 和房间 ID，需管理员权限。归档前须退租、结清账单和押金并完成维修。


全部接口位于 /api/，使用 POST，要求请求头 X-Rent 为 1。同源浏览器使用 HttpOnly 会话 Cookie。除文件上传外，请求体为 JSON。返回字段使用 Go 结构体原名，详见 [DTO](../backend/internal/dto/api.go) 和 [业务模型](../backend/internal/model/model.go)。

| 路径 | 输入与行为 |
| --- | --- |
| login | Name、Password。激活时加 Code。首个账号用初始化码，其余账号用邀请码。 |
| logout | 注销会话。 |
| password | Current 和 Password。成功注销本人全部会话，返回空对象。 |
| reset | 管理员提交非管理员成员 Name。立即停用旧密码和会话，返回有效期 30 分钟的单次 Invite，供 login 的 Code 使用。 |
| state | 返回当前权限可见的数据、Me 与 Revision。 |
| invite、role、remove | 管理员传 Name。邀请和改权另传 Role（经办或只读）。邀请码 24 小时有效。 |
| preview | 提交 Action，返回操作后的预览。 |
| save | 按预览时的 Key 和 Revision 提交，返回最新状态。 |
| upload?id=目标ID&name=文件名 | 直接上传 JPG、PNG 或 PDF 字节，最多 8 MB，文件名需 URL 编码。 |
| download?id=附件ID | 管理员下载附件，返回文件字节。 |
| identity?id=租客ID | 管理员查看证件，返回 JSON 字符串并留痕。 |

## 业务操作

V1.1 开发版可查阅 [OpenAPI](openapi.json)。GET /healthz 进程正常时返回 204，GET /readyz 检查数据库连接，成功返回 204，失败返回 503。API 响应提供 X-Request-ID，错误 JSON 含 code、message、requestId，反馈问题时可附请求编号。

Op 为操作名。Key 使用新 UUID，故障重试沿用原值。Revision 取自最近一次读取。示例为预览新增房间，实际请求需替换编号及版本。

~~~json
{"Op":"房源","Key":"6dddf706-2be1-46b7-913e-326d2dabc78a","Revision":0,"Room":{"Building":"一号楼","Floor":"1","No":"101","Rent":150000,"Water":"3","Power":"0.6"}}
~~~

入住传 Lease、People 和初始 Meter。抄表与退租传合同 ID、Date、Meter。收款传账单 ID、Date、Amount 与 Method。详细规则见 [actions.go](../backend/internal/model/actions.go)。

401 表示需重新登录。422 表示数据校验或权限未通过，版本冲突时重新读取并核对变更。500 表示服务错误，核实流水后使用同一 Key 重试。
