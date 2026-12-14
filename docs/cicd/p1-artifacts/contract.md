# P1-01 · 独立制品契约

[总体方案](../p0-analysis/design.md) · [开发任务](../backlog.md) · [#28](https://github.com/opsre/gos/issues/28) · [Go 领域模型](../../../internal/domain/artifact/artifact.go)

制品仓库配置负责“去哪里取”，制品负责“取到什么”，来源回答“为什么信任这一份”。同样的内容允许多条来源与多处存放。下列接口是 P1-05 的契约输入，不代表已开放路由。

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
