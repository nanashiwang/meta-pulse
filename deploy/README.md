# Meta Pulse 服务器部署

正式版本支持 `metar update --release v0.1.1`，完成发布清单验证、完整构建和实际镜像版本核对。发布与恢复步骤见 [版本流程](../docs/RELEASE.md)。

本目录提供 Linux + Docker Compose v2 的首次部署和一键更新脚本：

- `install.sh`：初始化生产配置、生成随机凭据、启动依赖、执行迁移、启动服务并检查 `/readyz`。
- `update.sh`：加锁拉取远程分支、备份配置、构建镜像、执行前向迁移、重建服务并检查 `/readyz`。
- `metar.sh` / `install-cli.sh`：数字菜单与 `metar` 子命令，以及一次性命令注册。
- `meta-pulse.env.example`：生产配置模板。
- `test.sh` / `update_test.sh`：不连接真实 Docker、不执行远程更新的脚本回归。
- `config-test.sh`：用测试凭据渲染实际生产 Compose，验证 API/Worker/Tool 的最小权限配置；不读取真实 `.env`、不连接业务数据库。
- `build-blog.sh`：使用一次性 Node 容器和锁文件构建纯静态博客，不在生产机运行 Vite 开发服务。
- `nginx/renew.sh` / `nginx/install-renewal-timer.sh`：续期 `metarhub.com` 证书并安全重载网关。

## 部署边界

脚本只部署 Meta Pulse 自身的 Pulse MySQL、Redis、API、Worker 和 Answer 容器，不会：

- 修改或重启 new-api；
- 写入 new-api 用户余额或 LOG_DB；
- 给 Pulse、Answer、MySQL、Redis 发布宿主机端口；
- 删除 Docker 数据卷或执行 `docker compose down -v`；
- 自动修改 Nginx、TLS、DNS 或公网防火墙。

new-api 必须先独立部署，并提供 Signed BFF、Internal Benefit API、LOG_DB 只读账号及现有 Forum SSO Bridge。new-api 可以位于另一台服务器并独立更新；社区服务器不运行第二套 new-api。公网仅开放新的社区域名，参见 [`deploy/nginx/README.md`](nginx/README.md)。当根目录的宿主机覆盖配置包含 `gateway` 服务时，`update.sh` 会在博客变更后重建静态产物，并校验、启动和热重载网关。

## 社区静态前端

启用 `gateway` 时，部署脚本会依次构建 VitePress 与 METAR 正式前端：

```bash
./deploy/build-blog.sh
./deploy/build-community.sh
```

正式产物位于 `sites/blog/docs/.vitepress/dist/metar/`，复用现有 `/var/www/blog` 只读挂载。Nginx 只在精确 `/` 返回该首页；Answer 的 `/questions`、`/users/*`、`/answer/api/*`、Connector 和 callback 路径不被静态前端接管。生产构建缺失时网关返回 404，不回退到原型或 mock。

## 首次部署

服务器要求：Linux、Docker、Docker Compose v2、Git、OpenSSL、`flock`（通常由 util-linux 提供）。推荐使用专用部署用户，并让该用户加入 `docker` 用户组。

```bash
git clone https://github.com/nanashiwang/meta-pulse.git /opt/meta-pulse
cd /opt/meta-pulse
./deploy/install.sh
```

首次运行会在 `/opt/meta-pulse/.env` 创建配置并自动生成 Pulse/Forum 数据库密码及 HMAC 随机密钥。API 消费已退役，无需配置日志库；确认 Benefit 内部地址和密钥后执行：

```bash
chmod 600 .env
vi .env
./deploy/install.sh
```

也可以在非交互场景通过环境变量注入外部配置（不要把 DSN 放进命令行参数）：

```bash
NEWAPI_INTERNAL_BASE_URL='http://<new-api私网地址>:3000' \
./deploy/install.sh
```

注意：脚本生成的 `PULSE_SERVICE_HMAC_SECRET`、`PULSE_FORUM_HMAC_SECRET`、`PULSE_USER_BFF_HMAC_SECRET`、`PULSE_ADMIN_HMAC_SECRET` 需要同步到对应服务。`PULSE_FORUM_HMAC_SECRET` 只用于 Answer → Pulse 的只读 Profile 请求，必须复制到插件 `pulse_hmac_secret`，不得复用可访问 new-api Benefit 的 `PULSE_SERVICE_HMAC_SECRET`。Forum SSO 另用独立密钥，可执行 `openssl rand -hex 32` 生成；它只配置到 new-api 的 `PULSE_FORUM_SSO_SECRET` 与 Answer 插件 `sso_hmac_secret`，且不得与插件 `pulse_hmac_secret` 复用。配置不一致或密钥复用时应保持功能不可用，不要降低验签要求。

