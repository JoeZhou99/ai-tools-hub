# 上线部署 SOP（运维版）

适用范围：ai-tools-hub 全部四个服务（`portal-api` / `portal-web` /
`mcp-registry` / `skills-registry`）通过 GitLab CI 部署到内部 K8s 集群的
日常上线、回滚、配置变更操作。

> **关键事实（先确认）**：当前 `.gitlab-ci.yml` 只有 `dev / test / uat`
> 三套 job，**没有 `prod` job**。`deploy/prod/` 这套 K8s 清单的目录名虽
> 然叫 "prod"，但实际 CI 上的 `uat` job 就是部署到这套清单所在的命名空
> 间。本 SOP 按现状（**uat = 对外生产**）撰写。如要拆出真正的 prod 环境
> （独立分支保护 + 双人审批），见 §8 待补项。

---

## 0. 角色与边界

| 角色 | 职责 |
|---|---|
| **研发** | 提交代码、打 `release/x.y.z` 分支、写 release note、值守发布窗口 |
| **运维** | 触发 CI manual job、观察 rollout、决定回滚、跑数据库变更（如有） |
| **CODEOWNER** | 在 MR 上 approve；release 分支保护规则的 maintainer |

**红线**：运维 **不直接 `kubectl set image`**——所有镜像变更走 CI。手动
`kubectl` 只用于：① rollout 状态查询，② 回滚（`rollout undo`），③ 应用
清单变更（env / probe / 副本数 / ingress）。

---

## 1. 环境 ↔ 分支 ↔ 触发方式

| 环境 | namespace | 触发分支 | 触发方式 | 用途 |
|---|---|---|---|---|
| dev | `aihub-dev` (*) | `dev` | push 自动 | 联调 |
| test | `aihub-test` (*) | `master` | push 自动 | 回归测试 |
| **uat / 生产** | `aihub` | `release/x.y.z` 或 `hotfix/x.y.z` | **GitLab UI 手动点 ▶** | 对外服务 |

(*) dev / test 的具体 namespace 名以集群实际配置为准——CI 脚本
`/ksher_data/build_shell/build_front.sh` 用 `$ENV` 区分目标集群/namespace，
运维需向基建确认此映射并补回本表。

一次发布四个服务全跑，CI job 与 K8s Deployment 一一对应：

| CI job 前缀 | K8s Deployment | 容器名 |
|---|---|---|
| `package-portal-api-*` | `aihub-portal-api` | `aihub-portal-api` |
| `package-portal-web-*` | `aihub-portal-web` | `aihub-portal-web` |
| `package-mcp-registry-*` | `aihub-mcp-registry` | `aihub-mcp-registry` |
| `package-skills-registry-*` | `aihub-skills-registry` | `aihub-skills-registry` |

---

## 2. 上线前 Checklist

### 2.1 发布前一个工作日

- [ ] **release 分支已建好**：研发从 `master` 切 `release/x.y.z`，CI 在
  `master` 上跑过 test env 一轮没炸
- [ ] **变更范围确认**：研发提供 release note，至少说明
  - 本次改了哪几个服务
  - 是否动了 DB schema（如有，附 migration SQL + 回滚 SQL）
  - 是否动了 `deploy/prod/01-configmap.yaml` 或 secret
  - 是否动了 `deploy/prod/40-ingress.yaml`
- [ ] **数据库变更**：若有 migration，提前在 test 上跑一遍 `psql` 验证；
  回滚 SQL 必须已备
- [ ] **ConfigMap / Secret 变更**：若清单有动，**发布窗口前**先 apply
  进去（仅 apply 不会触发 pod 重启，安全）：
  ```bash
  kubectl apply -f deploy/prod/01-configmap.yaml
  # secret 走 dry-run 走 diff，绝不 commit 真实值
  kubectl -n aihub create secret generic aihub-secrets \
    --from-literal=KEY=VALUE \
    --dry-run=client -o yaml | kubectl apply -f -
  ```
- [ ] **备份点确认**：当前 `pg_dump` 最新时间 ≤ 24h（备份 CronJob 见
  `deploy/prod/README.md`）

### 2.2 发布当天发布前 10 分钟

记录当前线上状态——回滚要用：

