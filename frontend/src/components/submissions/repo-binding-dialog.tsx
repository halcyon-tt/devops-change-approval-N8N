"use client";

import { useEffect, useState } from "react";
import { RepositoriesResponse, RepositoryItem } from "@/types/submissions";
import { clientApiFetch } from "@/lib/api/client";
import { Button } from "../ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "../ui/card";
import { Input } from "../ui/input";
import { Label } from "../ui/label";

function RepoBindingDialog() {
  const [open, setOpen] = useState(false);
  const [repos, setRepos] = useState<RepositoryItem[]>([]);
  const [installUrl, setInstallUrl] = useState("");
  const [repoInput, setRepoInput] = useState("");
  const [webhookSecret, setWebhookSecret] = useState("");
  const [loading, setLoading] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  async function loadRepos() {
    setLoading(true);
    setError("");
    try {
      const res = await clientApiFetch<RepositoriesResponse>("/repositories");
      setRepos(res.repositories ?? []);
      setInstallUrl(res.install_url || "");
    } catch (err) {
      setError(err instanceof Error ? err.message : "加载仓库列表失败");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    if (open) {
      void loadRepos();
    }
  }, [open]);

  async function handleSyncGitHubApp() {
    setError("");
    setNotice("");
    setSyncing(true);
    try {
      const res = await clientApiFetch<{
        synced_repositories: number;
        installations: number;
      }>("/repositories/sync", { method: "POST" });
      setNotice(
        `同步完成：共发现 ${res.installations} 个安装实例，同步了 ${res.synced_repositories} 个仓库。`,
      );
      await loadRepos();
    } catch (err) {
      setError(err instanceof Error ? err.message : "同步 GitHub App 仓库失败");
    } finally {
      setSyncing(false);
    }
  }

  async function handleBind(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setNotice("");
    if (!repoInput.trim()) return;
    setSubmitting(true);
    try {
      await clientApiFetch("/repositories", {
        method: "POST",
        body: JSON.stringify({
          full_name: repoInput.trim(),
          webhook_secret: webhookSecret.trim(),
        }),
      });
      setRepoInput("");
      setWebhookSecret("");
      setNotice("仓库绑定成功！请复制下方的专属 Webhook URL 填到 GitHub 仓库 Settings -> Webhooks。");
      await loadRepos();
    } catch (err) {
      setError(err instanceof Error ? err.message : "绑定失败");
    } finally {
      setSubmitting(false);
    }
  }

  async function handleDelete(repoId: number) {
    setError("");
    setNotice("");
    try {
      await clientApiFetch(`/repositories/${repoId}`, { method: "DELETE" });
      await loadRepos();
    } catch (err) {
      setError(err instanceof Error ? err.message : "解绑失败");
    }
  }

  function copyText(text: string) {
    void navigator.clipboard?.writeText(text);
    setNotice("已复制到剪贴板");
  }

  return (
    <>
      <Button
        type="button"
        variant="outline"
        className="h-11 rounded-none border-border px-5 text-sm font-medium shadow-none"
        onClick={() => setOpen(true)}
      >
        绑定仓库
      </Button>

      {open && (
        <div className="fixed inset-0 z-50 overflow-y-auto bg-foreground/10 px-4 py-8 backdrop-blur-sm">
          <div className="mx-auto w-full max-w-3xl">
            <Card className="rounded-none border-border shadow-none">
              <CardHeader className="flex flex-row items-center justify-between border-b border-border pb-4">
                <CardTitle className="text-xl font-semibold tracking-tight">
                  我的 GitHub 仓库接入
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
                {installUrl && (
                  <div className="flex flex-col justify-between gap-3 border border-border bg-muted/30 p-4 md:flex-row md:items-center">
                    <div className="grid gap-1">
                      <span className="text-sm font-medium">
                        通过 GitHub App 一键勾选仓库（推荐）
                      </span>
                      <span className="text-xs text-muted-foreground">
                        跳转到 GitHub 选择要接入的仓库，自动完成 Webhook 与权限同步。
                      </span>
                    </div>
                    <div className="flex shrink-0 flex-wrap gap-2">
                      <Button
                        type="button"
                        variant="outline"
                        disabled={syncing}
                        className="h-9 rounded-none border-border px-3 text-xs shadow-none"
                        onClick={handleSyncGitHubApp}
                      >
                        {syncing ? "同步中..." : "同步已安装仓库"}
                      </Button>
                      <a
                        href={installUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex h-9 shrink-0 items-center justify-center bg-foreground px-4 text-xs font-medium text-background"
                      >
                        选择 GitHub 仓库 ↗
                      </a>
                    </div>
                  </div>
                )}

                <form onSubmit={handleBind} className="grid gap-3 border border-border p-4">
                  <p className="text-sm font-medium">
                    手动输入仓库地址绑定（自动识别 GitHub Repo ID）
                  </p>
                  <div className="grid gap-3 md:grid-cols-2">
                    <div className="grid gap-1.5">
                      <Label htmlFor="user-bind-repo">仓库名称或 GitHub 链接</Label>
                      <Input
                        id="user-bind-repo"
                        className="rounded-none shadow-none"
                        value={repoInput}
                        onChange={(e) => setRepoInput(e.target.value)}
                        placeholder="owner/repo 或 https://github.com/owner/repo"
                        required
                      />
                    </div>
                    <div className="grid gap-1.5">
                      <Label htmlFor="user-bind-secret">Webhook Secret（可选）</Label>
                      <Input
                        id="user-bind-secret"
                        type="password"
                        className="rounded-none shadow-none"
                        value={webhookSecret}
                        onChange={(e) => setWebhookSecret(e.target.value)}
                        placeholder="留空则使用平台默认 Secret"
                      />
                    </div>
                  </div>
                  <div className="flex justify-end">
                    <Button
                      type="submit"
                      disabled={submitting}
                      className="h-9 rounded-none px-4 text-xs shadow-none"
                    >
                      {submitting ? "正在识别并绑定..." : "一键绑定仓库"}
                    </Button>
                  </div>
                </form>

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

                <div className="grid gap-2">
                  <p className="text-sm font-medium">
                    已绑定仓库 ({repos.length})
                  </p>
                  {loading || syncing ? (
                    <div className="border border-border bg-muted/30 p-3 text-xs text-muted-foreground">
                      {syncing
                        ? "正在连接 GitHub App 拉取已安装仓库列表，请稍候..."
                        : "正在加载仓库列表..."}
                    </div>
                  ) : null}
                  {!loading && repos.length ? (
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
                          </div>
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="break-all font-mono text-xs text-muted-foreground">
                              {r.webhook_url}
                            </span>
                            <button
                              type="button"
                              onClick={() => copyText(r.webhook_url)}
                              className="text-xs underline underline-offset-2 hover:text-muted-foreground"
                            >
                              复制 Webhook
                            </button>
                          </div>
                        </div>
                        <Button
                          type="button"
                          variant="outline"
                          className="h-8 shrink-0 rounded-none px-3 text-xs text-red-600 shadow-none"
                          onClick={() => handleDelete(r.github_repo_id)}
                        >
                          解绑
                        </Button>
                      </div>
                    ))
                  ) : (
                    <p className="border border-border bg-muted/20 p-4 text-xs text-muted-foreground">
                      还没有绑定任何仓库，请在上方输入仓库地址绑定。
                    </p>
                  )}
                </div>
              </CardContent>
            </Card>
          </div>
        </div>
      )}
    </>
  );
}

export default RepoBindingDialog;
