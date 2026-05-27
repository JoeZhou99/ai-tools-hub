import {
  Callout,
  Card,
  CardBody,
  CardHeader,
  Code,
  Divider,
  Grid,
  H1,
  H2,
  H3,
  Pill,
  Row,
  Stack,
  Stat,
  Table,
  Text,
  useHostTheme,
} from "cursor/canvas";

export default function McpSkillsPlatformArchitecture() {
  const theme = useHostTheme();

  return (
    <Stack gap={24}>
      {/* ---------------- Header ---------------- */}
      <Stack gap={8}>
        <H1>企业内部 MCP & Skills 管理分发平台 — 架构设计</H1>
        <Row gap={8} wrap>
          <Pill tone="info">规模 50–500 人</Pill>
          <Pill tone="info">自建路径</Pill>
          <Pill tone="neutral">K8s / SSO / Git 复用</Pill>
          <Pill tone="neutral">Cursor / Codex / Claude Code / Copilot</Pill>
        </Row>
        <Text tone="secondary">
          基于 MCP Registry v0.1 spec 与 agentskills.io
          开放标准，避免重造轮子。下文给出系统视图、数据模型、API、CLI、IDE
          适配、部署拓扑与分阶段路线。
        </Text>
      </Stack>

      <Grid columns={4} gap={12}>
        <Stat value="6" label="自研服务" />
        <Stat value="4" label="目标 IDE" />
        <Stat value="2" label="制品类型 (MCP/Skill)" />
        <Stat value="~10 周" label="到 GA" tone="info" />
      </Grid>

      <Divider />

      {/* ---------------- 1. 系统架构图 ---------------- */}
      <Stack gap={12}>
        <H2>1. 系统架构</H2>
        <Text tone="secondary">
          四层划分：客户端 / 网关 / 业务服务 / 制品与基础设施。除 MCP Registry
          复用官方开源实现外，其余服务均自研。
        </Text>
        <ArchitectureDiagram theme={theme} />
        <Callout tone="info" title="设计原则">
          Registry 只存元数据；真实代码走 npm / OCI / tarball；客户端配置由 CLI
          做非破坏性合并；所有调用走企业 SSO。
        </Callout>
      </Stack>

      <Divider />

      {/* ---------------- 2. 服务清单 ---------------- */}
      <Stack gap={12}>
        <H2>2. 服务清单与技术栈</H2>
        <Table
          headers={["服务", "职责", "推荐技术", "存储", "复用现成项目"]}
          rows={[
            [
              <Code>portal-web</Code>,
              "门户前端：搜索 / 浏览 / 发布 / 审批 / 团队管理",
              "Next.js 15 + TS",
              "—",
              "自研",
            ],
            [
              <Code>portal-api</Code>,
              "聚合 BFF：聚合 MCP/Skills 元数据 + 用户 / 团队 / 审批 / 审计",
              "Go (Echo) 或 Python (FastAPI)",
              "Postgres",
              "自研",
            ],
            [
              <Code>mcp-registry</Code>,
              "实现 MCP Registry v0.1，IDE 直接消费",
              "Go",
              "Postgres",
              <Text>
                fork <Code>modelcontextprotocol/registry</Code>
              </Text>,
            ],
            [
              <Code>skills-registry</Code>,
              "兼容 agentskills.io 元数据接口；存 SKILL.md 元数据",
              "Go / FastAPI",
              "Postgres + S3",
              "自研（薄层）",
            ],
            [
              <Code>publish-pipeline</Code>,
              "异步发布流水线：扫描 / 签名 / SBOM / 灰度",
              "Argo Workflows / Tekton",
              "对象存储",
              "复用 K8s + Argo",
            ],
            [
              <Code>kai (CLI)</Code>,
              "客户端：登录 / 搜索 / 安装 / 同步 / 发布 / 诊断",
              "Go（单文件，跨平台）",
              "本地 keychain",
              "自研",
            ],
          ]}
          columnAlign={["left", "left", "left", "left", "left"]}
        />
      </Stack>

      <Divider />

      {/* ---------------- 3. 数据模型 ---------------- */}
      <Stack gap={12}>
        <H2>3. 核心数据模型</H2>
        <Text tone="secondary">
          MCP 与 Skill 共享一套元模型；用 <Code>kind</Code> 字段区分。命名空间 =
          团队，强制走团队前缀避免命名冲突。
        </Text>

        <Grid columns={2} gap={16}>
          <Card>
            <CardHeader trailing={<Pill size="sm">core</Pill>}>package</CardHeader>
            <CardBody style={{ padding: 0 }}>
              <Table
                framed={false}
                headers={["字段", "类型", "说明"]}
                rows={[
                  ["id", "uuid", "PK"],
                  ["kind", "enum", "mcp | skill"],
                  ["namespace", "string", "团队 slug，例 team-pay"],
                  ["name", "string", "包名"],
                  ["visibility", "enum", "public / team / private"],
                  ["owner_team_id", "uuid", "FK -> team"],
                  ["latest_version", "semver", ""],
                  ["tags", "string[]", "搜索 / 分类"],
                  ["created_at", "ts", ""],
                ]}
              />
            </CardBody>
          </Card>

          <Card>
            <CardHeader trailing={<Pill size="sm">core</Pill>}>version</CardHeader>
            <CardBody style={{ padding: 0 }}>
              <Table
                framed={false}
                headers={["字段", "类型", "说明"]}
                rows={[
                  ["id", "uuid", "PK"],
                  ["package_id", "uuid", "FK"],
                  ["version", "semver", ""],
                  ["manifest", "jsonb", "v0.1 spec 元数据"],
                  ["artifact", "jsonb", "{type, ref}：npm/oci/tarball"],
                  ["signature", "string", "cosign / sigstore"],
                  ["sbom_url", "string", ""],
                  ["scan_result", "jsonb", "扫描摘要"],
                  ["status", "enum", "draft/staged/published/yanked"],
                ]}
              />
            </CardBody>
          </Card>

          <Card>
            <CardHeader>team / membership</CardHeader>
            <CardBody style={{ padding: 0 }}>
              <Table
                framed={false}
                headers={["字段", "类型", "说明"]}
                rows={[
                  ["team.slug", "string", "命名空间"],
                  ["team.idp_group", "string", "对接 SSO 组"],
                  ["membership.role", "enum", "viewer/dev/maintainer/admin"],
                  ["membership.user_id", "string", "OIDC sub"],
                ]}
              />
            </CardBody>
          </Card>

          <Card>
            <CardHeader>approval / audit</CardHeader>
            <CardBody style={{ padding: 0 }}>
              <Table
                framed={false}
                headers={["字段", "类型", "说明"]}
                rows={[
                  ["approval.version_id", "uuid", "FK"],
                  ["approval.reviewer_id", "string", ""],
                  ["approval.status", "enum", "pending/approved/rejected"],
                  ["audit.actor", "string", ""],
                  ["audit.action", "string", "install/publish/yank/..."],
                  ["audit.target", "string", "package@version"],
                  ["audit.ts", "ts", "落 Loki/ES"],
                ]}
              />
            </CardBody>
          </Card>
        </Grid>
      </Stack>

      <Divider />

      {/* ---------------- 4. API ---------------- */}
      <Stack gap={12}>
        <H2>4. API 设计</H2>

        <H3>4.1 MCP Registry（v0.1 兼容，IDE 直读）</H3>
        <Table
          headers={["方法", "路径", "用途"]}
          rows={[
            ["GET", "/v0.1/servers", "列表 / 分页 / 过滤"],
            ["GET", "/v0.1/servers/{id}", "查看详情"],
            ["GET", "/v0.1/servers/{id}/versions", "历史版本"],
            ["POST", "/v0.1/servers", "提交（内部 token）"],
            ["GET", "/.well-known/mcp-registry", "能力声明"],
          ]}
          columnAlign={["left", "left", "left"]}
        />
        <Callout tone="warning" title="必须的 CORS">
          所有路径返回 <Code>Access-Control-Allow-Origin: *</Code>，否则 VS Code / Copilot
          等浏览器内渲染会拉不到。
        </Callout>

        <H3>4.2 Portal API（自有，CLI / 门户调用）</H3>
        <Table
          headers={["方法", "路径", "用途"]}
          rows={[
            ["POST", "/api/v1/auth/oidc", "SSO 登录回调，签发 JWT"],
            ["GET", "/api/v1/packages", "聚合搜索（kind=mcp|skill）"],
            ["GET", "/api/v1/packages/{ns}/{name}", "详情"],
            ["GET", "/api/v1/packages/{ns}/{name}/versions/{ver}", "版本"],
            ["POST", "/api/v1/packages/{ns}/{name}/versions", "发布草稿（multipart）"],
            ["POST", "/api/v1/approvals/{id}/decide", "审批通过 / 拒绝"],
            ["GET", "/api/v1/me/subscriptions", "用户订阅列表（用于 sync）"],
            ["PUT", "/api/v1/me/subscriptions", "订阅 / 取消订阅"],
            ["POST", "/api/v1/install-tokens", "短期下载 token（CLI 拉私有制品）"],
          ]}
          columnAlign={["left", "left", "left"]}
        />

        <H3>4.3 Skills Registry</H3>
        <Table
          headers={["方法", "路径", "用途"]}
          rows={[
            ["GET", "/skills/v1/skills", "列表（兼容 agentskills.io 字段）"],
            ["GET", "/skills/v1/skills/{ns}/{name}", "元数据 + 最新版"],
            ["GET", "/skills/v1/skills/{ns}/{name}/{ver}/manifest", "SKILL.md frontmatter"],
            [
              "GET",
              "/skills/v1/skills/{ns}/{name}/{ver}/archive",
              "目录 tarball（302 -> S3 签名 URL）",
            ],
          ]}
          columnAlign={["left", "left", "left"]}
        />
      </Stack>

      <Divider />

      {/* ---------------- 5. CLI ---------------- */}
      <Stack gap={12}>
        <H2>5. CLI（最关键的体验层）</H2>
        <Text tone="secondary">
          单文件 Go 二进制，命令前缀 <Code>kai</Code>。所有 IDE 写入都是
          <Text weight="semibold" as="span">
            {" "}
            非破坏性合并{" "}
          </Text>
          ，企业管理项打 <Code>"managed_by": "kai"</Code> 标记。
        </Text>

        <Grid columns={2} gap={16}>
          <Card>
            <CardHeader>常用命令</CardHeader>
            <CardBody style={{ padding: 0 }}>
              <Table
                framed={false}
                headers={["命令", "说明"]}
                rows={[
                  [<Code>kai login</Code>, "OIDC 登录，token 入 OS keychain"],
                  [<Code>kai search payment</Code>, "聚合搜索 MCP + Skill"],
                  [<Code>kai install mcp/team-pay/db --ide cursor</Code>, "装到指定 IDE"],
                  [<Code>kai install skill/team-fe/code-review --scope project</Code>, "项目级"],
                  [<Code>kai sync</Code>, "同步所有订阅项到所有已检测 IDE"],
                  [<Code>kai publish ./my-mcp</Code>, "发布（触发审批 / 扫描）"],
                  [<Code>kai doctor</Code>, "诊断 IDE 配置一致性"],
                  [<Code>kai logout / whoami</Code>, "会话管理"],
                ]}
              />
            </CardBody>
          </Card>

          <Card>
            <CardHeader>关键设计点</CardHeader>
            <CardBody>
              <Stack gap={8}>
                <Text>
                  •{" "}
                  <Text weight="semibold" as="span">
                    Adapter 接口：
                  </Text>
                  CursorAdapter / CodexAdapter / ClaudeCodeAdapter / CopilotAdapter，新增 IDE
                  只新增实现。
                </Text>
                <Text>
                  •{" "}
                  <Text weight="semibold" as="span">
                    配置合并：
                  </Text>
                  Cursor 读 <Code>~/.cursor/mcp.json</Code> JSON 合并；Codex 用 toml 库合并{" "}
                  <Code>[mcp_servers.*]</Code>，保留用户私有项。
                </Text>
                <Text>
                  •{" "}
                  <Text weight="semibold" as="span">
                    Skill 落地：
                  </Text>
                  解压到 <Code>~/.cursor/skills-cursor/&lt;ns&gt;/&lt;name&gt;/</Code> 与{" "}
                  <Code>~/.codex/skills/&lt;ns&gt;/&lt;name&gt;/</Code>，写软链而非复制以省空间。
                </Text>
                <Text>
                  •{" "}
                  <Text weight="semibold" as="span">
                    Secret 隔离：
                  </Text>
                  Registry 只声明 env schema，真值用 <Code>kai secret set</Code> 走 OS keychain
                  注入。
                </Text>
                <Text>
                  •{" "}
                  <Text weight="semibold" as="span">
                    自动更新：
                  </Text>
                  CLI 自身用 <Code>--check-update</Code> 静默自更新；后台 daemon 可选。
                </Text>
              </Stack>
            </CardBody>
          </Card>
        </Grid>
      </Stack>

      <Divider />

      {/* ---------------- 6. IDE Adapter Matrix ---------------- */}
      <Stack gap={12}>
        <H2>6. IDE 适配矩阵</H2>
        <Table
          headers={["IDE", "MCP 配置文件", "MCP Registry 直读", "Skills 路径", "适配策略"]}
          rows={[
            [
              "Cursor",
              <Code>~/.cursor/mcp.json</Code>,
              "部分支持（v0.49+）",
              <Code>~/.cursor/skills-cursor/</Code>,
              "CLI 写 mcp.json + 拉 skill 目录",
            ],
            [
              "Codex CLI",
              <Code>~/.codex/config.toml</Code>,
              "暂不支持，stdio only",
              <Code>~/.codex/skills/</Code>,
              "CLI 写 toml + 拉 skill 目录",
            ],
            [
              "Claude Code",
              <Code>~/.claude/settings.json</Code>,
              "部分支持",
              <Code>~/.claude/skills/</Code>,
              "原生 plugin 注册 + skill 目录",
            ],
            [
              "Copilot (VS Code)",
              "VS Code settings",
              "原生（Org policy）",
              "—（无 skill）",
              "下发组织 registry URL；skill 不适用",
            ],
          ]}
          rowTone={[undefined, "warning", undefined, "info"]}
        />
        <Callout tone="neutral" title="适配优先级">
          一期：Cursor + Codex（覆盖 80% 内部用户）。二期：Claude Code。三期：Copilot 通过 Org
          Policy 直接消费 mcp-registry，无需 CLI 介入。
        </Callout>
      </Stack>

      <Divider />

      {/* ---------------- 7. Publish Pipeline ---------------- */}
      <Stack gap={12}>
        <H2>7. 发布流水线</H2>
        <PublishPipelineDiagram theme={theme} />
        <Grid columns={2} gap={16}>
          <Card>
            <CardHeader>静态扫描</CardHeader>
            <CardBody>
              <Stack gap={6}>
                <Text>
                  • <Code>npm audit</Code> / <Code>pip-audit</Code> — 依赖 CVE
                </Text>
                <Text>
                  • <Code>Trivy</Code> — 容器镜像 + SBOM
                </Text>
                <Text>
                  • <Code>Semgrep</Code> — 代码模式（敏感 API、硬编码 secret）
                </Text>
                <Text>
                  •{" "}
                  <Text weight="semibold" as="span">
                    MCP 工具静态分析
                  </Text>
                  ：解析声明的 tools，对网络出口 / 文件系统访问 / shell 执行类工具打高风险标
                </Text>
              </Stack>
            </CardBody>
          </Card>
          <Card>
            <CardHeader>分级审批</CardHeader>
            <CardBody>
              <Stack gap={6}>
                <Text>
                  •{" "}
                  <Pill tone="success" size="sm">
                    low
                  </Pill>{" "}
                  内部团队、无网络出口 → 自动放行
                </Text>
                <Text>
                  •{" "}
                  <Pill tone="warning" size="sm">
                    medium
                  </Pill>{" "}
                  跨团队、有 LLM 提示注入面 → maintainer 单签
                </Text>
                <Text>
                  •{" "}
                  <Pill tone="danger" size="sm">
                    high
                  </Pill>{" "}
                  三方 / 出口公网 / shell exec → 平台 + 安全双签
                </Text>
                <Text tone="secondary" size="small">
                  区分等级避免审批成为瓶颈。
                </Text>
              </Stack>
            </CardBody>
          </Card>
        </Grid>
      </Stack>

      <Divider />

      {/* ---------------- 8. Deployment ---------------- */}
      <Stack gap={12}>
        <H2>8. 部署拓扑（K8s 复用）</H2>
        <DeploymentDiagram theme={theme} />
        <Table
          headers={["命名空间 / 组件", "副本", "资源建议", "持久化"]}
          rows={[
            ["ai-platform/portal-web", "2", "0.5 CPU / 512Mi", "—"],
            ["ai-platform/portal-api", "3", "1 CPU / 1Gi", "—"],
            ["ai-platform/mcp-registry", "2", "0.5 CPU / 512Mi", "—"],
            ["ai-platform/skills-registry", "2", "0.5 CPU / 512Mi", "—"],
            ["ai-data/postgres (HA)", "1 主 + 2 从", "2 CPU / 4Gi", "100Gi SSD × 3"],
            ["ai-data/minio", "4", "1 CPU / 2Gi", "500Gi × 4 (EC)"],
            ["ai-data/verdaccio", "2", "0.5 CPU / 1Gi", "100Gi（缓存）"],
            ["ai-data/harbor", "—", "2 CPU / 4Gi", "200Gi"],
            ["ai-platform/argo-workflows", "1 controller", "0.5 CPU / 512Mi", "—"],
          ]}
          columnAlign={["left", "right", "left", "left"]}
        />
        <Callout tone="info" title="网络出口">
          MCP Server 运行在用户本地（stdio）或企业内
          K8s（streamable-http）。如需访问外网，统一走出口网关 + 可观测，避免每个 server 自己直连。
        </Callout>
      </Stack>

      <Divider />

      {/* ---------------- 9. Security Checklist ---------------- */}
      <Stack gap={12}>
        <H2>9. 安全治理清单</H2>
        <Grid columns={2} gap={12}>
          <Card>
            <CardHeader>身份与权限</CardHeader>
            <CardBody>
              <Stack gap={6}>
                <Text>• OIDC 接入企业 IdP；无本地账号</Text>
                <Text>• 团队 = SSO 组映射；自动同步</Text>
                <Text>• 短期 install-token（15min），不下发长 token</Text>
                <Text>• Registry 只读匿名（仅 metadata），下载需 token</Text>
              </Stack>
            </CardBody>
          </Card>
          <Card>
            <CardHeader>制品完整性</CardHeader>
            <CardBody>
              <Stack gap={6}>
                <Text>• 全部制品 cosign 签名</Text>
                <Text>• CLI 安装时强制校验签名链</Text>
                <Text>• 生成 SBOM 并落档</Text>
                <Text>• 支持 yank（不删除，仅标记）</Text>
              </Stack>
            </CardBody>
          </Card>
          <Card>
            <CardHeader>运行时安全</CardHeader>
            <CardBody>
              <Stack gap={6}>
                <Text>• 禁止 stdio MCP 监听 0.0.0.0</Text>
                <Text>• Streamable-http 强制 mTLS</Text>
                <Text>• Skill 内脚本默认无网络（沙箱），按需声明</Text>
                <Text>• 提示词注入扫描（关键词 + LLM 评估）</Text>
              </Stack>
            </CardBody>
          </Card>
          <Card>
            <CardHeader>审计与合规</CardHeader>
            <CardBody>
              <Stack gap={6}>
                <Text>• 全量 install / publish / yank 落审计</Text>
                <Text>• 异常使用告警（高频拉取、大版本回退）</Text>
                <Text>• Skill 使用回流（哪些团队装了 / 调用频次）</Text>
                <Text>• 月度安全 review 报告</Text>
              </Stack>
            </CardBody>
          </Card>
        </Grid>
      </Stack>

      <Divider />

      {/* ---------------- 10. Roadmap ---------------- */}
      <Stack gap={12}>
        <H2>10. 分阶段路线图</H2>
        <Table
          headers={["阶段", "周期", "范围", "可衡量产出"]}
          rows={[
            [
              <Pill tone="info" size="sm">
                M1 MVP
              </Pill>,
              "2-3 周",
              "Git monorepo + 元数据 JSON + CLI 装 MCP/Skill 到 Cursor & Codex",
              "10 个内部 MCP / 5 个 Skill 跑通，2-3 个种子团队试用",
            ],
            [
              <Pill tone="info" size="sm">
                M2 Beta
              </Pill>,
              "+1.5 月",
              "部署 mcp-registry / skills-registry / portal-web / portal-api，SSO，Verdaccio + Harbor",
              "支持发布、搜索、订阅、sync；活跃用户 50+",
            ],
            [
              <Pill tone="success" size="sm">
                M3 GA
              </Pill>,
              "+1.5 月",
              "审批流、cosign 签名、Trivy / Semgrep 扫描、审计、Claude Code 适配",
              "审批 SLA 1 工作日；零 P1 安全事件；活跃用户 200+",
            ],
            [
              <Pill tone="neutral" size="sm">
                M4+ 进阶
              </Pill>,
              "持续",
              "推荐系统、使用回流、Copilot Org Policy 接入、效果 A/B、与 CI/CD 联动",
              "Skill 命中率 > 60%，内部贡献 PR 月均 20+",
            ],
          ]}
          columnAlign={["left", "left", "left", "left"]}
        />
      </Stack>

      <Divider />

      {/* ---------------- 11. Risks ---------------- */}
      <Stack gap={12}>
        <H2>11. 主要风险与对策</H2>
        <Table
          headers={["风险", "影响", "对策"]}
          rows={[
            [
              "MCP v0.1 spec 仍在演进（v0 unstable）",
              "客户端兼容性破坏",
              "锁定 v0.1，订阅 spec changelog；CLI 做版本协商",
            ],
            [
              "Skill 内容直接进 prompt，恶意更新风险高",
              "全公司 agent 行为被改",
              "强制 semver + 灰度发布 + diff review",
            ],
            ["审批成为瓶颈", "开发者绕过平台", "三级风险分级；低风险自助；安全后检"],
            [
              "多 IDE 配置文件冲突",
              "用户私有配置被覆盖",
              "managed_by 标记 + 非破坏性合并 + kai doctor 诊断",
            ],
            [
              "私有 npm/OCI 离线 / 慢",
              "安装失败",
              "Verdaccio 上游缓存 + 多副本；CLI 重试 + 镜像源",
            ],
          ]}
          rowTone={["warning", "danger", "warning", "warning", "info"]}
        />
      </Stack>

      <Divider />

      <Text tone="tertiary" size="small">
        架构版本 v0.1 · 待评审项：审批流的 reviewer 池策略、Copilot Org Policy 与 Codex
        之间的元数据一致性方案。
      </Text>
    </Stack>
  );
}

