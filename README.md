> 本项目由 Codex 和 GPT-5.6-Sol、GPT-6 Astra、GPT-6.3 Astra 完成。

# 网易 UU 路由器插件 Docker 封装

在普通 x86_64 Linux 服务器上运行网易 UU 加速器，无需 OpenWrt 环境。  
容器不提供 DHCP，也不会成为全网默认网关。

```mermaid
flowchart LR
    Console["PS5 / Switch"] -->|网关和 DNS| UU["UU 容器 · 独立 IP"]
    Phone["手机"] -.->|仅首次绑定| UU
    UU --> Router["主路由"]
    Host["Linux 宿主机"] -->|原默认网关| Router
    Router --> Internet["互联网"]
```

## 使用前提

- x86_64 Linux 服务器；本项目当前锁定的是 x86_64 插件，不支持 ARM。
- rootful Docker Engine 和 Docker Compose v2.23.2 或更高版本。
- 服务器通过物理以太网连接局域网；不支持 Wi-Fi 接口作为父接口。
- `/dev/net/tun` 可用。若不存在，可先运行 `sudo modprobe tun`。
- 为容器准备一个与服务器同网段、未被占用且已从 DHCP 地址池排除的固定 IP。
- 交换机或主路由允许服务器所在物理端口出现一个额外 MAC，且 AP 没有隔离游戏主机与有线服务器。

以下命令假定当前用户有权使用 Docker；否则在脚本前加 `sudo`。

## 安装

克隆本项目到本地，复制配置模板：

```sh
cp .env.example .env
```

编辑 `.env`：

| 配置 | 含义 |
| --- | --- |
| `UU_PARENT_INTERFACE` | 连接局域网的物理以太网接口，例如 `enp3s0` |
| `UU_LAN_SUBNET` | 服务器接口实际所在子网，例如 `10.0.0.0/24` |
| `UU_UPSTREAM_GATEWAY` | 原主路由地址，例如 `10.0.0.1` |
| `UU_CONTAINER_IP` | 为 UU 保留的未占用地址，例如 `10.0.0.2` |
| `UU_MAC_ADDRESS` | 为 UU 固定的、本局域网唯一的 MAC |
| `DNSMASQ_UPSTREAM` | 容器内 dnsmasq 的上游*，通常填原主路由 |
| `UU_SNAT_MODE` | 保持默认 `off`；仅在文末所述特殊故障下尝试 `masquerade` |
| `DOWNLOAD_PROXY` | 可选，仅供插件包和镜像构建下载；不会传给运行中的 UU |

\* `DNSMASQ_UPSTREAM` 只配置本封装启动的 dnsmasq 和容器自身的 DNS。UU 开启加速后，闭源插件可能把正在加速设备的 UDP DNS 流量改写到它指定的服务器，因此该变量不能强制指定游戏主机最终使用的 DNS，也不是 UU 的自定义 DNS 配置入口。

安装脚本默认不会安装或修改任何内容：

```sh
./install.sh
```

确认配置后实施安装：

```sh
./install.sh --apply
```

安装脚本只会安装当前仓库 `plugin.lock` 锁定的版本。  
锁定包通过 MD5、SHA-256、大小和归档路径校验后才会用于构建。  
脚本最终应显示容器已经健康运行。

## 用手机绑定 UU 插件

1. 确保手机与服务器处于同一个局域网。
2. 临时把手机当前 Wi-Fi 的 IPv4 网关和 DNS 都改成 `.env` 中的 `UU_CONTAINER_IP`；手机 IP 和子网掩码仍使用原局域网配置。
3. 下载并打开「UU 主机加速」App，按 OpenWrt／合作款路由器流程发现并绑定设备。
4. 确认 App 可以控制加速后，把手机的 IP 和 DNS 恢复为原设置（通常是自动获取）。
5. 后续加速、更换游戏等操作无需再修改 IP、DNS。

绑定身份保存在 Docker volume `netease-uu-state` 中，重建容器时会保留。