跨服务器部署时，可以创建仓库根目录下忽略提交的 `docker-compose.override.yml`，安装、更新、备份和健康检查会自动合并该文件。它只适合保存宿主机专属的端口绑定等配置，禁止写入密钥。例如只将 Pulse API 发布到 WireGuard 地址：

```yaml
services:
  pulse-api:
    ports:
      - "10.77.0.2:8088:8088"
```

也可以通过 `META_PULSE_COMPOSE_OVERRIDE_FILE=/绝对路径/compose.yml` 指定其他覆盖文件。生产环境不得将 `8088` 无限制发布到公网。

## Answer 初始化与账号绑定

升级后的 Pulse 参数和签名密钥可通过 METAR 管理员 `/#/admin/pulse` 配置，首次需在插件设置填入 `admin_hmac_secret` 与 Pulse 运营密钥配对。新迁移 `00012` 与 API/Worker 私钥持久卷必须一起保留，部署更新会备份已有私钥卷；详见 [管理员配置与恢复](../docs/METAR_ADMIN_SETTINGS.md)。原 `.env` 作为部署基线保留，网页覆盖优先，既有部署的业务密钥不自动轮换。

首次启动后，先通过新社区域名完成 Answer 初始化，并在后台确认：

1. 开启本地注册和密码登录，配置站点 URL、发信服务与管理员；
2. 启用 `Meta Pulse` 插件；Compose 已仅向 forum 容器注入 `FORUM_BINDING_GUARD_DSN`；
3. 插件配置：

   ```text
   newapi_base_url       https://meta-api.com
   pulse_base_url        http://pulse-api:8088
   sso_hmac_secret       与 new-api PULSE_FORUM_SSO_SECRET 相同
   sso_hmac_secret_previous  仅密钥轮换窗口使用
   pulse_hmac_secret     与 PULSE_FORUM_HMAC_SECRET 相同（只读 Profile 专用）
   nonce_redis_url       redis://redis:6379/2
   level_badge_enabled   true
   ```

已部署站点的“登录元衡用户”跳转地址来自 Answer 后台 Meta Pulse 插件的 `newapi_base_url`，不是静态前端配置。请将该字段设置为 `https://meta-api.com` 并保存；新版插件在生成浏览器入口时会将已保存的 HTTPS 元衡旧根地址（`meta-api.vip`、`cn.meta-api.vip`、`nan.meta-api.vip`）兼容到 `.com`，并在配置界面展示有效地址；不会主动改写数据库。自定义部署地址保持原值。需重建并部署 forum 后生效。

4. 在 new-api 线上只增加：

   ```env
   PULSE_FORUM_SSO_SECRET=<论坛 SSO 独立密钥>
   PULSE_FORUM_SSO_CALLBACK_URL=https://<新社区域名>/api/user-center/login/callback
   ```

5. 使用原 Compose/编排做零停机重建并验证；不改 new-api 源码、数据库或现有业务路由。

绑定是可选的。Answer 本地账号、密码、资料和封禁保持权威；同一 Answer/new-api 账号只能一对一绑定，普通解绑和换绑会被数据库拒绝。身份纠错只能在备份、维护窗口和审计工单下处理。

部署成功后查看：

```bash
docker compose --env-file .env -f docker-compose.yml ps
docker compose --env-file .env -f docker-compose.yml logs -f pulse-api pulse-worker
```

若只需临时启动 API 验收，可显式使用 `--skip-worker`；这不是完整生产部署，不能作为正式上线状态：

```bash
./deploy/install.sh --skip-worker
```

## 一键更新

已注册快捷命令时，可直接使用 `metar update`；参数与下方脚本一致。

默认更新当前分支。脚本要求 tracked 工作区干净，先取得 Git lock，再只读校验已有 `.env`。配置缺失、空密钥或占位密码会直接停止，必须从备份恢复原凭据；更新绝不会自动生成新密码/随机种子。安装支持的 shell 配置注入不适用于更新，Compose 也不会使用继承的 `PULSE_*`、`NEWAPI_*`、`FORUM_*` 或 `COMPOSE_PROJECT_NAME` 覆盖已校验文件：

