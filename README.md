# 图文系统

一个基于 Go 和 Vue 的图文笔记社区，支持注册登录、资料管理、图片上传、笔记发布、时间线浏览、点赞、一级评论和站内通知。

后端使用 Gin、GORM、MySQL、Redis 和 RabbitMQ，前端使用 Vue 3、TypeScript 和 Vite。Redis 管理登录会话并缓存笔记读取结果。发布和互动产生的待投递事件随业务数据写入 MySQL，后台通过 RabbitMQ 更新时间线或生成通知。

## 本地部署

准备 Docker 和 Docker Compose，在仓库根目录操作。首先从样例创建本地配置文件。以下是 PowerShell 命令。

```powershell
foreach ($config in '.env.docker', '.env.mysql', '.env.redis') {
    if (-not (Test-Path -LiteralPath $config)) {
        Copy-Item -LiteralPath "${config}.example" -Destination $config
    }
}
```

替换三份文件中的 `CHANGE_ME_...` 占位值：

| 配置文件 | 需要填写 |
| --- | --- |
| `.env.mysql` | `MYSQL_PASSWORD`（应用用户密码）和 `MYSQL_ROOT_PASSWORD` |
| `.env.redis` | `REDIS_PASSWORD` |
| `.env.docker` | `MYSQL_DSN` 中的密码与 `.env.mysql` 的 `MYSQL_PASSWORD` 一致，`REDIS_PASSWORD` 与 `.env.redis` 一致，`JWT_SECRET` 使用随机字符串。其余连接地址沿用样例。 |

配置完成后，用一条命令构建前后端镜像并启动五个服务：

```powershell
docker compose up -d --build
```

- 浏览器入口为 <http://127.0.0.1:8080>，Nginx 提供页面并转发 API 和图片请求。
- 直接调试 Go 后端可访问 <http://127.0.0.1:8081>。
- 用 `docker compose ps` 查看容器状态，用 `docker compose logs backend` 查看后端启动日志。
- 已有镜像时可用 `docker compose up -d` 启动。用 `docker compose stop` 停止容器，数据库仍保存在 Docker 卷里，上传文件位于 `backend/.run/uploads/`。

首次启动是空库。可以注册两个账号，用账号 A 上传图片并发笔记，用账号 B 点赞和评论，再切回 A 查看通知。两份登录状态可以分别保存在两个浏览器标签页里。

## 接口清单

以下 23 个业务接口均为 `POST`。表中路径可直接用于后端端口 `8081`。通过前端端口 `8080` 调用时，在路径前加 `/api`，例如 `/api/note/listLatest`。鉴权一栏为「是」的接口需要请求头 `Authorization: Bearer <access_token>`。请求体默认使用 JSON，文件上传使用 `multipart/form-data`。

### 账号与资料

| 路径 | 用途 | 鉴权 | 请求字段 | 成功响应 |
| --- | --- | --- | --- | --- |
| `/user/register` | 注册 | 否 | `username`、`password` | `message` |
| `/user/login` | 登录并建立会话 | 否 | `username`、`password` | `access_token`、`refresh_token` |
| `/user/refresh` | 换取新访问令牌 | 凭刷新令牌 | `refresh_token` | `access_token` |
| `/user/logout` | 退出并撤销会话 | 是 | 无 | `message` |
| `/user/findByID` | 按 ID 查用户名 | 否 | `id` | `username` |
| `/user/findByUsername` | 按用户名查 ID | 否 | `username` | `id` |
| `/user/getProfile` | 查公开资料 | 否 | `id` | `id`、`username`、`avatar_url`、`bio` |
| `/user/changePassword` | 凭原密码改密并撤销会话 | 凭原密码 | `username`、`old_password`、`new_password`、`confirm_new_password` | `message`，之后需重新登录 |
| `/user/rename` | 修改自己的用户名 | 是 | `new_username` | 新的 `access_token` |
| `/user/uploadAvatar` | 更新头像 | 是 | 文件字段 `file` | `avatar_url` |
| `/user/updateProfile` | 修改简介 | 是 | `bio` | `message` |

### 图片与笔记

| 路径 | 用途 | 鉴权 | 请求字段 | 成功响应 |
| --- | --- | --- | --- | --- |
| `/image/upload` | 上传单张笔记素材 | 是 | 文件字段 `file` | 图片 `id`、`url` |
| `/note/publish` | 发布笔记并关联标签 | 是 | `title`、可选 `description`、`image_ids` | 新笔记 `id` |
| `/note/listLatest` | 分页查询最新笔记 | 否 | `limit`、`latest_time` | `note_list`、`next_time`、`has_more` |
| `/note/getDetail` | 查看笔记详情 | 否 | `id` | 笔记内容、作者、图片和标签 |
| `/note/like` | 点赞 | 是 | `note_id` | `liked: true` |
| `/note/unlike` | 取消点赞 | 是 | `note_id` | `liked: false` |
| `/note/isLiked` | 查询自己的点赞状态 | 是 | `note_id` | `liked` |
| `/note/delete` | 软删除自己的笔记 | 是 | `note_id` | `deleted: true` |

发布时可带 1 至 9 张本人上传的图片，按 `image_ids` 的顺序展示，第一张用作封面。首次查询列表时传 `latest_time: 0`，后续用 `next_time` 作为新的毫秒游标。

### 评论和通知

| 路径 | 用途 | 鉴权 | 请求字段 | 成功响应 |
| --- | --- | --- | --- | --- |
| `/comment/publish` | 发表一级评论 | 是 | `note_id`、`content` | 评论 `id` |
| `/comment/listAll` | 查询笔记的一级评论 | 否 | `note_id` | 评论数组，每项含 `id`、`author_id`、`content`、`created_at` |
| `/comment/delete` | 删除自己的评论 | 是 | `comment_id` | `deleted: true` |
| `/notification/list` | 查询本人最近的点赞和评论通知 | 是 | 无 | `notifications` 数组，最多 50 条。每项含 `id`、`type`、`note_id`、`sender_id`、`created_at`，评论通知另含 `comment_id` |

图片和头像使用 `GET /static/*filepath` 读取，`HEAD /static/*filepath` 可查询响应头。这两种请求都可以直接使用返回的 `url` 或 `avatar_url`。

常见错误通过 JSON 的 `err` 字段返回。参数错误通常为 `400`，凭据或会话错误为 `401`，资源不存在为 `404`，用户名冲突为 `409`，登录请求超限为 `429`。

### 请求示例

```powershell
Invoke-RestMethod -Method Post -Uri 'http://127.0.0.1:8080/api/note/listLatest' -ContentType 'application/json' -Body '{"limit":10,"latest_time":0}'
```
