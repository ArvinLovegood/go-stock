# go-stock Linux 构建指南

本文档说明如何在 Linux 平台编译、运行和打包 go-stock。

## 系统要求

- Linux（推荐 Ubuntu 22.04+、Debian 12+ 或兼容发行版）
- Go：与仓库 `go.mod` 中声明的版本保持一致（当前为 Go 1.27.2）
- Node.js：20.19+ 或更高兼容版本
- npm
- Wails CLI v2（当前依赖为 Wails 2.15.0）
- GCC 与 CGO 构建工具
- GTK 3 和 WebKitGTK 开发包

Ubuntu/Debian 可安装常用依赖：

```bash
sudo apt-get update
sudo apt-get install -y \
  build-essential \
  pkg-config \
  libgtk-3-dev \
  libwebkit2gtk-4.1-dev
```

部分发行版使用的包名或 WebKitGTK 主版本可能不同，请以发行版的软件包信息为准。

## 安装工具链

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.15.0
wails doctor
```

如果本机没有合适版本的 Node.js，先使用 nvm 或发行版包管理器安装 20.19+：

```bash
nvm install 20
nvm use 20
node --version
npm --version
```

## 开发运行

在仓库根目录执行：

```bash
npm --prefix frontend install
wails dev
```

`wails dev` 会同时启动 Vite 前端开发服务和 Wails 桌面进程。
前端代码也可单独构建：

```bash
npm --prefix frontend run build
```

## 构建发布包

在仓库根目录执行：

```bash
wails build
```

Wails 默认通常会将可执行文件放在 `build/bin/` 目录下。
具体文件名与架构由当前系统和 `wails build` 的平台参数决定。

指定平台或架构时可使用 Wails 参数，例如：

```bash
wails build -platform linux/amd64
wails build -platform linux/arm64
```

交叉编译对 CGO 和依赖库有额外限制；不确定时优先在目标架构的原生 Linux 环境中构建。

## 常见问题

### 缺少 GTK 或 WebKitGTK

安装错误中若出现 `gtk/gtk.h`、`webkit2gtk` 或 pkg-config 找不到包，请重新安装对应开发包：

```bash
sudo apt-get install -y build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
```

### Wails 诊断失败

运行 `wails doctor` 查看工具链、系统库和前端依赖是否齐全；先修复报告中的依赖，再重新构建。

### 界面字体或本地化异常

可安装发行版的中文字体包，例如：

```bash
sudo apt-get install -y fonts-noto-cjk
```

### 运行时找不到 GTK/WebKitGTK

开发机能构建不代表目标机器已包含运行时库。发布时至少确保目标发行版提供 GTK 3 和可用的 WebKitGTK 运行时，并按发行版打包规范生成 `.deb`、AppImage 或其他分发包。