```bash
cd /opt/meta-pulse
./deploy/update.sh
```

常用选项：

```bash
./deploy/update.sh --force          # 同提交重新部署：失败重试或应用配置变更
./deploy/update.sh --ref main       # 指定远程分支
./deploy/update.sh --skip-forum    # 只更新 Pulse，不重建 Answer；new-api 始终独立更新
./deploy/update.sh --no-build      # 仅使用已有镜像（仅适合已预构建场景）
```

更新顺序是：加锁 → 只读校验配置 → fetch 并固定目标 SHA、检查快进关系并核对运行镜像→ 备份原 `.env` 和 Compose → 备份运行中的 Pulse/Forum 数据库 → 快进合并目标提交 → 校验 Compose → 构建新镜像 → 排空/停止旧 Pulse API → `migrate-up` → 重建服务 → API/Worker `/readyz`。`.env` 填写 `INTEL_DB_PASSWORD` 启用模型榜后，同一次更新还会先备份 `metar_intel`，并在 Pulse 与论坛就绪后构建、迁移、重建 `intel-api`/`intel-worker`；模型榜失败只告警，不影响其他服务的更新结果。迁移只前进，不执行 down；失败时会输出容器日志、原 commit 和备份位置，不会伪造成功。若 `deploy/nginx/meta-pulse.conf` 发生变更，脚本会强制重建网关容器，避免直接文件挂载因 inode 未更新而继续使用旧配置；无网关配置变更时仅执行常规启动与 reload。

### 同提交不等于已部署

分支检查读取当前 Compose 项目中 `pulse-api`、`pulse-worker` 和 `forum` 的运行容器，逐个比对完整提交号。`--skip-worker` / `--skip-forum` 只检查本次选择的服务。正常更新在健康及站点检查后再次核对，不接受“容器健康但仍运行旧镜像”。指定版本更新还核对版本号。

| 看到的状态 | 更新器的处理 |
|---|---|
| 源码与所选容器一致，无未完成的验收 | 略过备份、构建、迁移与重启；仍执行既有缓存维护。版本一致不等于业务健康检查。 |
| 源码已快进，至少一个运行版本确认为旧提交，其余均可确认 | 普通全量分支更新最多补建一次。重新备份、构建、校验扩展并验收；启用网关时一并重建博客、社区和网关，不能只看上次快进后的差异。 |
| 容器缺失、多实例、读取失败、标签不完整、历史未知或分叉 | 不猜版本，不因一次观察失败重启服务。先查项目、镜像与运行状态，再决定是否显式恢复。 |
| 自动补建失败，或镜像已变但验收中止 | 后续同提交检查返回错误，不反复生成备份。排除原因、确认恢复条件后使用 `metar update --force` 或正常更新至新的提交。 |
| 显式跳过组件或构建 | 不在同提交轮询中扩大范围。局部更新不能代替完整验收；明确恢复全量时保留正确的站点覆盖和环境文件。 |

更新锁所在的 Git 目录内用 `meta-pulse-rollout` 记录目标提交与未完成阶段，不含配置、补丁内容或密钥。不要把它当作上线凭据或直接删除以解除保护。完整验收后清除。`--force` 仍检查备份、快进和站点完整性；`--release` 仍要求完整发布核验。网关启用且重新构建前端时，宿主机校验入口与脚本、样式清单，容器内核对实际读到的首页和主脚本。

旧脚本首次快进仍按旧流程执行，本次前端构建入口本身有变更，会被旧的前端差异检查识别。新轮询逻辑从下次调用生效。自动跟踪 `main` 的站点应先用 `preflight/` 分支完成隔离 CI，再按站点授权合入，不能将 CI 成功当作站点扩展已验证或已部署。

每次实际部署的 `.env`、更新前 Compose 配置和数据库 dump 位于：

```text
.data/deploy-backups/<UTC 时间>-<旧 commit>-<PID>/
```

### 部署备份保留与预览

更新需要 Python 3（标准库即可）。`metar update` 透传以下参数：

