# P1-01 · 独立制品契约

[总体方案](../p0-analysis/design.md) · [开发任务](../backlog.md) · [#28](https://github.com/opsre/gos/issues/28) · [Go 领域模型](../../../internal/domain/artifact/artifact.go)

制品仓库配置负责“去哪里取”，制品负责“取到什么”，来源回答“为什么信任这一份”。同样的内容允许多条来源与多处存放。[登记接口](../../../internal/interfaces/http/artifact_registration_handler.go)已接入开发分支，依赖[独立存储](storage.md)；没有绑定时拒绝写入。

## 身份与约束

| 对象 | 身份和不变量 |
| --- | --- |
| 内容 | 不透明 ID；应用 + 类型 + SHA-256 唯一，镜像取 manifest/index，文件取原始字节。域内统一小写 64 位十六进制。只有缺省摘要可待补证，非法非空值拒绝。 |
| 位置 | 内容 + 仓库 ID + 相对路径 + 对象版本。仓库 ID 指向授权配置，不能传入 URL、查询参数或凭据。 |
| 来源 | 应用 + 来源类型 + 尝试或导入批次 ID + 产出名唯一；保留首次声明、操作者、版本和代码修订。重试执行要换尝试 ID。不同来源不共享核验结果。 |
| 请求 | 应用 + 身份 + 登记动作 + Idempotency-Key 唯一。身份取自服务端，重放前重新鉴权；名称排序和摘要规范化后计算指纹。相同键改输入或同来源同名称改声明均冲突，不能覆盖。 |
| 核验 | 对来源与位置追加证据，区分 missing_digest、pending、verified、unavailable、mismatch、untrusted。登记回执是初始结果，不代表当前可部署；缺证据时不放行。 |

[规范化](../../../internal/domain/artifact/registration.go)不改写调用者的入参。标识区分大小写，以字母或数字起始，另允许下划线、点、冒号、短横；应用、主体与仓库 ID 最长 64 字节，来源 ID、请求键和产出名最长 128 字节。每次登记 1–100 个具名结果，原子提交。纯检查 CI 可无产出，此时不调用登记。文件大小为非负整数，未知与零字节不同。位置和摘要自报不能替代核验。

## 镜像定位（[P1-03](https://github.com/opsre/gos/issues/30)）

[镜像声明](../../../internal/domain/artifact/image.go)使用已配置的仓库 ID 和小写相对路径，不能内嵌主机凭据、标签或摘要。digest 为 sha256: 后接 64 位十六进制，可另带标签及 os/arch[/variant]。核验时按仓库 ID 和 path@sha256:… 读取；标签漂移后通过原来源 ID 获取的引用不变。只有标签的声明可以留待补证，但不能解析为固定引用。定位成功不等于已经查验远端或获准部署。

## 文件定位（[P1-04](https://github.com/opsre/gos/issues/31)）

[文件声明](../../../internal/domain/artifact/file.go)记录仓库 ID、相对对象键、可选对象版本、格式、大小与 SHA-256。格式统一小写，文件无需压缩。FilePin.Match 流式核对原始字节，不解压；大小为零与未知不同。完整读取后不符与读取中断是不同结果。历史定位不会因同名对象被覆盖而改变，但能否再取到原文件取决于存储保留策略。核验内容不代表来源可信。

## 登记授权（[P1-05](https://github.com/opsre/gos/issues/32)）

使用登录会话，应用和用户均须启用。构建上报使用应用范围 artifact.register，外部导入使用 artifact.import。平台内部 BindArtifactAttempt 绑定应用、尝试、上报主体和修订；普通客户端没有创建授权的路由，P1 用模拟生产端验证，实际调度接入在 P4。外部批次不能携带尝试 ID。MCP 未增加写工具，P5 复用同一用例。

在隔离 v2 环境的服务配置顶层声明允许的逻辑仓库及路径范围，例如：

```json
{
  "artifact_bindings": [
    {"application_id":"shop","kind":"image","repository_id":"images","prefix":"shop"},
    {"application_id":"shop","kind":"file","repository_id":"packages","prefix":"42"}
  ]
}
```

prefix 为相对目录，按完整目录段匹配；空值表示整个逻辑仓库。批次所有输出都须满足绑定，即使管理员也不能绕过绑定。此处不配置真实端点或凭据。1 MiB 以内 JSON，200 返回初始回执，400 入参或请求键无效，401 未登录，403 权限/绑定不足，404 应用不存在，409 请求或来源冲突，500 内部失败。重放复用原请求键并重新鉴权。

## 接口示例

POST `/api/v2/apps/shop/artifact-registrations`，请求头 `Idempotency-Key: req-42`。[CI 双产出示例](../p0-analysis/design.md)中镜像 digest 带 sha256: 前缀，文件 sha256 不带。响应以名称索引：

```json
{
  "id": "reg-42",
  "outputs": {
    "server-image": {"originId": "org-i", "artifactId": "art-i", "locationId": "loc-i", "state": "pending"},
    "server-jar": {"originId": "org-j", "artifactId": "art-j", "locationId": "loc-j", "state": "pending"}
  }
}
```

外部登记使用新请求键和独立批次，不接受伪造的尝试 ID。下例无摘要，只保存待补证声明及来源 ID，不分配内容和位置 ID。

```json
{
  "source": {"kind": "external", "batchId": "import-9"},
  "outputs": [{"name": "offline", "type": "file", "repositoryId": "packages", "objectKey": "imports/demo.zip", "format": "zip"}]
}
```

未登录、越权、不可见、输入非法和内容冲突应明确区分；普通登记不得写入核验结果。P1-05 对接应用、仓库及生产尝试授权，P1-09/10 落实核验与补证，P1-12 复核权限及引用保护。不接受 v1 发布单号或 URL 作为身份证据。

## 按名取回（[P1-06](https://github.com/opsre/gos/issues/33)）

BuildOutputs 在应用范围检查 artifact.view 后按尝试 ID 和名称集合精确读取 CI 产出；不取首条、不匹配外部批次。纯检查可声明空集合。重复名拒绝，缺少任一必需结果或仅有缺摘要声明时返回 ErrMissingOutput，不返回部分结果。取得制品 ID 并不表明已核验或允许部署。

## 外部批次（[P1-07](https://github.com/opsre/gos/issues/34)）

外部登记按应用和 batchId 固定原始导入人及 revision（如果提供）。同一导入人允许追加其他具名产出，不得修改既有声明。其他人不能借用该批次，需使用新批次。登记不写 CI 授权、不得自证可信、不能继承同摘要其他来源的核验。

## 追溯（[P1-08](https://github.com/opsre/gos/issues/35)）

GET `/api/v2/apps/{app}/artifacts/{id}/origins` 需 artifact.view。按不透明来源 ID 稳定分页，limit 默认 20、最大 100；下一页传 after=上页 next，末页省略 next。items 保留登记时的来源、修订（若有）、操作者、产出声明、仓库位置和时间，不读取旧发布表、凭据或当前应用配置补全历史。版本标签与 revision 都是记录的声明，不是已经核验的证据。跨应用请求拒绝，范围内无此制品返回 404。

## 内容核验（[P1-09](https://github.com/opsre/gos/issues/36)）

[核验用例](../../../internal/application/usecase/artifact_verify.go)要求 artifact.verify 和应用仓库绑定。由平台提供 ContentReader，文件读原始字节，镜像按固定摘要读 manifest/index。读取失败记 unavailable，完整读取后大小或摘要不符记 mismatch，字节核对通过只记 content_matched，不直接获得部署资格。无摘要不发起读取。模拟读取器用于阶段验证，真实仓库协议尚未接入。

[证据链](../../../internal/infrastructure/persistence/sqlrepo/artifact_registry_check.go)按来源保存原始核验人、时间、实测大小与摘要，新的结论只能追加，每条记录最多有一个后继。并发或迟到的过期结果返回冲突。登记回执不随核验变化。

## 来源核验（[P1-10](https://github.com/opsre/gos/issues/37)）

VerifyOrigin 只接受独立核验人，重新读取内容；CI 额外复核平台尝试授权。由平台注入 SourceVerifier，针对具体来源、定位及实测内容提供证据 ID 和有效期。无有效证据时记 untrusted；有效才记 verified。Check.Allows 必须使用当前证据和对应的来源，过期时拒绝，不能跨来源继承。验证通过只是必要条件，部署仍须现查权限、可用性和审批。禁止通过普通 API 提交可信结论。

初始缺摘要的声明保持不变；补齐内容时以新尝试或新导入批次独立登记和核验，不能将今天的验证结果回填到旧声明。现阶段只接入模拟证明服务，尚不具备真实仓库与签名服务的生产准入能力。

## 生命周期（[P1-12](https://github.com/opsre/gos/issues/39)）

登记、外部导入、读取、核验、停用分别检查 artifact.register / import / view / verify / disable。内部 Disable 追加一次停用事实，记录首个操作者和时间，没有物理删除或级联清理入口。EligibleOrigin 检查当前绑定、具体来源核验、证据有效期与内容停用状态，停用不改变历史查询结果。P2 仍须校验部署权限和审批，执行前重新核对。核验和停用暂不提供对外写路由。

## 制品目录（[P1-11](https://github.com/opsre/gos/issues/38)）

- GET `/api/v2/artifact-apps` 返回当前用户可查看、已绑定且启用的应用 ID 到名称的映射。
- GET `/api/v2/apps/{app}/artifacts` 支持 type=image/file、source=ci/external、version 精确匹配、limit 与 after。按来源 ID 分页，单行是一条具名产出，包含待补证声明。通过制品 ID 查看同一内容的其他来源。列表和详情均按当前证据显示状态，过期或停用单独标明。
- [前端](../../../frontend/src/views/artifact/ArtifactCenterView.vue)入口 /artifacts 仅需 artifact.view，不继承发布或制品库管理权限。取代旧发布单目录、URL 下载及单据元数据增删。制品库配置页和 v1 发布单详情不属于本次替换。