/* ============================================================
 * SVG 架构图
 * ============================================================ */

function ArchitectureDiagram({
  theme,
}: {
  theme: ReturnType<typeof useHostTheme>;
}) {
  const stroke = theme.stroke.tertiary;
  const strokeStrong = theme.stroke.secondary;
  const fill = theme.fill.tertiary;
  const fillAccent = theme.fill.secondary;
  const text = theme.text.primary;
  const textSecondary = theme.text.secondary;
  const accent = theme.accent.primary;

  const Box = ({
    x,
    y,
    w,
    h,
    title,
    sub,
    tone = "default",
  }: {
    x: number;
    y: number;
    w: number;
    h: number;
    title: string;
    sub?: string;
    tone?: "default" | "accent";
  }) => (
    <g>
      <rect
        x={x}
        y={y}
        width={w}
        height={h}
        rx={6}
        fill={tone === "accent" ? fillAccent : fill}
        stroke={tone === "accent" ? accent : stroke}
        strokeWidth={1}
      />
      <text
        x={x + w / 2}
        y={y + (sub ? h / 2 - 4 : h / 2 + 4)}
        textAnchor="middle"
        fill={text}
        fontSize={12}
        fontWeight={600}
      >
        {title}
      </text>
      {sub ? (
        <text
          x={x + w / 2}
          y={y + h / 2 + 12}
          textAnchor="middle"
          fill={textSecondary}
          fontSize={10}
        >
          {sub}
        </text>
      ) : null}
    </g>
  );

  const Arrow = ({
    x1,
    y1,
    x2,
    y2,
  }: {
    x1: number;
    y1: number;
    x2: number;
    y2: number;
  }) => (
    <line
      x1={x1}
      y1={y1}
      x2={x2}
      y2={y2}
      stroke={strokeStrong}
      strokeWidth={1}
      markerEnd="url(#arrow)"
    />
  );

  const LaneLabel = ({ y, label }: { y: number; label: string }) => (
    <text x={12} y={y} fill={textSecondary} fontSize={10} fontWeight={600}>
      {label}
    </text>
  );

  return (
    <svg
      viewBox="0 0 920 460"
      width="100%"
      style={{
        border: `1px solid ${stroke}`,
        borderRadius: 8,
        background: theme.bg.editor,
      }}
    >
      <defs>
        <marker
          id="arrow"
          viewBox="0 0 10 10"
          refX="9"
          refY="5"
          markerWidth="6"
          markerHeight="6"
          orient="auto"
        >
          <path d="M0,0 L10,5 L0,10 z" fill={strokeStrong} />
        </marker>
      </defs>

      {/* lane separators */}
      <line x1={0} y1={70} x2={920} y2={70} stroke={stroke} strokeDasharray="4 4" />
      <line x1={0} y1={170} x2={920} y2={170} stroke={stroke} strokeDasharray="4 4" />
      <line x1={0} y1={330} x2={920} y2={330} stroke={stroke} strokeDasharray="4 4" />

      <LaneLabel y={20} label="客户端 (开发者机器)" />
      <LaneLabel y={90} label="网关 / 门户" />
      <LaneLabel y={190} label="业务服务" />
      <LaneLabel y={350} label="制品 + 基础设施" />

      {/* Clients */}
      <Box x={120} y={28} w={120} h={36} title="Cursor" sub="mcp.json + skills/" />
      <Box x={260} y={28} w={120} h={36} title="Codex CLI" sub="config.toml" />
      <Box x={400} y={28} w={140} h={36} title="Claude Code" sub="settings.json" />
      <Box x={560} y={28} w={140} h={36} title="Copilot (VS Code)" sub="Org Policy" />
      <Box x={720} y={28} w={140} h={36} title="kai CLI" sub="同步 / 诊断" tone="accent" />

      {/* Gateway */}
      <Box
        x={340}
        y={100}
        w={240}
        h={48}
        title="API Gateway / Ingress"
        sub="OIDC + mTLS + 限流"
        tone="accent"
      />

      {/* Services */}
      <Box x={60} y={200} w={150} h={56} title="portal-web" sub="Next.js" />
      <Box
        x={230}
        y={200}
        w={150}
        h={56}
        title="portal-api"
        sub="BFF / 审批 / 团队"
        tone="accent"
      />
      <Box x={400} y={200} w={150} h={56} title="mcp-registry" sub="v0.1 spec (官方)" />
      <Box x={570} y={200} w={150} h={56} title="skills-registry" sub="agentskills 兼容" />
      <Box x={740} y={200} w={160} h={56} title="publish-pipeline" sub="Argo / 扫描 / 签名" />

      {/* Storage */}
      <Box x={60} y={360} w={140} h={48} title="Postgres (HA)" sub="metadata" />
      <Box x={220} y={360} w={140} h={48} title="MinIO" sub="skill tarball" />
      <Box x={380} y={360} w={140} h={48} title="Verdaccio" sub="private npm" />
      <Box x={540} y={360} w={140} h={48} title="Harbor" sub="OCI / cosign" />
      <Box x={700} y={360} w={200} h={48} title="Loki + Prometheus" sub="audit / metrics" />

      {/* Arrows: clients -> gateway */}
      <Arrow x1={180} y1={64} x2={420} y2={100} />
      <Arrow x1={320} y1={64} x2={460} y2={100} />
      <Arrow x1={470} y1={64} x2={490} y2={100} />
      <Arrow x1={630} y1={64} x2={520} y2={100} />
      <Arrow x1={790} y1={64} x2={500} y2={100} />

      {/* gateway -> services */}
      <Arrow x1={400} y1={148} x2={300} y2={200} />
      <Arrow x1={460} y1={148} x2={460} y2={200} />
      <Arrow x1={520} y1={148} x2={620} y2={200} />
      <Arrow x1={560} y1={148} x2={780} y2={200} />

      {/* services -> storage */}
      <Arrow x1={300} y1={256} x2={130} y2={360} />
      <Arrow x1={475} y1={256} x2={130} y2={360} />
      <Arrow x1={645} y1={256} x2={290} y2={360} />
      <Arrow x1={820} y1={256} x2={450} y2={360} />
      <Arrow x1={820} y1={256} x2={610} y2={360} />
      <Arrow x1={820} y1={256} x2={800} y2={360} />
    </svg>
  );
}