```bash
./deploy/update.sh --backup-preview               # 只预览现有备份，不更新、不删除
./deploy/update.sh --backup-preview --backup-keep 5
./deploy/update.sh --backup-keep 5                 # 全部更新与验收成功后清理
META_PULSE_BACKUP_KEEP=5 ./deploy/update.sh         # shell 默认值，CLI 优先
./deploy/update.sh --backup-keep 0                 # 关闭清理，仍创建备份
```

默认保留最近 **1 份成功更新前备份**，当前成功更新计入数量且始终保护；`1` 至少留下本次更新前的回滚基线，`0` 禁用清理，范围为 0..999999。不读取 `.env` 中的保留参数。目录按 UTC 创建名称倒序排列，同秒以名称稳定排序；时钟回拨也不会删除当前备份。预览显示 `DELETE` 候选和 `KEEP` 原因，使用与实际清理相同的筛选规则；下一次更新会新增一份备份，所以其清理名单可能与当前预览不同。

仅处理 `.data/deploy-backups` 下格式正确且状态可识别的目录。备份创建时记录 `running`，更新失败记为 `failed`，全部验收成功才记录 `success`。成功备份按数量保留；早于最近成功更新的 `failed` 和遗留 `running` 一并回收，不再永久累积。比最近成功更新更新的失败/中断现场继续保护，直到后续成功更新；没有安全的成功基线时不清理失败现场。更新中允许暂时保留新旧两份，避免不完整的新备份替换唯一恢复点。

旧版无状态、损坏状态、未知目录、链接或特殊文件仍保护。显式 `.keep` 保留额外恢复点，不占普通历史名额。数量不是磁盘配额；本策略不清理异地恢复集、迁移归档、数据库或用户上传。

已有服务器可持同一更新锁，先预览，再单独清理（无需触发部署）：

```bash
cd /opt/meta-pulse
(
  flock -n 9 || exit 1
  python3 deploy/backup-retention.py preview "$PWD" --keep 1
  python3 deploy/backup-retention.py prune "$PWD" --keep 1
) 9>.git/meta-pulse-update.lock
```

`prune` 不修改备份状态，复用相同筛选及安全删除逻辑；重复执行安全。

同一个 Git flock 覆盖备份、更新、全部健康检查、版本核验、可选 `--accept-ingest` 和清理；并发更新或预览立即拒绝。预览无需 Docker、`.env` 或网络，但仍需 Git、flock 和 Python。只有完整通过所请求的验收才发布成功状态；更新出口或持锁的单独清理均依据成功基线淘汰旧备份；清理错误单独警告，不把已经成功的更新报成部署失败。

根路径不可配置，拒绝路径中的符号链接与 `..`；按目录描述符访问和删除，不跟随链接，也拒绝跨设备目录、硬链接与特殊文件。不触及 `.data/static-builds`、数据卷或其他目录。拥有备份目录写权限的管理员属于信任边界；维护时不要绕过更新锁并发移动目录。备份并不保证迁移可逆，恢复仍需核对数据库与运行密钥。

首次从旧脚本拉取此版本的那次更新仍按旧逻辑执行，后续调用新脚本才启用保留；旧备份不会被自动补记成功。不要为释放空间手工伪造成功状态。

## 状态、迁移和日志

```bash
# 服务状态
docker compose --env-file .env -f docker-compose.yml ps

# 迁移状态
docker compose --env-file .env -f docker-compose.yml run --rm --no-deps \
  --entrypoint meta-pulse-tool pulse-api migrate-status

# 全部日志
docker compose --env-file .env -f docker-compose.yml logs -f
```

## 回滚原则

代码回退不能等同于数据库回滚。更新失败时先查看脚本提示和备份，再确认新迁移对旧版本兼容；不要直接执行 destructive migration 或删除数据卷。回退需用配套的旧版本、已核准的本机覆盖、站点输入和已验证镜像。不要只按基础 Compose 文件重建，这会遗漏站点扩展和附件挂载。

如果新版本已经写入不可逆 schema，必须按数据库备份/恢复方案处理，禁止用 `docker compose down -v`“解决”问题。

正式关闭 `PULSE_REWARD_SHADOW_MODE` 前，仍需完成 new-api Benefit 实际到账、Query/Reconciliation、密钥轮换、限流，以及 Answer 本地注册/邮件确认、绑定和跨实例 Redis flow/nonce 外部验收；本脚本不会替代这些验收。


## 监控与最小权限