```bash
# 当前镜像 tag
kubectl -n aihub get deploy \
  -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.spec.template.spec.containers[0].image}{"\n"}{end}'

# 当前副本数 / 就绪数
kubectl -n aihub get deploy

# 最近 50 条事件（确认无遗留报警）
kubectl -n aihub get events --sort-by=.lastTimestamp | tail -50
```

**把以上三段输出贴到发布工单里**——这是回滚时的锚点。

---

## 3. 标准发布流程（uat / 生产）

### 3.1 触发 CI

1. GitLab → 项目 → **CI/CD → Pipelines**
2. 找到 `release/x.y.z` 分支最新一条 pipeline（应为 `Manual` 状态）
3. 依次点四个 `package-*-uat` job 旁的 **▶**：
   1. `package-portal-api-uat`
   2. `package-mcp-registry-uat`
   3. `package-skills-registry-uat`
   4. `package-portal-web-uat`（**最后点**——前三个后端先就绪，再放前端流量）

每个 job 内部做的事（理解即可，不需要手工执行）：
- 把 `Dockerfile.<service>` 拷成 `./Dockerfile`
- 调 `/ksher_data/build_shell/build_front.sh` 打包推镜像
- 脚本内 `kubectl set image deployment/$SERVICE_NAME $SERVICE_NAME=<新镜像>` 触发滚动更新

### 3.2 观察 rollout

每点一个 job，**立刻**在另一个终端跑：

```bash
kubectl -n aihub rollout status deploy/aihub-portal-api --timeout=5m
# 其余三个服务同理替换名字
```

`deploy/prod/*.yaml` 已配 `maxUnavailable: 0`，理论零停机。出现以下任一
情况**立即回滚**（见 §4）：

- `rollout status` 超过 5 分钟没返回
- 新 pod 反复 `CrashLoopBackOff` / `ImagePullBackOff`
- `kubectl -n aihub get events` 出现 `FailedScheduling` / `OOMKilled`
- 业务监控（外部指标系统）报错率 / P99 显著抖动

### 3.3 发布后验证（golden path）

```bash
# 1. 所有 pod ready
kubectl -n aihub get pods -o wide

# 2. 健康检查
curl -fsS https://kaihub.ksherpay.com/api/healthz
curl -fsS https://kaihub.ksherpay.com/healthz

# 3. 关键接口烟测
curl -fsS 'https://kaihub.ksherpay.com/api/v1/registries/mcp/servers?limit=1'
curl -fsS 'https://kaihub.ksherpay.com/api/v1/registries/skills/skills?limit=1'

# 4. 浏览器手工:登录 → 搜索 → 详情页 → 一次 publish dry-run
```

任一不过：发布工单标 ❌，立刻进 §4 回滚。

### 3.4 关闭发布窗口

- 工单贴上：新镜像 tag、rollout 时长、健康检查结果
- 研发在 release 分支打 tag `v<x.y.z>`、merge 回 `master`
- 通知值班群

---

## 4. 回滚

**原则**：**先回滚镜像恢复服务，事后再查根因**——不要在生产现场调试。

### 4.1 单服务回滚（最常见）

```bash
# 查看历史
kubectl -n aihub rollout history deploy/aihub-portal-api

# 回到上一版
kubectl -n aihub rollout undo deploy/aihub-portal-api

# 或指定版本号
kubectl -n aihub rollout undo deploy/aihub-portal-api --to-revision=7

# 盯进度
kubectl -n aihub rollout status deploy/aihub-portal-api
```

### 4.2 全量回滚

四个服务各跑一次 `rollout undo`，**顺序与发布相反**：portal-web 先回滚
（先把前端流量切到旧版），再回滚三个后端。

### 4.3 数据库 schema 回滚

如果本次发布带了 migration：

- **可回滚的 schema 变更**（加列、加索引）：跑研发提供的回滚 SQL
- **不可回滚的**（删列、改类型、收紧约束）：**保留 schema，仅回滚应用镜
  像到能兼容旧 schema 的版本**——这是为什么 release note 必须写清是否动
  了 schema

### 4.4 回滚后必须做

- 工单记录：回滚时间、回滚到的镜像 tag、影响时长、影响面
- 研发当天产出 RCA
- **下次发布前禁止再用同一 release 分支重试**——必须 `release/x.y.z+1`

