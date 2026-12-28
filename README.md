# Flare · 加了亿点点想法的定制版

> 个人导航页 / 书签面板。在原作者优秀的基础上，加了亿点点自己的想法。

> [!WARNING]
> **不要暴露到公网。** 本项目按内网 / 家庭 NAS 场景设计：免登录模式（`FLARE_DISABLE_LOGIN=1`）下
> 任何能访问端口的人都可以浏览和修改全部内容。即使启用账号密码，也请不要将实例直接暴露到
> 公网——如需外网访问，请走 VPN / Tailscale / 内网穿透的认证网关等带访问控制的通道。

![主页](docs/screenshots/home-light.png)

## 原作者

本项目基于 **[soulteary](https://github.com/soulteary)** 的 [Flare](https://github.com/soulteary/flare) 二次开发，
向原作者致敬——Flare 的数据模型、安全体系与整体架构设计都非常扎实。

- 上游项目：<https://github.com/soulteary/flare>
- 原作者主页：<https://soulteary.com>

本仓库与上游保持数据格式兼容，上游老用户可无缝迁移（见下文「从上游迁移」）。

> [!NOTE]
> 本定制版在 **AI 辅助下维护**（主要使用 [Devin](https://devin.ai)）：功能设计、实现、测试与文档
> 大多由人机协作完成。Issue / PR 的处理节奏与风格可能与纯人工维护的项目不同，欢迎反馈。

## 亿点点想法（与上游的差异）

### 本地图标缓存体系（取代公共 favicon 服务）

- 服务端直接抓取各网站**自身的高清图标**（优先 `apple-touch-icon`），缓存到本地，**内网服务可用、离线可用**，不再依赖任何第三方图标服务
- 按站点去重共享缓存；已有图标按周期刷新（默认 7 天）、失败低频重试（默认 24 小时），频率均可配置
- 手动按钮：「重新抓取全部」/「立即获取缺失」，共享 30 分钟冷却防止手滑连点；抓取失败保留旧图标不丢图
- 图标展示做成开关，关闭时仅显示文字；未抓到图标的条目用**首字母圆形占位**对齐排版

### 界面设置页重构

- 28+ 个设置项按逻辑分六组，**吸顶工具栏**：实时搜索过滤 + 分区芯片快速定位（scroll spy 高亮当前分区）
- **吸底悬浮保存按钮**——长页面任意位置可直接保存
- 主题色体系：预设色块 + **圆形自定义取色器**（原生无 JS 实现），明暗三档（深 / 浅 / 自动）

### 主页与编辑器

- 书签 CSS multicol 瀑布流、名称 + URL 双行卡片、紧凑顶栏、桌面列数精确分栏、分类并排
- 表格编辑器（`/editor`）：添加应用/书签独立按钮、类型筛选芯片、底部状态栏，空行保存即删除

  ![表格编辑器](docs/screenshots/editor.png)
- 无 scheme 的地址（如 `192.168.1.1:9000`、`nas.local`）自动补全协议——内网服务直接粘贴即可用

### 主页直接管理（无需进编辑器）

- **条目拖拽排序** + 悬停「⋯」菜单：打开 / 新窗口 / 编辑 / **私有切换** / 删除
- **分组管理**：拖动分组标题重排分类；组标题旁「＋」快速向该组添加书签（自动查重）
- **自动排序**：手动 / 最常访问 / 最近添加三档可选
- **主页背景图**：外观设置上传本地图片或填外链，一键设置 / 清除
- 主页保持纯读视图（不绑定会话），管理操作惰性获取 CSRF 令牌

### 链接检查

- 「链接」设置页一键扫描：死链（连接失败 / DNS / 4xx-5xx）与重复条目分栏展示
- 增量缓存 24 小时，支持强制全量重扫；死链一键删除并进回收站

  ![链接检查](docs/screenshots/settings-links.png)

### AI 集成 / 第三方 API

- 「AI 集成」设置页：API 开关、令牌查看 / 复制 / 重新生成、按实例生成的 curl 示例
- `/api/*` 全 CRUD + **skill 包下载**（`/api/skill.zip`：SKILL.md + Python/Node 客户端，AI agent 即插即用）
- **回收站**：删除的条目保留 30 天可恢复，页面一键恢复 / 清空

  ![AI 集成](docs/screenshots/settings-ai.png)

### 安全与工程

- 「账号」设置页：管理员信息、免密模式 / 可见性、会话时限，保存自动重启生效
- **首启向导** `/setup`：PRIVATE 模式下网页创建管理员，密码 Argon2id 哈希存储
- 严格的 CSP（`script-src` 按哈希白名单放行）、CSRF 防护、私有条目泄露防护、安全启动自检
- 无登录模式 + 私有条目共存时拒绝启动并输出诊断，宁可不可用也不裸奔
- 配置写入保留未知字段——与上游双向兼容，随时可回滚
- **代码完全自主**：module 改为 `github.com/modified7827/flare`；用到的上游通用库收编 `third_party/`（Apache-2.0）；天气功能整体移除

![设置页](docs/screenshots/settings-appearance.png)

## 快速开始

### Docker Compose（推荐）

```bash
cd docker && docker compose up -d
```

数据保存在 `docker/app`，服务监听 `5005` 端口。

### 使用预构建镜像

```bash
docker run -d --name flare \
  -p 5005:5005 -v $PWD/app:/app \
  -e FLARE_DISABLE_LOGIN=1 \
  ghcr.io/modified7827/flare:latest
```

推送 tag 后 GitHub Actions 会自动构建并发布镜像到 GHCR。

### 源码构建

需要 Go 环境（版本见 `go.mod`）：

```bash
go run build/build.go    # 重新生成内嵌模板/样式（改前端必须执行）
go build -o dist/flare .
```

## 使用说明

### 启动参数（环境变量）

程序参数从环境变量或命令行参数解析，**命令行参数优先级更高**。

| 环境变量 | 作用 |
|---|---|
| `FLARE_PORT` | 修改监听端口（默认 5005） |
| `FLARE_USER` / `FLARE_PASS` | 登录模式下的账号 / 密码 |
| `FLARE_DISABLE_LOGIN` | 禁用登录模式（默认开启免登录） |
| `FLARE_OFFLINE` | 离线模式：停用所有依赖公网的功能（图标抓取等） |
| `FLARE_EDITOR` | 在线编辑器开关 |
| `FLARE_GUIDE` | 应用向导开关 |
| `FLARE_VISIBILITY` | 首页是否需要登录可见 |
| `FLARE_SESSION_IDLE_MINUTES` | 登录会话空闲时限，分钟（默认 30，1–43200） |
| `FLARE_SESSION_ABSOLUTE_HOURS` | 登录会话绝对时限，小时（默认 12，1–8760） |
| `FLARE_API_TOKEN` | 固定第三方 API 令牌（不设置则自动生成并持久化到 `.flare-api-token`） |
| `FLARE_MINI_REQUEST` | 合并页面资源请求，书签量极大时提升渲染性能（默认关闭） |

取值为 `1`/`0` 或 `true`/`false`，例如 `FLARE_OFFLINE=1`。

### 账号密码登录

默认免登录（HomeLab 场景方便）。需要账号密码时：

```yaml
services:
  flare:
    image: ghcr.io/modified7827/flare:latest
    command: flare --disable_login=0
    environment:
      - FLARE_USER=flare        # 不设置则默认用户为 flare
      - FLARE_PASS=your_password # 不设置则自动生成并打印在启动日志中
    ports:
      - 5005:5005
    volumes:
      - ./app:/app
```

密码等敏感配置**不要**明文写在 compose 文件里，放 `.env` 文件并用 `env_file: - .env` 引入；
`.env` 权限设为 600 并加入 `.gitignore`。

### Material Design Icons

程序内置 [materialdesignicons.com](https://materialdesignicons.com/) 全套矢量图标。
浏览器访问 `/icons/` 打开图标列表，点击即复制图标名，粘贴到编辑器或书签配置的 `icon` 字段即可
（名称无需连字符、大小写不敏感）。图标展示开关打开时，未配置 MDI 图标的链接会自动抓取网站自身图标。

## 从上游迁移

本定制版与上游使用**完全相同的数据格式**，迁移不需要转换任何数据，换镜像即可。

### 兼容性结论（已实测验证）

| 项目 | 兼容性 |
|---|---|
| `apps.yml` / `bookmarks.yml` | 逐字节同构，直接读取 |
| `config.yml` | 非严格解析，上游独有的键（如 `ThemeCustom` 调色板）不会报错；程序写入配置时保留未知键不丢失 |
| 书签图标（mdi 名称 / URL） | 同一套 MDI 图标库含 legacy 兼容层，旧图标名继续可用 |
| 账号体系 | 同样的 `FLARE_USER` / `FLARE_PASS` 环境变量，同样的默认值 |
| 容器布局 | 同样的 `WORKDIR /app`、同样的端口 5005，数据卷直接复用 |
| 私有书签 / 分类 | 完全兼容 |

### 迁移步骤

```bash
# 1. 备份数据目录（习惯性保险，格式相同其实不会动数据）
cp -r /path/to/flare-data /path/to/flare-data.bak

# 2. 停止并删除上游容器
docker rm -f flare

# 3. 用本定制版镜像启动，挂载同一个数据目录
docker run -d --name flare --restart unless-stopped \
  -p 5005:5005 -v /path/to/flare-data:/app \
  -e FLARE_DISABLE_LOGIN=1 \
  ghcr.io/modified7827/flare:latest
```

首次启动会自动创建 `.flare-security/` 安全状态目录，无需人工干预。

### 按原使用方式对照

**1. 你原来就是免登录使用（当前上游默认）** —— 无需任何额外操作，行为一致。

**2. 你原来使用账号密码登录（老版本上游的默认方式）** —— 必须在启动环境变量中加上
`FLARE_DISABLE_LOGIN=0`，并保留原来的 `FLARE_USER` / `FLARE_PASS`。否则实例会以免登录运行——
如果你的书签里有私有条目，程序会**拒绝服务（503）并在日志给出诊断**，
这是防止私有内容意外公开的保护机制，按日志提示操作即可。

**3. 你使用了图标自动填充（FILLING 模式）** —— 无需操作。上游的 Yandex 公共服务已被移除，
改为服务端抓取各网站自身图标并缓存到本地：内网服务也能出图标，离线可用，已有图标
默认每 7 天刷新一次、失败 24 小时后重试，频率可在设置页调整。
迁移后图标会在后台逐渐补齐，不影响使用。

**4. 你使用了上游的主题配色** —— 页面配色改由「界面明暗」三档（深 / 浅 / 自动）+ 可配置强调色驱动，
上游色板选择不再影响页面外观（配置数据保留不丢失）。书签图标颜色
改为跟随文字色，明暗模式下对比度自动正确。

### 回滚

数据格式双向兼容，随时可以切回上游镜像：停容器、用原镜像重新挂载同一数据目录即可。
唯一需要注意的是本版新增的 `favicons/` 图标缓存目录和 `.flare-security/` 安全状态目录，
上游会忽略它们，留着不影响。

## 关于性能（实话实说）

**本定制版的性能大概率不如上游原版，我们没有做过实际的性能测试。**

上游作者在性能优化上投入过大量可见的工作（请求合并、资源内嵌、内存控制等），
而本仓库的定制集中在功能与交互层面：图标抓取调度、设置页搜索过滤、编辑器增强等都是
**以功能正确性为先**加入的，从未测量过它们对吞吐量、内存占用、启动时间的实际影响。

如果你的场景对性能敏感（低配设备、高并发访问），建议优先使用上游原版；
本版本面向的是内网 / 家庭 NAS 单用户场景，这类场景下功能体验通常比极限性能更重要。

## 目录结构

```
├── docker/              部署入口（docker-compose.yml / config.yml）
├── docs/screenshots/    README 截图
├── embed/               模板与前端资源
├── internal/            页面与业务逻辑
├── third_party/         收编的通用库（Apache-2.0，附许可证与出处）
└── build/               构建脚本（模板压缩、资源内嵌）
```

## 许可证

沿用上游 [soulteary/flare](https://github.com/soulteary/flare) 的 [GNU AGPL-3.0](LICENSE)。