API 使用服务/BFF/Admin/随机密钥；Worker 只需要服务/随机密钥和 Benefit 地址，不能为了通过启动校验给它额外分发 BFF/Admin 密钥。迁移工具不需要签名密钥。可用 `meta-pulse-tool config-check --role worker` 校验对应环境（角色也支持 `api`、`tool`）；命令不连接数据库、不输出密钥。

Prometheus 必须能访问 Docker 私网，可配置两组抓取目标（不要发布宿主机端口）：

```yaml
scrape_configs:
  - job_name: pulse-api
    static_configs:
      - targets: ['pulse-api:8088']
  - job_name: pulse-worker
    static_configs:
      - targets: ['pulse-worker:8089']
```

- API `/metrics`：HTTP 计数，按路由模板分组。
- Worker `/metrics`：真实账本差异、结算 retry/dead、预算、周期/任务失败、采集新鲜度。
- 需要同时告警抓取失败、`meta_pulse_operations_up == 0` 和 `time() - meta_pulse_operations_last_success_timestamp_seconds > 120`。首次采集前业务值为 NaN；失败时保留旧值但将 up 设为 0，不能把陈旧数据当作正常。
- Worker `/readyz` 只检查 Pulse MySQL/Redis；不连接已退役的 LOG_DB。启动后各任务独立超时，慢论坛查询不消耗结算和对账的任务预算。

## 幂等升级与回归

首次从旧部署脚本升级到本版时，先备份已有 `.env`，在 tracked 工作区干净的前提下用 `git pull --ff-only` 获取新脚本，再执行 `./deploy/update.sh`；已经运行的旧脚本不会自动获得本版的保护。旧 `.env` 还没有 `PULSE_FORUM_HMAC_SECRET` 时，先用 `openssl rand -hex 32` 生成并补入 `.env`，更新 Pulse API 后再把同值写入 Answer 插件 `pulse_hmac_secret`；过渡期只影响等级徽章，不影响 Answer 本地登录、论坛内容或 new-api 业务。不得继续让论坛复用 `PULSE_SERVICE_HMAC_SECRET`。

本次新增 `00009_action_replay_indexes.sql`，只添加历史请求/动作查询索引，不改写任何账本、金额或旧幂等记录。更新脚本在迁移前通过 `compose stop -t 15 pulse-api` 排空/停止旧 API 的在途写请求，不能混跑新旧 Action 实现；这会短暂停用 Pulse API，但不会停止 new-api 的模型、计费或登录服务。新操作需要新的 action id/key；网络重试复用原值，跨周期也返回原结果。历史同 key/action 已有多笔结果时返回 conflict，必须人工核对，禁止删除记录后重发。

若需回退到不认识稳定幂等范围的旧版本，应先在 new-api BFF 封闭 Action 入口并解决回放兼容，优先采用向前修复；不能只回退二进制后继续发奖，更不能恢复旧库抹掉已经提交/到账的奖励。

```bash
make test                # Go + 更新脚本离线回归
make deploy-config-test  # 实际 Compose 渲染 + 生产角色校验
make test-integration          # 需要专用测试库 PULSE_INTEGRATION_DSN
make test-forum-integration    # 需要专用测试库 FORUM_INTEGRATION_DSN
```

集成 DSN 必须指向可丢弃的独立 MySQL 8 测试库，禁止指向现有业务库。论坛集成测试会 DROP/重建 Answer 测试表，因此 schema 名必须以 `_integration`、`-integration`、`_test` 或 `-test` 结尾。MySQL 开启 binary logging 时需允许创建账本保护触发器（`log_bin_trust_function_creators=1`）；CI 自动创建隔离服务并设置该项。真实服务器的安装、更新、备份恢复和公网身份链路仍需另外验收。


## 运营入口与摄入验收

运营只读页面在 **new-api 的 `/console/pulse-ops`**，不是社区域名的 `/admin`。已有代码链路为管理员会话 → `/api/pulse/ops/overview` → Pulse `/v1/internal/admin/operations/overview`。new-api 需配置 Pulse 私网地址 `PULSE_INTERNAL_URL` 与独立 `PULSE_ADMIN_HMAC_SECRET`，后者与 Pulse API 同名配置一致；new-api 控制台中已保存的对应选项优先于环境变量。不得向浏览器或社区静态配置分发密钥。