function PublishPipelineDiagram({
  theme,
}: {
  theme: ReturnType<typeof useHostTheme>;
}) {
  const stroke = theme.stroke.tertiary;
  const strokeStrong = theme.stroke.secondary;
  const fill = theme.fill.tertiary;
  const text = theme.text.primary;
  const textSecondary = theme.text.secondary;
  const accent = theme.accent.primary;

  const Step = ({
    x,
    label,
    sub,
    tone,
  }: {
    x: number;
    label: string;
    sub: string;
    tone?: "accent" | "highlight";
  }) => {
    const color = tone === "accent" || tone === "highlight" ? accent : strokeStrong;
    const strokeWidth = tone === "highlight" ? 2 : 1;
    return (
      <g>
        <rect
          x={x}
          y={20}
          width={120}
          height={56}
          rx={6}
          fill={fill}
          stroke={color}
          strokeWidth={strokeWidth}
        />
        <text x={x + 60} y={44} textAnchor="middle" fill={text} fontSize={12} fontWeight={600}>
          {label}
        </text>
        <text x={x + 60} y={60} textAnchor="middle" fill={textSecondary} fontSize={10}>
          {sub}
        </text>
      </g>
    );
  };

  const Arrow = ({ x1, x2 }: { x1: number; x2: number }) => (
    <line
      x1={x1}
      y1={48}
      x2={x2}
      y2={48}
      stroke={strokeStrong}
      strokeWidth={1}
      markerEnd="url(#arrow2)"
    />
  );

  return (
    <svg
      viewBox="0 0 920 100"
      width="100%"
      style={{
        border: `1px solid ${stroke}`,
        borderRadius: 8,
        background: theme.bg.editor,
      }}
    >
      <defs>
        <marker
          id="arrow2"
          viewBox="0 0 10 10"
          refX="9"
          refY="5"
          markerWidth="6"
          markerHeight="6"
          orient="auto"
        >
          <path d="M0,0 L10,5 L0,10 z" fill={strokeStrong} />
        </marker>
      </defs>
      <Step x={10} label="提交" sub="git push / CLI publish" />
      <Arrow x1={130} x2={150} />
      <Step x={150} label="构建" sub="npm pack / docker build" />
      <Arrow x1={270} x2={290} />
      <Step x={290} label="扫描" sub="Trivy + Semgrep + audit" tone="accent" />
      <Arrow x1={410} x2={430} />
      <Step x={430} label="签名 + SBOM" sub="cosign / syft" tone="accent" />
      <Arrow x1={550} x2={570} />
      <Step x={570} label="审批" sub="分级 reviewer" tone="highlight" />
      <Arrow x1={690} x2={710} />
      <Step x={710} label="发布 + 灰度" sub="staged → published" tone="accent" />
    </svg>
  );
}

