"use client";

import { useEffect, useState } from "react";
import {
  ConfigAuditLogItem,
  ConfigAuditLogsResponse,
  NotificationChannelItem,
  NotificationChannelsResponse,
  RepositoriesResponse,
  RepositoryItem,
} from "@/types/submissions";
import { clientApiFetch } from "@/lib/api/client";
import { formatDate } from "@/lib/utils";
import { Button } from "../ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "../ui/card";
import { Input } from "../ui/input";
import { Label } from "../ui/label";

function AdminIntegrationsDialog() {
  const [open, setOpen] = useState(false);
  const [tab, setTab] = useState<"repos" | "channels" | "audit">("repos");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  // 仓库状态
  const [repos, setRepos] = useState<RepositoryItem[]>([]);
  const [installUrl, setInstallUrl] = useState("");
  const [syncingRepos, setSyncingRepos] = useState(false);
  const [bindRepoId, setBindRepoId] = useState("");
  const [bindFullName, setBindFullName] = useState("");
  const [bindSecret, setBindSecret] = useState("");

  // 通知渠道状态
  const [channels, setChannels] = useState<NotificationChannelItem[]>([]);
  const [editingChannelId, setEditingChannelId] = useState<string | null>(null);
  const [chName, setChName] = useState("");
  const [chWebhookUrl, setChWebhookUrl] = useState("");
  const [chSecret, setChSecret] = useState("");
  const [chEnabled, setChEnabled] = useState(true);
  const [testingId, setTestingId] = useState<string | null>(null);

  // 审计日志状态
  const [auditLogs, setAuditLogs] = useState<ConfigAuditLogItem[]>([]);

  async function loadAll() {
    setLoading(true);
    setError("");
    try {
      const [repoRes, chRes, auditRes] = await Promise.all([
        clientApiFetch<RepositoriesResponse>("/admin/repositories"),
        clientApiFetch<NotificationChannelsResponse>("/admin/channels"),
        clientApiFetch<ConfigAuditLogsResponse>("/admin/audit-logs"),
      ]);
      setRepos(repoRes.repositories ?? []);
      setInstallUrl(repoRes.install_url || "");
      setChannels(chRes.channels ?? []);
      setAuditLogs(auditRes.audit_logs ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : "加载集成配置失败");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    if (open) {
      void loadAll();
    }
  }, [open]);

  async function handleBindRepo(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setNotice("");
    const idNum = bindRepoId.trim() ? Number(bindRepoId.trim()) : 0;
    if (bindRepoId.trim() && (!Number.isInteger(idNum) || idNum <= 0)) {
      setError("若填写 GitHub Repo ID，必须是大于 0 的整数；也可以留空自动识别");
      return;
    }
    try {
      await clientApiFetch("/admin/repositories", {
        method: "POST",
        body: JSON.stringify({
          github_repo_id: idNum,
          full_name: bindFullName.trim(),
          webhook_secret: bindSecret.trim(),
        }),
      });
      setBindRepoId("");
      setBindFullName("");
      setBindSecret("");
      setNotice("仓库绑定成功，请将专属 Webhook URL 配置到 GitHub。");
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "绑定仓库失败");
    }
  }

  async function handleDeleteRepo(repoId: number) {
    setError("");
    setNotice("");
    try {
      await clientApiFetch(`/admin/repositories/${repoId}`, { method: "DELETE" });
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "解绑仓库失败");
    }
  }

  function startEditChannel(ch: NotificationChannelItem) {
    setEditingChannelId(ch.id);
    setChName(ch.name);
    setChWebhookUrl(ch.webhook_url);
    setChSecret(""); // 绝不回显旧密钥；留空表示保留原密钥
    setChEnabled(ch.is_enabled);
  }

  function resetChannelForm() {
    setEditingChannelId(null);
    setChName("");
    setChWebhookUrl("");
    setChSecret("");
    setChEnabled(true);
  }

  async function handleSaveChannel(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setNotice("");
    try {
      const payload = {
        name: chName.trim(),
        channel_type: "feishu",
        webhook_url: chWebhookUrl.trim(),
        secret: chSecret.trim(),
        is_enabled: chEnabled,
      };
      if (editingChannelId) {
        await clientApiFetch(`/admin/channels/${editingChannelId}`, {
          method: "PUT",
          body: JSON.stringify(payload),
        });
        setNotice("通知渠道已更新");
      } else {
        await clientApiFetch("/admin/channels", {
          method: "POST",
          body: JSON.stringify(payload),
        });
        setNotice("通知渠道已创建");
      }
      resetChannelForm();
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "保存通知渠道失败");
    }
  }

  async function handleTestChannel(id: string) {
    setError("");
    setNotice("");
    setTestingId(id);
    try {
      await clientApiFetch(`/admin/channels/${id}/test`, { method: "POST" });
      setNotice("测试卡片发送成功，请查收飞书群消息！");
    } catch (err) {
      setError(err instanceof Error ? err.message : "发送测试消息失败");
    } finally {
      setTestingId(null);
    }
  }

  async function handleDeleteChannel(id: string) {
    setError("");
    try {
      await clientApiFetch(`/admin/channels/${id}`, { method: "DELETE" });
      if (editingChannelId === id) {
        resetChannelForm();
      }
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "删除通知渠道失败");
    }
  }

  return (
    <>
      <Button
        type="button"
        variant="outline"
        className="h-10 rounded-none border-border px-4 text-sm font-medium shadow-none"
        onClick={() => setOpen(true)}
      >
        仓库与通知集成
      </Button>

      {open && (
        <div className="fixed inset-0 z-50 overflow-y-auto bg-foreground/10 px-4 py-8 backdrop-blur-sm">
          <div className="mx-auto w-full max-w-4xl">
            <Card className="rounded-none border-border shadow-none">
              <CardHeader className="flex flex-row items-center justify-between border-b border-border pb-4">
                <CardTitle className="text-xl font-semibold tracking-tight">
                  仓库绑定 · 动态通知 · 配置审计
                </CardTitle>
                <Button
                  type="button"
                  variant="outline"
                  className="h-9 rounded-none px-3 text-xs shadow-none"
                  onClick={() => setOpen(false)}
                >
                  关闭
                </Button>
              </CardHeader>
              <CardContent className="grid gap-5 pt-5">
                <div className="flex flex-wrap gap-2 border-b border-border pb-3">
                  <Button
                    type="button"
                    variant={tab === "repos" ? "default" : "outline"}
                    className="h-9 rounded-none px-4 text-xs shadow-none"
                    onClick={() => setTab("repos")}
                  >
                    已接入仓库 ({repos.length})
                  </Button>
                  <Button
                    type="button"
                    variant={tab === "channels" ? "default" : "outline"}
                    className="h-9 rounded-none px-4 text-xs shadow-none"
                    onClick={() => setTab("channels")}
                  >
                    通知渠道 ({channels.length})
                  </Button>
                  <Button
                    type="button"
                    variant={tab === "audit" ? "default" : "outline"}
                    className="h-9 rounded-none px-4 text-xs shadow-none"
                    onClick={() => setTab("audit")}
                  >
                    配置审计日志 ({auditLogs.length})
                  </Button>
                </div>

                {error && (
                  <p className="border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700">
                    {error}
                  </p>
                )}
                {notice && (
                  <p className="border border-emerald-200 bg-emerald-50 px-3 py-2 text-sm text-emerald-800">
                    {notice}
                  </p>
                )}
                {loading && (
                  <p className="text-sm text-muted-foreground">正在加载配置...</p>
                )}

                {tab === "repos" && (
                  <div className="grid gap-5">
                    {installUrl ? (
                      <div className="flex flex-col justify-between gap-3 border border-border bg-muted/30 p-4 md:flex-row md:items-center">
                        <div className="grid gap-1">
                          <span className="text-sm font-medium">
                            方式一：通过 GitHub App 一键授权安装（推荐）
                          </span>
                          <span className="text-xs text-muted-foreground">
                            授权后自动同步仓库列表与短期 Token，无需手动复制 Webhook Secret。
                          </span>
                        </div>
                        <div className="flex shrink-0 flex-wrap gap-2">
                          <Button
                            type="button"
                            variant="outline"
                            disabled={syncingRepos}
                            className="h-9 rounded-none px-3 text-xs shadow-none"
                            onClick={async () => {
                              setError("");
                              setNotice("");
                              setSyncingRepos(true);
                              try {
                                const res = await clientApiFetch<{
                                  synced_repositories: number;
                                  installations: number;
                                }>("/admin/repositories/sync", { method: "POST" });
                                setNotice(
                                  `已从 GitHub App 同步 ${res.synced_repositories} 个仓库`,
                                );
                                await loadAll();
                              } catch (err) {
                                setError(
                                  err instanceof Error ? err.message : "同步失败",
                                );
                              } finally {
                                setSyncingRepos(false);
                              }
                            }}
                          >
                            {syncingRepos ? "正在同步 GitHub..." : "同步已安装仓库"}
                          </Button>
                          <a
                            href={installUrl}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex h-9 items-center justify-center bg-foreground px-4 text-xs font-medium text-background"
                          >
                            安装 / 管理 GitHub App
                          </a>
                        </div>
                      </div>
                    ) : (
                      <div className="border border-border bg-muted/20 p-3 text-xs text-muted-foreground">
                        提示：配置后端环境变量 <code>GITHUB_APP_SLUG</code>、<code>GITHUB_APP_ID</code> 与私钥后，可在此开启 GitHub App 一键安装。
                      </div>
                    )}

                    <div className="grid gap-2">
                      {repos.length ? (
                        repos.map((r) => (
                          <div
                            key={r.github_repo_id}
                            className="flex flex-col justify-between gap-2 border border-border p-3 text-sm md:flex-row md:items-center"
                          >
                            <div className="grid gap-1">
                              <div className="flex items-center gap-2">
                                <span className="font-mono font-medium">
                                  {r.full_name}
                                </span>
                                <span className="border border-border px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
                                  ID: {r.github_repo_id}
                                </span>
                                <span className="text-xs text-muted-foreground">
                                  {r.installation_id
                                    ? `GitHub App #${r.installation_id}`
                                    : "独立 Webhook"}
                                </span>
                              </div>
                              <span className="break-all font-mono text-xs text-muted-foreground">
                                Webhook: {r.webhook_url}
                                {r.has_webhook_secret ? " (已配置独立 Secret)" : ""}
                              </span>
                            </div>
                            <Button
                              type="button"
                              variant="outline"
                              className="h-8 rounded-none px-3 text-xs text-red-600 shadow-none"
                              onClick={() => handleDeleteRepo(r.github_repo_id)}
                            >
                              解绑
                            </Button>
                          </div>
                        ))
                      ) : (
                        <p className="border border-border bg-muted/20 p-4 text-sm text-muted-foreground">
                          暂无已绑定仓库。
                        </p>
                      )}
                    </div>

                    <form
                      onSubmit={handleBindRepo}
                      className="grid gap-3 border-t border-border pt-4"
                    >
                      <p className="text-sm font-medium">
                        方式二：手动绑定仓库（独立 Hook URL + AES-256-GCM 加密 Secret）
                      </p>
                      <div className="grid gap-3 md:grid-cols-3">
                        <div className="grid gap-1.5">
                          <Label htmlFor="bind-repo-id">GitHub Repo ID（可留空自动识别）</Label>
                          <Input
                            id="bind-repo-id"
                            className="rounded-none shadow-none"
                            value={bindRepoId}
                            onChange={(e) => setBindRepoId(e.target.value)}
                            placeholder="留空则自动通过 GitHub API 解析"
                          />
                        </div>
                        <div className="grid gap-1.5">
                          <Label htmlFor="bind-full-name">仓库名称 (owner/repo)</Label>
                          <Input
                            id="bind-full-name"
                            className="rounded-none shadow-none"
                            value={bindFullName}
                            onChange={(e) => setBindFullName(e.target.value)}
                            placeholder="halcyon-tt/my-repo"
                            required
                          />
                        </div>
                        <div className="grid gap-1.5">
                          <Label htmlFor="bind-secret">Webhook Secret（加密入库）</Label>
                          <Input
                            id="bind-secret"
                            type="password"
                            className="rounded-none shadow-none"
                            value={bindSecret}
                            onChange={(e) => setBindSecret(e.target.value)}
                            placeholder="留空则使用全局默认 Secret"
                          />
                        </div>
                      </div>
                      <div className="flex justify-end">
                        <Button
                          type="submit"
                          className="h-9 rounded-none px-4 text-xs shadow-none"
                        >
                          绑定仓库
                        </Button>
                      </div>
                    </form>
                  </div>
                )}

                {tab === "channels" && (
                  <div className="grid gap-5">
                    <div className="grid gap-2">
                      {channels.length ? (
                        channels.map((ch) => (
                          <div
                            key={ch.id}
                            className="flex flex-col justify-between gap-2 border border-border p-3 text-sm md:flex-row md:items-center"
                          >
                            <div className="grid gap-1">
                              <div className="flex items-center gap-2">
                                <span className="font-medium">{ch.name}</span>
                                <span className="border border-border px-1.5 py-0.5 text-[11px] uppercase">
                                  {ch.channel_type}
                                </span>
                                {ch.has_secret && (
                                  <span className="border border-emerald-200 bg-emerald-50 px-1.5 py-0.5 text-[11px] text-emerald-700">
                                    已配置加密签名密钥
                                  </span>
                                )}
                                {!ch.is_enabled && (
                                  <span className="text-xs text-muted-foreground">
                                    已停用
                                  </span>
                                )}
                              </div>
                              <span className="break-all font-mono text-xs text-muted-foreground">
                                {ch.webhook_url}
                              </span>
                            </div>
                            <div className="flex flex-wrap gap-2">
                              <Button
                                type="button"
                                variant="outline"
                                className="h-8 rounded-none px-3 text-xs shadow-none"
                                disabled={testingId === ch.id}
                                onClick={() => handleTestChannel(ch.id)}
                              >
                                {testingId === ch.id ? "发送中..." : "测试发送"}
                              </Button>
                              <Button
                                type="button"
                                variant="outline"
                                className="h-8 rounded-none px-3 text-xs shadow-none"
                                onClick={() => startEditChannel(ch)}
                              >
                                编辑
                              </Button>
                              <Button
                                type="button"
                                variant="outline"
                                className="h-8 rounded-none px-3 text-xs text-red-600 shadow-none"
                                onClick={() => handleDeleteChannel(ch.id)}
                              >
                                删除
                              </Button>
                            </div>
                          </div>
                        ))
                      ) : (
                        <p className="border border-border bg-muted/20 p-4 text-sm text-muted-foreground">
                          暂无动态通知渠道（未绑定时自动回退到环境变量默认飞书配置）。
                        </p>
                      )}
                    </div>

                    <form
                      onSubmit={handleSaveChannel}
                      className="grid gap-3 border-t border-border pt-4"
                    >
                      <div className="flex items-center justify-between">
                        <p className="text-sm font-medium">
                          {editingChannelId ? "编辑通知渠道" : "新增飞书通知渠道"}
                        </p>
                        {editingChannelId && (
                          <Button
                            type="button"
                            variant="outline"
                            className="h-7 rounded-none px-2 text-xs shadow-none"
                            onClick={resetChannelForm}
                          >
                            取消编辑
                          </Button>
                        )}
                      </div>
                      <div className="grid gap-3 md:grid-cols-2">
                        <div className="grid gap-1.5">
                          <Label htmlFor="ch-name">渠道名称</Label>
                          <Input
                            id="ch-name"
                            className="rounded-none shadow-none"
                            value={chName}
                            onChange={(e) => setChName(e.target.value)}
                            placeholder="例如：核心交易组飞书群"
                            required
                          />
                        </div>
                        <div className="grid gap-1.5">
                          <Label htmlFor="ch-secret">
                            飞书签名密钥 {editingChannelId ? "（留空则保留原密钥）" : "（可选）"}
                          </Label>
                          <Input
                            id="ch-secret"
                            type="password"
                            className="rounded-none shadow-none"
                            value={chSecret}
                            onChange={(e) => setChSecret(e.target.value)}
                            placeholder={
                              editingChannelId ? "留空不修改原密钥" : "输入飞书机器人签名密钥"
                            }
                          />
                        </div>
                      </div>
                      <div className="grid gap-1.5">
                        <Label htmlFor="ch-url">Webhook URL（仅限 HTTPS 白名单域名）</Label>
                        <Input
                          id="ch-url"
                          className="rounded-none shadow-none"
                          value={chWebhookUrl}
                          onChange={(e) => setChWebhookUrl(e.target.value)}
                          placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..."
                          required
                        />
                      </div>
                      <label className="flex items-center justify-between border border-border bg-muted/20 px-3 py-2 text-sm">
                        <span>启用该通知渠道</span>
                        <input
                          type="checkbox"
                          checked={chEnabled}
                          onChange={(e) => setChEnabled(e.target.checked)}
                        />
                      </label>
                      <div className="flex justify-end">
                        <Button
                          type="submit"
                          className="h-9 rounded-none px-4 text-xs shadow-none"
                        >
                          {editingChannelId ? "保存修改" : "创建渠道"}
                        </Button>
                      </div>
                    </form>
                  </div>
                )}

                {tab === "audit" && (
                  <div className="max-h-96 overflow-y-auto border border-border">
                    {auditLogs.length ? (
                      <table className="w-full border-collapse text-xs">
                        <thead className="border-b border-border bg-muted/50 text-left uppercase tracking-wider text-muted-foreground">
                          <tr>
                            <th className="px-3 py-2">时间</th>
                            <th className="px-3 py-2">类型</th>
                            <th className="px-3 py-2">目标 ID</th>
                            <th className="px-3 py-2">动作</th>
                          </tr>
                        </thead>
                        <tbody>
                          {auditLogs.map((log) => (
                            <tr key={log.id} className="border-b border-border last:border-b-0">
                              <td className="px-3 py-2 text-muted-foreground">
                                {formatDate(log.created_at)}
                              </td>
                              <td className="px-3 py-2 font-mono">{log.entity_type}</td>
                              <td className="px-3 py-2 font-mono">{log.entity_id}</td>
                              <td className="px-3 py-2 font-medium">{log.action}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    ) : (
                      <p className="p-4 text-sm text-muted-foreground">暂无配置审计记录</p>
                    )}
                  </div>
                )}
              </CardContent>
            </Card>
          </div>
        </div>
      )}
    </>
  );
}

export default AdminIntegrationsDialog;
