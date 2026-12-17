<div align="center">
  <img src="frontend/public/nailong.png" width="112" height="112" alt="NaiLong API" />
  <h1>NaiLong API</h1>
  <p><strong>一口奶龙，满格智能</strong></p>
  <p>一个接口，连接多种 AI 模型。</p>
  <a href="#本地启动">本地启动</a> · <a href="#接入模型">接入模型</a> · <a href="#源码构建">源码构建</a> · <a href="README_CN.md">使用参考</a>
</div>

## 项目简介

NaiLong API 是一个自托管的 AI API 网关。管理员可以把不同供应商的模型分配给不同用户组，设置并发与用量限制。用户在控制台创建 API 密钥、查看调用记录与费用，客户端使用统一的服务地址。

- **模型接入** 支持 OpenAI、Anthropic 和 Gemini 等接口。具体可用模型取决于上游账号权限与分组配置。
- **请求调度** 按渠道和分组选择可用账号，支持会话保持、限流与故障切换。
- **用量管理** 可按用户、密钥和模型查看请求、令牌消耗及费用，也可启用订阅与配额。
- **界面** 首页、登录和注册共用明暗主题。点击奶龙可触发弹跳动画，聚焦密码框时奶龙会戴上眼罩。

## 本地启动

安装 Git、Docker 和 Docker Compose v2 或更高版本。在 Bash 中执行以下命令，从本仓库的源码构建应用，并启动 PostgreSQL 18 和 Redis 8。

```bash
git clone https://github.com/kerntau/longapi.git
cd longapi/deploy
mkdir -p data postgres_data redis_data
umask 077
if [ ! -e .env ]; then
  cat > .env <<EOF
COMPOSE_PROJECT_NAME=longapi
BIND_HOST=127.0.0.1
SERVER_PORT=8080
POSTGRES_PASSWORD=$(openssl rand -hex 32)
REDIS_PASSWORD=$(openssl rand -hex 32)
JWT_SECRET=$(openssl rand -hex 32)
TOTP_ENCRYPTION_KEY=$(openssl rand -hex 32)
EOF
fi
docker compose -f docker-compose.dev.yml up -d --build
docker compose -f docker-compose.dev.yml ps
```

上述命令使用 OpenSSL 生成独立的随机密钥。已有 `.env` 的部署会保留原配置。启动完成后，访问 [首页](http://127.0.0.1:8080/home) 或 [登录页](http://127.0.0.1:8080/login)。在本机查看首次生成的管理员邮箱与密码，登录后及时修改密码。

```bash
docker compose -f docker-compose.dev.yml logs sub2api | grep 'Generated admin'
curl -fsS http://127.0.0.1:8080/health
```

开发配置默认只对本机开放，并使用宿主机的 `7897` 端口作为出站代理。如果环境不同，请按实际情况调整 [开发版 Compose](deploy/docker-compose.dev.yml) 的代理配置。部署到公网前，请单独配置 HTTPS、访问控制和生产运行参数。

## 接入模型

如使用 Gemini CLI 或 Antigravity 的 OAuth 登录，请在 `deploy/.env` 中分别配置已获授权的 `GEMINI_CLI_OAUTH_CLIENT_SECRET` 或 `ANTIGRAVITY_OAUTH_CLIENT_SECRET`。修改后在 `deploy` 目录运行 `docker compose -f docker-compose.dev.yml up -d --no-build sub2api`。使用其他接入方式可跳过此步骤。

1. 使用管理员账号登录，在「分组管理」创建分组，在「账号管理」添加有权使用的上游账号并关联分组。
2. 在「系统设置」按需开启注册、邮箱验证或邀请码。已有用户可以直接登录。
3. 进入「API 密钥」创建密钥。如果使用 OpenAI 兼容客户端，将 Base URL 设为 `http://127.0.0.1:8080/v1`，并填入网关密钥。

设置本机环境变量 `NAILONG_API_KEY` 后，可查询当前密钥可访问的模型。

```bash
curl -fsS http://127.0.0.1:8080/v1/models \
  -H "Authorization: Bearer $NAILONG_API_KEY"
```

## 源码构建

使用 Go 1.27.5、Node.js 24 和 pnpm 9。从仓库根目录依次构建前端和后端。Vite 会把页面写入 `backend/internal/web/dist`，Go 再将它们嵌入可执行文件。

```bash
cd frontend
pnpm install --frozen-lockfile
pnpm run build
cd ../backend
CGO_ENABLED=0 go build -mod=readonly -tags embed -ldflags="-s -w" -o bin/nailong-api ./cmd/server
./bin/nailong-api -version
```

只运行二进制时，请准备 PostgreSQL 和 Redis。在 `backend` 下启动 `./bin/nailong-api`，首次访问时按安装向导完成配置。

## 维护与资料

- 完整发布后，可从 [GitHub Releases](https://github.com/kerntau/longapi/releases) 下载 Linux 安装包。`uname -m` 输出 `x86_64` 时选 `amd64`，输出 `aarch64` 时选 `arm64`。使用 `checksums.txt` 校验后解压，保留 `resources` 目录，运行 `./sub2api`。首次配置前请限制外部访问。
- 维护者将 `backend/cmd/server/VERSION` 更新为新版本号并提交后，推送指向该提交的同版本 `v` 标签即可触发 [Release](https://github.com/kerntau/longapi/actions/workflows/release.yml)。完整发布同时生成 `ghcr.io/kerntau/longapi` 的 Linux amd64 和 arm64 镜像。手动运行默认仅试构建，填写 `main` 即可验证当前分支。请勿推送指向原版 Sub2API 源码的上游标签。
- 在 `deploy` 目录运行 `docker compose -f docker-compose.dev.yml stop` 停止服务，用 `start` 恢复。更新源码后执行 `up -d --build` 重新构建。
- 迁移前备份 PostgreSQL、Redis、`deploy/data` 及 `deploy/.env`。请勿将真实配置、数据库或密钥提交到仓库。
- [中文使用参考](README_CN.md) · [日本語](README_JA.md) · [管理 API](docs/admin-api-keys.md) · [MCP](docs/mcp.md) · [插件开发](docs/PLUGIN_DEVELOPMENT.md)

## 来源与许可

本项目基于 [Sub2API](https://github.com/Wei-Shaw/sub2api) 开发，保留原项目的版权声明。源代码沿用 [GNU LGPL v3.0 或更高版本](LICENSE)。使用上游服务时，请遵守相应的服务条款。品牌图像的使用和分发请另行确认授权。

Copyright (c) 2026 Wesley Liddick