function DeploymentDiagram({
  theme,
}: {
  theme: ReturnType<typeof useHostTheme>;
}) {
  const stroke = theme.stroke.tertiary;
  const strokeStrong = theme.stroke.secondary;
  const fillAccent = theme.fill.secondary;
  const text = theme.text.primary;
  const textSecondary = theme.text.secondary;

  const NS = ({
    x,
    y,
    w,
    h,
    label,
  }: {
    x: number;
    y: number;
    w: number;
    h: number;
    label: string;
  }) => (
    <g>
      <rect
        x={x}
        y={y}
        width={w}
        height={h}
        rx={8}
        fill="none"
        stroke={stroke}
        strokeDasharray="4 4"
      />
      <text x={x + 10} y={y + 16} fill={textSecondary} fontSize={10} fontWeight={600}>
        {label}
      </text>
    </g>
  );

  const Pod = ({
    x,
    y,
    label,
    sub,
  }: {
    x: number;
    y: number;
    label: string;
    sub: string;
  }) => (
    <g>
      <rect
        x={x}
        y={y}
        width={130}
        height={40}
        rx={4}
        fill={fillAccent}
        stroke={strokeStrong}
        strokeWidth={1}
      />
      <text x={x + 65} y={y + 18} textAnchor="middle" fill={text} fontSize={11} fontWeight={600}>
        {label}
      </text>
      <text x={x + 65} y={y + 32} textAnchor="middle" fill={textSecondary} fontSize={9}>
        {sub}
      </text>
    </g>
  );

  return (
    <svg
      viewBox="0 0 920 320"
      width="100%"
      style={{
        border: `1px solid ${stroke}`,
        borderRadius: 8,
        background: theme.bg.editor,
      }}
    >
      {/* Cluster outer */}
      <rect x={10} y={10} width={900} height={300} rx={10} fill="none" stroke={strokeStrong} />
      <text x={24} y={30} fill={text} fontSize={12} fontWeight={700}>
        Kubernetes Cluster
      </text>

      {/* ai-platform ns */}
      <NS x={30} y={50} w={520} h={240} label="namespace: ai-platform" />
      <Pod x={50} y={80} label="portal-web" sub="x2" />
      <Pod x={200} y={80} label="portal-api" sub="x3" />
      <Pod x={350} y={80} label="mcp-registry" sub="x2" />
      <Pod x={50} y={140} label="skills-registry" sub="x2" />
      <Pod x={200} y={140} label="argo-workflows" sub="x1" />
      <Pod x={350} y={140} label="ingress-nginx" sub="x2" />
      <Pod x={50} y={200} label="oauth2-proxy" sub="OIDC" />
      <Pod x={200} y={200} label="cert-manager" sub="mTLS" />

      {/* ai-data ns */}
      <NS x={570} y={50} w={320} h={240} label="namespace: ai-data" />
      <Pod x={590} y={80} label="postgres-ha" sub="primary + 2 replica" />
      <Pod x={740} y={80} label="minio" sub="x4 (EC)" />
      <Pod x={590} y={140} label="verdaccio" sub="x2" />
      <Pod x={740} y={140} label="harbor" sub="OCI" />
      <Pod x={590} y={200} label="loki" sub="audit logs" />
      <Pod x={740} y={200} label="prometheus" sub="metrics" />
    </svg>
  );
}
