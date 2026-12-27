# 从注册账号到手机第一次刷新订阅

[返回中文上手指南](../README_CN.md) · [English](CLOUD_EN.md)

只选一家。家里或手机常用中国大陆网络，先看 [AWS 新加坡](#aws)。两端都在大陆以外、访问 workers.dev 正常，推荐更简便的 [Cloudflare](#cf)。已经有正常使用的云端，直接在向导第 3 步选「已有云端」，不要重复开通。如果有自己的 Cloudflare 域名和路由，可直接填写测试过的自定义 HTTPS 地址。

### 先分清三种密钥

| 你看到的名称 | 在哪里用 | 用完怎么办 |
| --- | --- | --- |
| Admin | 登录路由器网页 | 只留给管理员 |
| AWS 访问凭据、Cloudflare API Token | 仅在自动开通时输入，让程序替你创建资源 | 成功后可撤销。手动上传 AWS 模板用不到这类密钥 |
| WriteKey / SECRET_KEY 与 ReadKey / READ_KEY | 第一把给路由器更新节点，第二把给手机读取订阅 | 长期保管，两把用不同的随机值。自动开通时程序会生成并保存 |

**不要把支付信息、验证码、密码、密钥、订阅链接或二维码发给他人或 AI 助手。** 在自己的终端或已核对证书指纹的局域网 HTTPS 后台操作。云端会保存节点地址和代理凭据。两家都有计费规则，具体以自己的账户、套餐、用量和账单为准。

<a id="aws"></a>
## A　中国大陆用户先试 AWS 新加坡

### 第一次注册 AWS

1. 打开 [AWS 国际站](https://aws.amazon.com/)，选 **Create an AWS Account**。填写能收信的邮箱和账号名称，验证邮件里的验证码，设置独立密码。这里使用国际商用区域，如新加坡 `ap-southeast-1`。本项目的自动部署暂未接入 AWS 中国区。
2. 根据自己实际情况选择方案，填写个人或企业资料、联系地址、有效支付方式，完成手机或语音验证。若显示支持计划，个人试用可选 Basic。以[注册页面提示](https://docs.aws.amazon.com/accounts/latest/reference/manage-acct-creating.html)为准，等收到激活邮件再继续。
3. 用注册邮箱登录，先给根用户开启[多因素验证](https://docs.aws.amazon.com/IAM/latest/UserGuide/enable-virt-mfa-for-root.html)，在 Billing and Cost Management → Budgets [创建小额预算提醒](https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-create.html)，收件人填自己。提醒不能自动阻止所有消费。
4. 用有部署权限的日常身份登录[管理控制台](https://console.aws.amazon.com/)。新账号可按 [IAM Identity Center 入门](https://docs.aws.amazon.com/singlesignon/latest/userguide/getting-started.html)建立日常用户，分配账号与适用的权限集，并通过邀请邮件设置登录。组织账号请找管理员确认权限。保护好根账号，**不要给根账号创建访问密钥**。
5. 在右上角的区域菜单选 **Asia Pacific (Singapore)**。后续查找资源、排错、删除时都回到同一区域。

### 首次使用推荐控制台模板

这条路线只需要登录 AWS 控制台。无需把 AWS 的访问密钥交给路由器。已有临时凭据且希望全自动开通，可以直接看[下一节](#aws-keys)。

1. 在向导第 3 步选 **AWS 控制台模板**，生成两把订阅密钥，分别存进密码管理器。网页有「复制 WriteKey」和「复制 ReadKey」按钮。退出或刷新页面会清空临时输入。
2. 下载网页向导里的模板，或直接使用安装包内的 [GoHomeEasy-AWS.json](GoHomeEasy-AWS.json)。这是完整模板，已包含程序。不要上传源码中的 `cloud/stack.json`。
3. 搜索 **CloudFormation**，进入 Stacks → Create stack → With new resources (standard) → Choose an existing template → Upload a template file，选择刚才的 JSON，点 Next。[查看官方上传步骤](https://docs.aws.amazon.com/AWSCloudFormation/latest/UserGuide/cfn-using-console-create-stack-template.html)。
4. Stack name 填 `ghe-home` 或其他未使用的名称。把两把密钥按名称分别粘到 **WriteKey** 和 **ReadKey**。其余可保留默认值。核对资源和费用，确认允许创建 IAM 角色后提交。角色用于让 Lambda 读写本次创建的表。
5. 在 Events 等状态变为 **CREATE_COMPLETE**，打开 **Outputs**，复制 `URL` 那一行的 Value。它以 `https://` 开头。不要复制浏览器地址栏中的 AWS 控制台地址。
6. 回到向导，粘贴 URL 和对应读写密钥。网页如果未刷新，两把密钥已自动填好。确认后保存并连接。中途退出过就选「已有云端」，使用密码管理器中的两把密钥。

<a id="aws-keys"></a>
### 已有权限，想自动开通 AWS

选向导中的 **AWS 新加坡 · 自动部署**，也可在主菜单选 **4 → 6**。使用下列一种方式。

**优先用临时凭据。** 打开公司管理员或 IAM Identity Center 邀请邮件提供的 AWS access portal。展开 AWS accounts，选自己的账号，点部署角色旁边的 **Access keys** 或 **Command line or programmatic access**。按[官方临时凭据说明](https://docs.aws.amazon.com/singlesignon/latest/userguide/howtogetcredentials.html)找到三项，只复制值，去掉命令、变量名及引号。三项必须来自同一组且尚未过期。

| AWS 显示的字段 | 填到向导里 |
| --- | --- |
| AWS_ACCESS_KEY_ID | Access Key ID |
| AWS_SECRET_ACCESS_KEY | Secret Access Key |
| AWS_SESSION_TOKEN | Session Token，临时凭据必填 |

如果运行 GoHomeEasy 的**路由器本机**已通过 [AWS CLI 登录](https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-sso.html)，命令行向导可按提示读取当前身份。电脑上的登录状态不会自动转给路由器。

**只有专用 IAM 用户时**，在 [IAM](https://console.aws.amazon.com/iam/) → Users → 选中有权限的部署用户 → Security credentials → Access keys → Create access key。按实际用途选在 AWS 外部运行的应用，填写用途标签后创建。立即保存 ID 和只显示一次的 Secret。长期密钥的 Session Token 留空。部署成功后停用并删除这组密钥。[访问密钥管理](https://docs.aws.amazon.com/IAM/latest/UserGuide/id_credentials_access-keys.html)有详细步骤。没有合适身份时优先用控制台模板，避免为图方便把全账号管理权限交给路由器。

**给管理员的权限说明**　自动部署调用 CloudFormation CreateStack 和 DescribeStacks。该身份还需具备[堆栈创建和回滚所需权限](https://docs.aws.amazon.com/AWSCloudFormation/latest/UserGuide/control-access-with-iam.html)，涉及 DynamoDB 表、Lambda 与调用许可、API Gateway HTTP API、执行角色和内联策略的创建、查询、标记和回滚删除，以及 iam:PassRole 给 Lambda。具体资源可审查上面的 JSON 模板。运行中的 Lambda 角色仅有目标表 GetItem 和 UpdateItem。模板与自动开通新建相同的资源。

<a id="cf"></a>
## B　大陆以外用户优先用 Cloudflare

1. 打开 [Cloudflare 注册页](https://dash.cloudflare.com/sign-up)，填写邮箱和独立密码，按邮件提示验证。登录后进入自己的账号。无需购买域名或把现有网站迁进来。[注册帮助](https://developers.cloudflare.com/fundamentals/account/create-account/)。
2. 打开 **Workers & Pages**。查找 **Your subdomain**，如果尚未设置，按提示取一个可用名称并确认。看到类似 `myhome.workers.dev` 就可以了。不要把子域名当作 API Token。[子域设置](https://developers.cloudflare.com/workers/configuration/routing/workers-dev/)。
3. 在控制台搜索框输入 **Copy account ID** 并选择结果。也可以在 Workers & Pages 找 **Account ID**。将复制的 32 位值填入向导。别选网站的 Zone ID。[查找账号 ID](https://developers.cloudflare.com/fundamentals/account/find-account-and-zone-ids/)。
4. 打开 [API Tokens](https://dash.cloudflare.com/profile/api-tokens)，或从 User settings → API credentials → API tokens 进入。点 **Create token**，名称可填 `GoHomeEasy-setup`。选 **Start from scratch**（部分界面叫 Create Custom Token），从 **Account policy** 开始。只选目标账号，分别添加下表两项。[令牌创建说明](https://developers.cloudflare.com/fundamentals/api/get-started/create-token/)。
5. 设置较短的有效期，留够部署时间。核对授权范围后创建。**完整令牌只显示一次**，立即复制到向导中的 API Token。不使用 Global API Key。若找不到令牌，撤销后重新创建。
6. 选向导中的 **Cloudflare** 或菜单 **4 → 5**，填入第 3、5 步的值，确认开通。程序会创建一个 Worker 和一个 KV 存储空间，自动配置订阅密钥并启用 workers.dev 地址。成功后在 API Tokens 撤销这次的部署令牌。

| 资源范围 | 权限项 | 级别 |
| --- | --- | --- |
| Account → 只选自己的目标账号 | Workers Scripts | Edit / 读写 |
| 同一账号 | Workers KV Storage | Edit / 读写 |

网页要求手填 Account ID。命令行也建议手填，能少授予一项权限。若想在命令行留空，需要另加 Account Settings Read 且令牌只能查到一个账号。

## 怎样知道成功了？

- 自动部署会拒绝对已连接云端的重复创建。首次检查要求匿名读取和写密钥读取都返回 403，使用读取密钥能读到空订阅（204）。通过后才会连接并上报。手动接入时请自行核实 URL 的归属与访问控制。
- 看到「已同步 1 个节点」或更多后，在手机客户端选择订阅扫码，扫描向导或菜单 **5 → 1** 显示的二维码。它包含完整私密链接。默认 Clash / Mihomo 代理集合。如果客户端只支持粘贴，直接复制链接。不要用本机测试链接给手机添加订阅。
- 关掉 Wi-Fi 再刷新。收到节点后，选中回家节点并访问 NAS 的内网地址。能刷新订阅和能直连回家是两个不同的检查。
- 看到 0 个节点，先检查家庭节点状态。AWS 提示 AccessDenied 时查看同区域的 CloudFormation → Events，检查权限与临时凭据有效期。Cloudflare 返回 403 时检查令牌范围、账号 ID 和有效期。若手机打不开 workers.dev，请先核实手机和家里两端的网络，再决定是否改用 AWS。
- 自动开通会在配置目录保存仅文件所有者可读的 `ghe-随机字符.json`，内含地址及订阅读写密钥，不包含 AWS 或 Cloudflare 部署凭据。请加密备份。

## 中断、重试和清理

如果外网检查超时或本地配置同时被修改，先核实同名资源是否已经存在。只有确认本机记录的 URL 在自己名下、权限和功能正常后，再运行下方命令。不要反复新建资源。

```sh
gohomeeasy cloud < /etc/gohomeeasy/ghe-替换为实际编号.json
gohomeeasy status
```

菜单 4 → 3 只会停止本机上报。**断开、卸载或撤销部署令牌都不会自动删除云端资源**。确认不再使用且已备份所需数据后，Cloudflare 在控制台删除该名称对应的 Worker 和 KV。AWS 在所选区域的 CloudFormation 查看同名堆栈事件和资源，再删除整个堆栈。这会一并移除其中的表和订阅数据。请检查是否有残留资源和费用。