上线后确认管理员能读取奖励规则与结算诊断、普通用户被拒绝。消费摄入已退役，概览返回 `api_usage_enabled=false`、`contribution_status=retired` 和空消费游标，不再监控消费积压。

升级需同时更新 API、Worker、forum 与工具。Worker 不再连接 LOG_DB，保留结算、对账和健康检查。全部旧进程停止后，才可在 Meta API 回收 Pulse 专用日志只读账号。历史数据保留；回滚旧版会恢复摄入。

## metar 快捷管理命令

已有部署先用原更新脚本获取新命令并完成构建，再注册一次入口。默认位置为 `/usr/local/bin/metar`；不要先手动拉取再升级，以免丢失静态资源变更检测所需的旧 commit：

```bash
cd /opt/meta-pulse
./deploy/update.sh --ref main
bash deploy/install-cli.sh
metar
```

若当前用户没有 `/usr/local/bin` 写权限，可用 `sudo bash deploy/install-cli.sh` 安装。普通用户也可选择个人目录：

```bash
bash deploy/install-cli.sh --bin-dir "$HOME/.local/bin"
export PATH="$HOME/.local/bin:$PATH"
```

把 PATH 设置加入自己的 shell 配置后永久生效。命令安装不授予 Docker 或仓库写权限；运行时仍使用当前用户已有权限。安装器不会覆盖同名非 METAR 命令。仓库被移动后，需要在新目录重新运行安装器。

输入 `metar` 显示：

```text
1. 升级
2. 重启全部服务
3. 停止全部服务
4. 启动全部服务
5. 查看状态
6. 查看最近日志
7. 卸载服务（保留数据）
0. 退出
```

也支持直接调用：

| 命令 | 行为 |
| --- | --- |
| `metar update` | 复用升级脚本：锁、远程版本检查、按需备份、Git 快进、构建、迁移、健康检查 |
| `metar update --ref main --skip-forum` | 指定分支升级，跳过论坛重建 |
| `metar start` | 用现有镜像启动整套服务；也可恢复保留数据的卸载 |
| `metar restart` | 重启整套服务，随后检查各容器和 Pulse `/readyz` |
| `metar stop` | 停止整套服务，保留容器及数据 |
| `metar status` | 显示容器状态 |
| `metar logs pulse-worker -f` | 跟踪 Worker 日志；不加 `-f` 只显示最近 100 行 |
| `metar uninstall` | 输入 `UNINSTALL` 后移除容器与网络，保留数据卷、镜像、配置、源码和快捷命令 |
| `metar uninstall --yes` | 脚本环境显式确认上述保留数据的卸载 |
| `metar help` | 查看命令帮助 |

管理范围是本仓库 Compose 及其宿主机覆盖配置中的服务，包含社区、Pulse、数据库和网关。停止/重启/卸载会造成社区和 Pulse 暂时不可用，但不会操作独立部署的 new-api。命令不提供清空数据卷选项，卸载也不清除证书、定时任务或系统 Docker。

博客重建将原静态目录保留在 `.data/static-builds/blog-*/dist`，网关在长时间镜像构建期间继续读取旧内容；失败时也保留它。成功后网关会重建并挂载新目录。旧静态目录不会自动删除，清理前必须确认运行容器已不再使用对应目录；这份副本不替代数据库、配置与密钥备份。

自定义环境文件可用 `metar --env-file /path/to/production.env status`；覆盖配置继续使用 `META_PULSE_COMPOSE_OVERRIDE_FILE`。命令复用 `lib.sh` 的配置隔离，不允许 shell 中的应用凭据隐式覆盖 `.env`。升级、启动、重启、停止、卸载使用同一把部署锁，不允许并发执行；状态与日志查询不占锁。

启动前应已完成首次部署和数据库迁移；`metar start` 不构建镜像、不执行迁移，代码升级应使用 `metar update`。启动器指向仓库中的脚本，后续 Git 更新会自动更新命令实现，无需重复安装快捷命令。


### 消费摄入验收已退役

`--accept-ingest`、`deploy/accept-ingest.py` 及工具 `ingest-snapshot/backfill/backtest/cursor-seek/access-check` 均在访问数据库前拒绝执行。升级脚本调用方需移除旧参数。