## 配置 PS5 或 Switch

在游戏主机的互联网连接中使用手动 IPv4 配置：

- IP 地址：继续使用该设备原来的局域网地址，建议在主路由中做 DHCP 保留。
- 子网掩码：与当前局域网一致。
- 默认网关：填写 `UU_CONTAINER_IP`。
- DNS：填写 `UU_CONTAINER_IP`。

保存后运行主机自带的联网测试，并在手机 UU App 中选择游戏、开启加速。只有采用这组网关和 DNS 的设备会经过容器。

## 可选功能 · 通过 Tailscale 远程游玩 PS5

**默认关闭。** 只用 UU 的用户可以跳过本节。旧 `.env` 无需补字段，也无需安装 Tailscale 或 Go。

远程客户端连接服务器的 Tailscale 地址。独立的 Go 容器再用服务器的局域网地址连接 PS5，PS5 直接向同网段的服务器回包。游戏加速仍走 UU。无需发布 Tailscale 子网路由、映射公网端口或改动 PS5 网关。

```mermaid
flowchart LR
    Client["远程游玩客户端"] <-->|Tailscale| Relay["服务器上的 Go 中转"]
    Relay <-->|局域网直连| PS5["PS5"]
    PS5 -->|游戏加速| UU["独立的 UU 容器"]
    UU --> Router["主路由"]
```

### 开启

1. 服务器与客户端需要在 Tailscale 上互通。Linux 服务器上应有 `tailscale0`，用 `tailscale ip -4` 查看地址。服务器与 PS5 需在同一 IPv4 子网。
2. 使用已配对、支持手动指定主机 IP 的客户端。确认 Tailscale 访问策略和服务器防火墙允许该客户端访问服务器的 TCP 9295 和 UDP 9296、9297、9302。
3. 在 `.env` 中填写以下配置。示例地址都要替换为自己的地址，已有字段请直接修改。

```dotenv
REMOTE_PLAY_ENABLED=true
# 服务器的 Tailscale IPv4
REMOTE_PLAY_LISTEN_IP=100.64.0.10
# 服务器自己的局域网 IPv4，不填 UU 容器地址
REMOTE_PLAY_LAN_IP=192.168.1.20
# PS5 的局域网 IPv4
REMOTE_PLAY_PS5_IP=192.168.1.30
# 客户端的 Tailscale IPv4，多个地址用英文逗号分隔
REMOTE_PLAY_ALLOWED_IPS=100.64.0.11,100.64.0.12
```

**只应用中转设置**，不下载、构建、启动或重启 UU。即使仓库已有新版 UU，也可以在游戏期间使用此命令。

```sh
sudo ./install.sh --apply --remote-play-only
```

首次开启会下载 Go 构建镜像。只有中转容器共享宿主网络，使用非 root 用户、只读根文件系统和零 Linux capability。它只在指定的 `tailscale0` 地址监听，只转发白名单客户端到指定 PS5。UU 仍在独立的 macvlan 网络中。

客户端手动连接 **`REMOTE_PLAY_LISTEN_IP`**（示例为 `100.64.0.10`）。选择自动发现的局域网地址可能绕过中转。中转只支持上述四个端口的 IPv4 单播，未验证 PSN 自动打洞、跨公网表现或远程唤醒。

若画面正常但无声，请先检查客户端选择的音频输出设备。实测中，选对设备后游戏声音正常。手柄输入和自适应扳机也正常，普通震动在中转和局域网直连时均未出现。

### 关闭或查看状态

将 `.env` 中的 `REMOTE_PLAY_ENABLED` 改为 `false`，再运行同一条命令。它会断开当前远程游玩连接、移除中转容器并释放端口，保留中转镜像供下次使用。

```sh
sudo ./install.sh --apply --remote-play-only
```

中转使用独立的 Compose 项目。启用时可用以下命令查看状态、日志或临时暂停和恢复。