---

## 5. Hotfix 流程

线上 P0/P1 故障专用。

1. 研发从**当前线上 tag**（不是 `master`）切 `hotfix/x.y.z+1`
2. 改最小 diff，提 MR，CODEOWNER fast-track approve
3. CI 在 `hotfix/*` 上的 uat job 同样是 manual——运维点 ▶ 走 §3.2 / §3.3
4. 修复后 cherry-pick 回 `master`

**注意**：hotfix 允许跳过 test 直接上 uat，但运维必须**全程盯 rollout +
全量健康检查**，不能"点完就走"。

---

## 6. 配置 / 密钥变更（不发新镜像）

只改 ConfigMap / Secret 时：

```bash
# ConfigMap
kubectl apply -f deploy/prod/01-configmap.yaml

# Secret——绝不 commit 真实值
kubectl -n aihub create secret generic aihub-secrets \
  --from-literal=KEY=VALUE \
  --dry-run=client -o yaml | kubectl apply -f -

# 触发 pod 重启读新配置（应用不监听 ConfigMap 变更）
kubectl -n aihub rollout restart deploy/aihub-portal-api
```

### 6.1 重新 apply 清单的坑

`deploy/prod/README.md` 已记录的坑：**重新 apply Deployment 清单会把
`image:` 字段重置成 `:latest` 占位符**，因为清单里写的是 `:latest`，CI
靠 `kubectl set image` 在运行时覆盖。

改 env / probe / 副本数时，二选一：

- **方案 A（推荐）**：`kubectl edit deploy/<name>` 直接改，不动镜像
- **方案 B**：从清单临时删掉 `image:` 那行再 apply，然后立即触发一次 CI
  把镜像 tag 设回来

---

## 7. 常见故障速查

| 现象 | 第一步排查 | 处置 |
|---|---|---|
| pod `ImagePullBackOff` | `kubectl describe pod` 看 image 路径与 registry 权限 | 确认 CI 镜像确实推上去了；检查 imagePullSecrets |
| pod `CrashLoopBackOff` | `kubectl logs --previous` | 大概率 env/secret 缺；对照 `01-configmap.yaml` 与 secret 清单 |
| `5xx` 增多但 pod ready | `kubectl logs` + `kubectl top pod` | 看是否 OOM；DB 连接池打满 |
| postgres pod `Pending` | `kubectl get pvc` | PVC 未 bind；查 StorageClass，见 `deploy/prod/README.md` Troubleshooting |
| Feishu 登录跳回报 `redirect_uri mismatch` | 对比 ConfigMap `FEISHU_REDIRECT_URI` 与 open.feishu.cn 注册值 | 改 ConfigMap，重启 portal-api |
| MinIO 预签名 URL 浏览器 403 | `MINIO_PUBLIC_ENDPOINT` 与 ingress host 是否一致 | 改 ConfigMap，重启 portal-api / skills-registry |
| `cert-manager` 证书未签发 | `kubectl -n aihub describe certificate aihub-tls` | 查 ClusterIssuer `letsencrypt-prod` 是否存在；DNS 是否解析到 ingress LB |

---

## 8. 待补 / 风险项

下面是当前流程的已知缺口，建议下个迭代解决：

1. **CI 没有真正的 prod job**——当前 uat 即生产。建议在 `.gitlab-ci.yml`
   补一组 `package-*-prod` job：仅 `release/*` 分支可触发、受保护变量、
   双人审批
2. **没有自动备份**——`deploy/prod/README.md` 里只有 CronJob 示例，未实
   际部署；正式对外前必须落地
3. **没有 staged rollout / 金丝雀**——`maxSurge / maxUnavailable` 用的是
   默认值，可考虑加 PodDisruptionBudget + 金丝雀策略
4. **dev / test 的 namespace 映射未在仓库内固化**——目前依赖
   `build_front.sh` 内部逻辑，建议运维补一张 ENV → namespace 对照表回
   §1，避免新人踩坑

---

## 附录 A：参考文件

- CI 定义：[.gitlab-ci.yml](../../.gitlab-ci.yml)
- K8s 清单：[deploy/prod/](../../deploy/prod/)
- 首次部署、PVC、备份说明：[deploy/prod/README.md](../../deploy/prod/README.md)