使用 `./deploy/update.sh --ref main` 完整升级，再核对 API/Worker/Forum 版本与健康、社区任务赠券、抽奖恢复和 Benefit 实际到账。确认新版 Worker 不出现 `usage_ingest` 任务，观察窗口内无新增 API Usage/贡献记录且消费游标不变。无调用数据不能作为独立证明，需同时核对实际镜像 revision 和任务组成。发布本身不代表生产验收。

## 基础设施外置与完整恢复集

默认仍使用本地 MySQL/Redis。独立外部模式、TLS/连接池、Answer 连接同步、`metar backup`、加密仓库回读、恢复演练和定时器见 [基础设施操作说明](../docs/INFRASTRUCTURE.md)。外部模式必须使用本项目部署入口组合对应 overlays，不直接执行裸 `docker compose up`。

## 可选 DNS 出口探测

设置 `DNS_PROBE_ENABLED=true` 和本机公网 `DNS_PROBE_BIND_IP` 后，安装/更新脚本独立构建与重建 dnsprobe 服务；失败告警不阻断论坛或 Pulse。必须完成子域 NS 委派、UDP/TCP 53 和浏览器实际回读，详见 [DNS 探测](../docs/DNS_PROBE.md)。仅发布代码不会自动启用服务。

### 构建缓存与磁盘保护

`metar update` 在更新锁内、检查远程提交前维护本机 default Docker builder 缓存；即使没有新版本，也会维护。构建缓存与 `.data/deploy-backups` 完全独立：前者是可再生成的编译中间层，后者是恢复用数据，仍按原备份保留规则处理。

维护使用 `docker buildx prune --all --force --max-used-space 8GB --min-free-space 21474836480`（旧版支持 `--keep-storage 8GB` 时兼容）。仅回收未使用构建缓存；不删除镜像、容器、卷、数据库 binlog、用户上传或备份。它会影响同一默认 builder 下其他项目的缓存，可能增加下次编译时间。需要本机 default context、Unix socket 和支持容量参数的 Buildx；远程/custom builder 拒绝执行，不能拿本地磁盘数据误判远端。

仓库、Docker 数据目录以及存在的 `/var/lib/containerd` 所在文件系统必须各有至少 **20 GiB 可用空间**；不足或清理失败则停止更新。备份后、构建前复查，实际更新退出时再次维护，维护失败返回非零并提示。8 GB 是回收目标而非硬配额，正在使用的缓存不能回收；20 GiB 也是前置阈值，不能保证任意单次构建峰值。失败/受保护备份、镜像、日志或上传增长仍需管理员诊断。

常规回收后读取 `buildx du` 含 shared 的总量；超过 **16 GB**，或任一受检文件系统空闲不足 **30 GiB**，再完整回收未使用构建缓存并回读。缓存仍超限或空间不足 20 GiB 返回失败，不把 Docker 命令成功等同于容量受控。触发完整回收后下次构建可能变慢。

独立维护每 15 分钟执行（每小时第 02、17、32、47 分钟），复用更新锁，先按原规则保留最近一份成功备份，再维护缓存；不读取业务配置、不 fetch、不部署或重启服务。锁忙记录跳过，下次重试。备份新失败/未知/固定现场仍保护。安装与核验：

```bash
sudo bash deploy/install-disk-maintenance-timer.sh
sudo systemctl start metar-disk-maintenance.service
systemctl status metar-disk-maintenance.timer metar-disk-maintenance.service
journalctl -u metar-disk-maintenance.service --since today
```

定时器开机启用、补跑错过的触发；失败显示在 systemd 状态和 journal，不代表已配置站外通知。卸载使用 `systemctl disable --now metar-disk-maintenance.timer`。一次服务执行最长 30 分钟，超时保留失败状态；不删除运行数据。

现有五分钟自动更新 cron 保留，更新内继续执行同一缓存助手。首次安装或直接手动 `docker build` 不经过更新锁和门禁；在用缓存无法强制回收，单次构建峰值仍须考虑。只读空间检查：`python3 deploy/build-cache.py --check-only "$PWD"`。手动维护：`bash deploy/maintain-disk.sh`。

### 2026-11-17 签到奖池升级

完整更新在迁移成功后、API 启动前运行 `meta-pulse-tool apply-checkin-reward-policy`。该命令须在 pulse-api 容器内运行，读取 API 角色运行时配置和 quota_per_unit，发布唯一政策快照（额度期望2.5闪）。无启用规则时返回空结果并保留管理员初始化流程；已有政策 key 时直接恢复回执，不重置后续人工规则。失败时更新脚本停止；处理后重新运行同一升级即可。配套升级 Forum 和社区静态资源后验证周一/周五三券、其他日仅经验及三券部分到账恢复。

