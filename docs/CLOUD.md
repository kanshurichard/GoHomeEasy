# 自动开通和管理云端

只需要选择一家。平台提供的 HTTPS 地址可直接用于订阅。两条路径都使用应用自己的密钥控制访问，任何持有订阅链接的人都能读取代理凭据。请先确认手机网络能访问提供商的地址，并了解资源费用。

## 开通之前

| 选项 | 部署时需要 | 新建的资源 |
| --- | --- | --- |
| 菜单 4 → 5　Cloudflare | 自定义 API Token。只给目标账号 Workers Scripts Edit、Workers KV Storage Edit。手填 Account ID 时无需 Account Settings Read | 一个 Worker 和一个 KV 命名空间。使用已启用的 workers.dev 子域 |
| 菜单 4 → 6　AWS | 商用区域、Access Key ID、Secret Access Key，使用临时身份时再提供 Session Token。也可使用同机已登录的 AWS CLI v2 | 一个 CloudFormation 堆栈，包含按用量计费的 DynamoDB 表、Lambda、执行角色、HTTP API 和调用许可 |

Cloudflare 可从 [Token 页面](https://dash.cloudflare.com/profile/api-tokens) 创建短期、单账号令牌。如果自动查找返回多个账号，需指定目标 Account ID。首次请先在控制台完成 [workers.dev](https://developers.cloudflare.com/workers/configuration/routing/workers-dev/) 设置。程序使用 [Workers 上传接口](https://developers.cloudflare.com/workers/configuration/multipart-upload-metadata/) 绑定 KV 和两个密钥。

AWS 推荐临时身份，避免使用根账号。部署身份需要 CloudFormation CreateStack、DescribeStacks，以及模板中 DynamoDB 表、Lambda 函数与调用许可、API Gateway V2 API、IAM 角色与内联策略的创建、查询、标记、回滚删除和 iam:PassRole 权限。具体资源见源码 cloud/stack.json。Lambda 执行角色只有目标表的 GetItem 和 UpdateItem。若组织禁用 IAM 创建，改用管理员预配的资源和手动部署。已有命令行身份时可使用 [AWS CLI 导出临时凭据](https://docs.aws.amazon.com/cli/latest/reference/configure/export-credentials.html)，程序不会打印它们。

## 安全和验收

- 不要把云账号密钥、带参数的订阅网址或截图发到公开群或聊天。仅在可信终端输入。使用后可撤销部署令牌。云平台本身仍保留生成的读写密钥和节点凭据。
- 每次开通生成唯一资源名 ghe- 加随机字符。已连接云端时会拒绝再创建。不会自动接管或更新已有 Worker、表或堆栈。
- 创建后先验证不带密钥及使用写密钥读取都返回 403，只有读密钥可读取空订阅（204）。检查通过才连接本机。再查看菜单是否显示「已同步」和正确的节点数，最后在移动网络验证。
- 自动部署在配置目录保存一份仅文件所有者可读的 ghe-随机字符.json，含地址和订阅读写密钥，不含云账号凭据。备份时应加密，退役时清理。首次安装无需手动打开该文件。

## 中断、重试和清理

如果外网检查超时或本地配置同时被修改，先核实同名资源是否已经存在。只有确认本机记录的 URL 在自己名下、权限和功能正常后，再运行下方命令。不要反复新建资源。

```sh
gohomeeasy cloud < /etc/gohomeeasy/ghe-替换为实际编号.json
gohomeeasy status
```

菜单 4 → 3 只会停止本机上报。**断开、卸载或撤销部署令牌都不会自动删除云端资源**。确认不再使用且已备份所需数据后，Cloudflare 在控制台删除该名称对应的 Worker 和 KV。AWS 在所选区域的 CloudFormation 查看同名堆栈事件和资源，再删除整个堆栈。这会一并移除其中的表和订阅数据。请检查是否有残留资源和费用。