```sh
docker compose -f compose.remote-play.yaml ps
docker logs --tail 50 netease-uu-remote-play
docker compose -f compose.remote-play.yaml stop remote-play
docker compose -f compose.remote-play.yaml start remote-play
```

临时暂停不会改写 `.env`。如果配置仍为 `true`，下次应用安装脚本时会再次启动。更新白名单或地址后也用 `--apply --remote-play-only`。配置校验失败时请检查报错并重新应用，旧中转可能仍在运行。

## 日常操作

查看状态和日志：

```sh
docker compose ps
docker compose logs --tail 100 uu
```

重启：

```sh
docker compose restart uu
```

停止和重新启动：

```sh
docker compose stop uu
docker compose start uu
```

## 更新项目与 UU 插件

本项目不提供自动追踪或切换上游版本的命令。每个 UU 插件版本都必须先完成审计，再通过新的仓库提交更新 `plugin.lock`。

```sh
git pull --ff-only
sudo ./install.sh --apply
```

`install.sh` 只安装当前仓库锁定的版本。请保留原来的 `.env`。早期配置中的 `UU_UPSTREAM_DNS` 仍可读取，两个字段同时存在时优先采用 `DNSMASQ_UPSTREAM`。命名卷 `netease-uu-state` 会被复用，正常更新无需重新登录或绑定 UU。

完整升级会同时应用中转设置。首次升级、UU 版本或配置变化时，UU 容器可能重建并短暂中断加速。只想调整中转时使用 `sudo ./install.sh --apply --remote-play-only`。

## 卸载与还原

查看卸载计划：

```sh
./uninstall.sh
```

移除 UU 容器、网络和镜像，同时清理可选中转容器及其镜像，保留 UU 绑定：

```sh
./uninstall.sh --apply
```

连绑定状态和插件下载缓存一起删除：

```sh
./uninstall.sh --apply --purge
```

项目不会删除 Docker Engine、修改 Docker daemon 配置或清理其他项目的 Docker 缓存。

## 常见问题

### 容器反复重启

先查看日志：

```sh
docker compose ps
docker compose logs --tail 200 uu
```

提交问题时请附上这两段输出，交给 Codex。不要上传 `.env` 或 UU 账号信息。

### UU App 找不到插件

检查手机是否与服务器在同一局域网、手机临时网关和 DNS 是否都指向 `UU_CONTAINER_IP`，以及 AP 是否启用了客户端隔离*。还需确认交换机或主路由接受服务器端口后的额外 MAC**。

\* 指通过有线接入的设备与通过无线接入的设备之间的隔离。  
\** 大部分路由器都支持。

### 宿主机无法 ping 容器

这是 macvlan 的正常隔离行为。局域网内其他设备可以访问容器，但宿主机默认不能直接访问；不要为此在宿主机上额外创建 macvlan 接口。

### 主机能联网但没有加速

确认游戏主机的默认网关和 DNS 都是 `UU_CONTAINER_IP`，并检查手机 App 是否已为正确设备开启加速。如果局域网发布 IPv6，游戏主机可能绕过这个 IPv4 网关；可在主路由中仅对游戏设备关闭 IPv6。

### 请求能发出但没有回包

先保留 `UU_SNAT_MODE=off` 并检查日志、网关和地址冲突。只有确认是回程问题后，才把它改为 `masquerade` 并重建；额外 NAT 可能影响主机显示的 NAT 类型。

## 技术资料

架构选择、权限边界、官方插件审计、Mac 版运行时对照、首次部署故障、实机证据和后续 Agent 更新手册都在 [AUDIT.md](AUDIT.md)。

## 许可证

本仓库自有的代码和文档采用 [WTFPL Version 2](LICENSE)。该许可证不适用于安装时另行下载的网易 UU 闭源程序。

## 声明

仓库不提交或再分发网易 UU 的闭源二进制；安装时由脚本从 UU 官方服务下载并校验。UU、网易及相关名称和商标归其权利人所有。使用者应自行确认服务条款、网络环境和账号风险。