### 每日签到闪交付（2026-11-18）

完整升级Forum、Pulse API/Worker和静态资源。Forum首次初始化自动建metar_checkin_flash（随机分闪、原签到事件、唯一日期、API绑定、Grant和交付状态）；随Answer库备份。发布后自动扫描2026-11-18起已绑定的真实签到缺失记录，保存随机金额后提交Pulse。先升级API再启动Forum可避免首次404，但404不会丢队列或重抽金额。Pulse沿用ActionsEnabled且非shadow才接受新的签到闪；已创建奖励由原Worker结算。需要quota_per_unit能被100整除，拒绝舍入；当前500000符合。429受限保留blocked，按原Grant审核及reward-retry处理，勿删除队列或换编号。部署验收需分别核对已保存cents、Pulse Grant、Outbox completed和接收端到账；页面显示pending不代表到账。

抽奖必得闪升级复用上述发布命令：先保留旧签到政策标识，再发布 `draw-bonus-v1-20261118` 快照（仅一次）。新快照继承此前有效奖项、预算与默认券期限；已领券的实际截止时间不变。必须先执行 `00022`，并配套更新论坛和前端，以展示额外 EXP 回执。


签到预算升级复用现有部署命令，仅首次发布 `draw-bonus-v1-signin-budget-20261118`，额度子池期望 2.42 闪、额外 EXP 10%。已发券、已入队回执和后续管理员另存的规则不被重写。论坛及静态前端需同步升级以停止新增互动赠券并展示推荐奖、伯乐勋章与六档光效。

## 站点构建补丁

站点扩展使用各自独立的本地镜像名和 `pull_policy: never`。安装、更新和启动时检查当前项目的扩展与挂载；更新在替换静态文件、停服和迁移之前核验构建输入、候选镜像摘要与提交，切换后复核。使用已有镜像也必须通过校验。已定制论坛不能跳过论坛构建单独升级。内置农场支持还会随通用镜像一起校验。

若校验未通过，保留现有容器和数据卷，恢复配套的覆盖、文件和镜像后再重试。不要先移除容器或改项目名：原容器是发现遗漏的依据。计划迁移资源或退役扩展需要单独安排，不属于常规更新。首次由旧版更新脚本拉取本版时，完整更新检查从下一次调用新版脚本开始。

普通安装和公共 CI 不需要附加输入。需要站点定制时，通过原有本机 Compose 覆盖文件为相应服务配置只读 BuildKit secret（构建目标名 `site_patch`）和构建参数 `SITE_PATCH_SHA256`（文件的小写 SHA-256）。文件保存在构建上下文和 Git 之外。补丁与摘要必须来自可信发布者，不包含任何凭据。只在可信的本机构建，不向外导出缓存和镜像。

输入为 LF 文本：开头每行 `Verify: <标记>`，至少一项，仅用字母、数字、点、连字符或下划线；空行后是相对各自构建目录的 Git 统一差异。构建对照摘要并完整应用差异，编译后检查程序包含全部标记。摘要也是缓存键，更换输入必须同步变更摘要。常规更新复用本机覆盖；如果源码冲突或校验失败，先复核、重新构建，再继续部署，不要改用普通镜像或跳过构建。镜像标签 `org.metar.site-patch.sha256` 可用于本地核对。

## 可选 METAR Connect

参见 [Connect 使用与验收](../docs/CONNECT.md)。首次启用或显式停用须经站点授权，在完整更新中检查对应进程及网关是否符合预期。同提交无变更检查不重载设置。既有论坛和 Pulse 备份不包括 Connect 私有卷，另行加密备份市场并演练恢复。旧版客户端、本机知识库和登录不能因可选上游离线而停用。

独立[管理模式](../docs/CONNECT.md#论坛管理员专用管理模式)由 `CONNECT_ADMIN_ENABLED` 显式控制，默认关闭。依赖同版网关和 Answer 角色投影、独立身份桥与私有卷，不向普通会员授予任何管理权限。升级或撤回时应单独核对工具开关、未决申请、管理授权失效和公开目录；停用管理入口不等于重新启用此前暂停的工具。
