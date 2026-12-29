# 网页和命令行离线演示

从仓库根目录运行 `sh preview/build.sh`，用 Chrome 打开 `dist/preview/GoHomeEasy.html`。构建需要 Python 3、Go 和项目依赖，首次构建可能需要联网下载 Go 模块。生成的 HTML 可以断网使用，无需路由器。请使用虚构的凭据。

网页沿用 web 目录的界面。命令行从 Go 源文件提取菜单和配置校验，编译为 WebAssembly。两种界面共用内存中的模拟数据。演示不执行真实的防火墙、云端、下载或网络操作。刷新页面将丢弃全部模拟配置。

安装了 Playwright 和 Chrome 的开发者可以运行以下命令检查交互并生成截图。测试会检查页面是否发出外部请求。

```sh
node preview/test.cjs
node preview/global.cjs
```

修改命令行函数或网页入口后请重新构建和测试，尤其要检查 `makecli.py` 的源码截取位置。演示文件和截图不随路由器程序安装。
