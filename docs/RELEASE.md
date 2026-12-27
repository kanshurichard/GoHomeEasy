# 本地打包与后续发布

在完整源码仓库根目录运行以下命令。默认执行检查、生成 12 种架构的 Linux 安装包、测试选包和校验，不会推送代码或创建发布。

```sh
sh deploy/release.sh v2.0.0-beta.3
```

文件位于 dist/v2.0.0-beta.3。脚本中的版本、目标文件名和 SHA-256 随本次构建生成，勿混用不同构建的脚本和压缩包。

| 文件 | 用途 |
| --- | --- |
| install-router.sh | 在 Mac 或 Linux 电脑上运行，通过 SSH 给路由器安装 |
| install-linux.sh | 在目标机本地安装。配合同目录的架构压缩包使用 |
| install.sh | 联网引导脚本。待对应版本发布后，自动下载目标机需要的压缩包 |
| INSTALL.md、INSTALL.txt | 与中英文首页共用固定入口，按设备和下载源区分 |
| SHA256SUMS | 软件包校验清单 |
| channel.txt | 该版本的标签和联网安装脚本摘要，发布后用来切换安装版本 |

## 以后确实要公开发布时

以下命令会向 kanshurichard/GoHomeEasy 推送当前提交的带注释标签，创建公开 GitHub 预发布版并上传安装资产。会公开标签关联的源代码和提交历史。它不会合并 main。请先检查仓库、提交历史、Git 和 gh 登录身份、版本是否未使用，确保只有准备发布的内容。必须从带 Git 历史的工作区执行。

```sh
sh deploy/release.sh v2.0.0-beta.3 --publish
```

## 让首页命令指向新版本

1. 每次公开发布使用新标签。先核对 GitHub 预发布版中的安装包及 `install.sh`，用 `sh install.sh --verify` 在 Linux 上测试远端下载。不要覆盖历史版本。
2. 在 `feature/router-backend` 分支，将对应构建的 `dist/版本号/channel.txt` 复制到 `deploy/channel.txt`，检查标签和摘要与远端一致后提交并推送。程序随后从这个文件读取版本号。缓存刷新后，新安装与升级都会使用新包。需要回退时可以恢复上一份有效的 channel.txt。
3. 用路由器、Mac 或 Windows 的首页命令进行验证。安装入口依赖 `feature/router-backend` 分支，请保留该分支。如果以后切换分支名称或修改入口脚本，运行 `sh deploy/update-guides.sh` 同步首页和 INSTALL.md。常规版本升级无需修改命令。

命令分别固定校验 `deploy/entry.sh` 和 `deploy/entry-cn.sh`。官方入口通过 GitHub 获取版本和校验值。国内镜像入口要求镜像版本与独立的 jsDelivr 节点一致，缓存不一致时换节点核对，仍失败时以 GitHub 官方信息为准。随后校验该版本的安装脚本和对应架构的安装包。不要关闭 TLS 校验。

若上传过程中断，请先检查远端标签和发布状态，避免覆盖既有版本。不要因重试删除已公开的发布。
