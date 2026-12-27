# ProxyDock

ProxyDock 是面向 Linux 的 Docker 代理管理工具，提供中文交互菜单和命令行。目前支持一个独立的 Xray Docker Compose 实例，包括 REALITY/TLS、配置管理、客户端导出、访问控制、中转与落地、镜像升级和失败回滚。

使用 Go 编写，单二进制部署，不需要安装宿主机 Xray 或 systemd 服务。

## 环境

- Linux amd64 / arm64；管理操作需要 root，帮助和版本查询不需要。
- 已安装并启动的本机 rootful Docker Engine，以及 Compose v2 或更高版本插件。
- 默认使用端口映射，也支持 host 网络；监听端口须与其他服务错开。

### Xray 出站规则兼容性

ProxyDock 对 Xray 26.12.22 及以上版本使用 `freedom` 的 `firewall` 规则，对更早的版本保留 `finalRules` 和 `blackhole`。切换镜像或应用配置时，程序会按目标版本转换受管的放行和拦截规则，写入前校验并备份变更前的配置。自定义防火墙规则无法安全降级时，程序会停止操作并提示检查版本。

原生客户端配置按服务端记录的 Xray 版本导出。请使用支持对应规则的客户端内核。旧内核可能忽略 `firewall`，导致内网拦截失效。升级后请重新导出客户端配置。

## 一键安装

安装或更新最新正式版：

```bash
curl -fsSL https://raw.githubusercontent.com/JokerKernel/proxydock/main/scripts/install.sh | sudo bash
```

安装脚本从本仓库的 GitHub Release 获取 amd64/arm64 程序，校验 `SHA256SUMS` 后原子安装到 `/usr/local/sbin/proxydock`。同版本跳过，当前版本更高时也跳过；替换前失败会保留原程序。Docker Engine 与 Compose 需提前安装。

需要进入管理菜单时再运行 `sudo proxydock`；已是 root 用户时直接运行 `proxydock`。

固定程序版本：

```bash
curl -fsSL https://raw.githubusercontent.com/JokerKernel/proxydock/main/scripts/install.sh | sudo bash -s -- v1.0.0
```

版本号应替换为本仓库已发布的版本。安装和卸载见[安装与更新指南](docs/installation.md)。

## 从源码安装

需要 Go 1.27.4 或更高版本，在仓库根目录运行：

```bash
./scripts/build.sh
sudo install -m 0755 proxydock /usr/local/sbin/proxydock
```

## 常用命令

```bash
proxydock --help
# 查看程序版本和构建信息，以下三种写法任选其一
proxydock --version
proxydock -version
proxydock version

# 更新管理程序；卸载程序保留容器、镜像和节点数据
sudo proxydock update
sudo proxydock uninstall --yes

# TLS 示例：替换对外地址；使用官方 latest 标签，拉取后固定 digest
sudo proxydock deploy --security tls --server YOUR_SERVER_IP --port 8443

sudo proxydock status
sudo proxydock config client --format clash --output ./client.yaml
sudo proxydock service logs --follow
sudo proxydock upgrade --version VERSION
sudo proxydock recover

# 移除容器保留数据；随后可单独永久清理数据
sudo proxydock remove --yes
sudo proxydock cleanup --yes
```

`update` 更新 ProxyDock 程序，`upgrade` 升级 Xray 镜像。程序更新和卸载通过命令行执行，每次从本仓库 GitHub main 分支下载最新 `scripts/install.sh`，检查来源、格式和 Bash 语法后执行，并显示脚本来源和 SHA-256。两条命令均需联网；也可直接运行本地脚本 `sudo bash scripts/install.sh` 或 `sudo bash scripts/install.sh uninstall`，其中本地卸载不访问网络。

## 文档

- [使用指南](docs/usage.md)：部署、配置、服务、升级回滚及文件位置。
- [中转与落地线路](docs/links.md)：连接文本导入导出、线路测试、上游更新和 UUID 轮换。
- [安装与更新指南](docs/installation.md)：一键安装、固定版本、程序更新与卸载。
- [开发指南](docs/development.md)：模块边界、测试、构建和发布。

运行目录使用 `/opt/proxydock`、`/var/lib/proxydock` 和 `/run/proxydock`，详细文件位置见[使用指南](docs/usage.md#文件位置)。

## 验证

```bash
make check
make cross
```

普通测试使用模拟 Docker，不安装 Docker、不拉取镜像。真实 Docker、官方镜像及代理连接验收需另行在具备环境的 Linux 主机完成。
