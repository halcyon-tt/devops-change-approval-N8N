"use client";

import { useEffect, useState } from "react";
import {
  NotificationChannelItem,
  NotificationChannelsResponse,
  RepoPolicy,
  RepositoriesResponse,
  RepositoryItem,
  UpsertPolicyInput,
  UpsertPolicyResponse,
} from "@/types/submissions";
import { clientApiFetch } from "@/lib/api/client";
import { Button } from "../ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "../ui/card";
import { Input } from "../ui/input";
import { Label } from "../ui/label";
import { Textarea } from "../ui/textarea";

const triggerButtonClass =
  "h-10 rounded-none border-border px-4 text-sm font-medium shadow-none";

const overlayClass =
  "fixed inset-0 z-50 overflow-y-auto bg-foreground/10 px-4 py-8 backdrop-blur-sm";

const dialogWrapperClass = "mx-auto w-full max-w-2xl";

const cardClass = "rounded-none border-border shadow-none";

const cardHeaderClass = "border-b border-border pb-4";

const cardTitleClass = "text-xl font-semibold tracking-tight";

const cardContentClass = "grid gap-5 pt-5";

const fieldGroupClass = "grid gap-2";

const checkboxRowClass =
  "flex items-center justify-between border border-border bg-muted/30 px-4 py-3 text-sm";

const inputClass = "rounded-none shadow-none";

const textareaClass = "min-h-24 rounded-none shadow-none";

const footerClass = "flex justify-end gap-2 border-t border-border pt-4";

const buttonClass = "h-10 rounded-none px-4 text-sm font-medium shadow-none";

const errorClass =
  "border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700";

function AdminPolicyDialog({
  initialPolicies,
}: {
  initialPolicies: RepoPolicy[];
}) {
  const [open, setOpen] = useState(false);
  const [policies, setPolicies] = useState<RepoPolicy[]>(initialPolicies);

  const defaultPolicy = policies.find((p) => p.repo_name === "default") ?? {
    id: "",
    repo_name: "default",
    auto_approve_low_risk: true,
    auto_merge_low_risk: false,
    require_tests: true,
    sensitive_paths: ["migrations/", "auth/", "middleware/"],
    custom_rules: "",
    freeze_friday_evening: false,
    created_at: "",
    updated_at: "",
  };

  const [repoName, setRepoName] = useState(defaultPolicy.repo_name);
  const [githubRepoId, setGithubRepoId] = useState<number | null>(
    defaultPolicy.github_repo_id ?? null,
  );
  const [notificationChannelId, setNotificationChannelId] = useState<string>(
    defaultPolicy.notification_channel_id ?? "",
  );
  const [reviewersText, setReviewersText] = useState(
    (defaultPolicy.reviewers ?? []).join(", "),
  );
  const [autoApproveLowRisk, setAutoApproveLowRisk] = useState(
    defaultPolicy.auto_approve_low_risk,
  );
  const [autoMergeLowRisk, setAutoMergeLowRisk] = useState(
    defaultPolicy.auto_merge_low_risk,
  );
  const [requireTests, setRequireTests] = useState(defaultPolicy.require_tests);
  const [sensitivePathsText, setSensitivePathsText] = useState(
    (defaultPolicy.sensitive_paths ?? []).join(", "),
  );
  const [customRules, setCustomRules] = useState(defaultPolicy.custom_rules);
  const [freezeFridayEvening, setFreezeFridayEvening] = useState(
    defaultPolicy.freeze_friday_evening,
  );
  const [channels, setChannels] = useState<NotificationChannelItem[]>([]);
  const [boundRepos, setBoundRepos] = useState<RepositoryItem[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    void Promise.all([
      clientApiFetch<NotificationChannelsResponse>("/admin/channels"),
      clientApiFetch<RepositoriesResponse>("/admin/repositories"),
    ])
      .then(([chRes, repoRes]) => {
        setChannels(chRes.channels ?? []);
        setBoundRepos(repoRes.repositories ?? []);
      })
      .catch(() => {
        // 忽略加载辅助下拉项失败，不阻断策略编辑
      });
  }, [open]);

  function selectPolicy(targetRepo: string, repoId?: number | null) {
    setRepoName(targetRepo);
    const matched = policies.find((p) => p.repo_name === targetRepo);
    if (matched) {
      setGithubRepoId(matched.github_repo_id ?? repoId ?? null);
      setNotificationChannelId(matched.notification_channel_id ?? "");
      setReviewersText((matched.reviewers ?? []).join(", "));
      setAutoApproveLowRisk(matched.auto_approve_low_risk);
      setAutoMergeLowRisk(matched.auto_merge_low_risk);
      setRequireTests(matched.require_tests);
      setSensitivePathsText((matched.sensitive_paths ?? []).join(", "));
      setCustomRules(matched.custom_rules);
      setFreezeFridayEvening(matched.freeze_friday_evening);
    } else {
      setGithubRepoId(repoId ?? null);
      setNotificationChannelId("");
      setReviewersText("");
    }
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setSaving(true);
    try {
      const payload: UpsertPolicyInput = {
        repo_name: repoName.trim() || "default",
        github_repo_id: githubRepoId,
        notification_channel_id: notificationChannelId || null,
        reviewers: reviewersText
          .split(",")
          .map((item) => item.trim())
          .filter(Boolean),
        auto_approve_low_risk: autoApproveLowRisk,
        auto_merge_low_risk: autoMergeLowRisk,
        require_tests: requireTests,
        sensitive_paths: sensitivePathsText
          .split(",")
          .map((item) => item.trim())
          .filter(Boolean),
        custom_rules: customRules.trim(),
        freeze_friday_evening: freezeFridayEvening,
      };

      const res = await clientApiFetch<UpsertPolicyResponse>("/admin/policies", {
        method: "PUT",
        body: JSON.stringify(payload),
      });

      setPolicies((current) => {
        const exists = current.some(
          (item) => item.repo_name === res.policy.repo_name,
        );
        if (exists) {
          return current.map((item) =>
            item.repo_name === res.policy.repo_name ? res.policy : item,
          );
        }
        return [...current, res.policy];
      });
      setOpen(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "保存策略失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <Button
        type="button"
        variant="outline"
        className={triggerButtonClass}
        onClick={() => setOpen(true)}
      >
        合规规则配置
      </Button>

      {open && (
        <div className={overlayClass}>
          <div className={dialogWrapperClass}>
            <Card className={cardClass}>
              <CardHeader className={cardHeaderClass}>
                <CardTitle className={cardTitleClass}>
                  自定义合规规则（Policy）
                </CardTitle>
              </CardHeader>
              <CardContent className={cardContentClass}>
                <form onSubmit={handleSave} className="grid gap-4">
                  {policies.length > 0 && (
                    <div className="flex flex-wrap gap-2">
                      {policies.map((p) => (
                        <Button
                          key={p.repo_name}
                          type="button"
                          variant={
                            repoName === p.repo_name ? "default" : "outline"
                          }
                          className="h-8 rounded-none px-3 font-mono text-xs shadow-none"
                          onClick={() => selectPolicy(p.repo_name)}
                        >
                          {p.repo_name}
                        </Button>
                      ))}
                    </div>
                  )}

                  <div className={fieldGroupClass}>
                    <Label htmlFor="policy-repo">适用仓库（default 为全局默认）</Label>
                    <Input
                      id="policy-repo"
                      className={inputClass}
                      value={repoName}
                      onChange={(e) => setRepoName(e.target.value)}
                      placeholder="default 或 owner/repo"
                    />
                    {boundRepos.length > 0 && (
                      <div className="flex flex-wrap gap-1.5 pt-1">
                        {boundRepos.map((r) => (
                          <button
                            key={r.github_repo_id}
                            type="button"
                            onClick={() => selectPolicy(r.full_name, r.github_repo_id)}
                            className="border border-border bg-muted/30 px-2 py-1 font-mono text-[11px] hover:bg-muted"
                          >
                            + {r.full_name}
                          </button>
                        ))}
                      </div>
                    )}
                  </div>

                  <div className="grid gap-3 md:grid-cols-2">
                    <div className={fieldGroupClass}>
                      <Label htmlFor="policy-channel">绑定通知渠道</Label>
                      <select
                        id="policy-channel"
                        value={notificationChannelId}
                        onChange={(e) => setNotificationChannelId(e.target.value)}
                        className="h-9 border border-input bg-background px-3 text-sm"
                      >
                        <option value="">使用全局默认环境变量渠道</option>
                        {channels.map((ch) => (
                          <option key={ch.id} value={ch.id}>
                            {ch.name} ({ch.channel_type})
                          </option>
                        ))}
                      </select>
                    </div>
                    <div className={fieldGroupClass}>
                      <Label htmlFor="policy-reviewers">
                        指定审查人（逗号分隔）
                      </Label>
                      <Input
                        id="policy-reviewers"
                        className={inputClass}
                        value={reviewersText}
                        onChange={(e) => setReviewersText(e.target.value)}
                        placeholder="alice, bob"
                      />
                    </div>
                  </div>

                  <label className={checkboxRowClass}>
                    <span>低风险且合规的变更自动放行（auto_approved）</span>
                    <input
                      type="checkbox"
                      checked={autoApproveLowRisk}
                      onChange={(e) => setAutoApproveLowRisk(e.target.checked)}
                    />
                  </label>

                  <label className={checkboxRowClass}>
                    <span>低风险 PR 自动合并入主分支（Auto-Merge）</span>
                    <input
                      type="checkbox"
                      checked={autoMergeLowRisk}
                      onChange={(e) => setAutoMergeLowRisk(e.target.checked)}
                    />
                  </label>

                  <label className={checkboxRowClass}>
                    <span>修改核心业务代码时要求附带单元测试</span>
                    <input
                      type="checkbox"
                      checked={requireTests}
                      onChange={(e) => setRequireTests(e.target.checked)}
                    />
                  </label>

                  <label className={checkboxRowClass}>
                    <span>
                      周五 18:00 后封网（非 hotfix/ 分支禁止自动放行）
                    </span>
                    <input
                      type="checkbox"
                      checked={freezeFridayEvening}
                      onChange={(e) => setFreezeFridayEvening(e.target.checked)}
                    />
                  </label>

                  <div className={fieldGroupClass}>
                    <Label htmlFor="sensitive-paths">
                      高危敏感目录前缀（逗号分隔，命中即标为高风险）
                    </Label>
                    <Input
                      id="sensitive-paths"
                      className={inputClass}
                      value={sensitivePathsText}
                      onChange={(e) => setSensitivePathsText(e.target.value)}
                      placeholder="migrations/, auth/, middleware/"
                    />
                  </div>

                  <div className={fieldGroupClass}>
                    <Label htmlFor="custom-rules">
                      团队自定义规则（直接注入 AI 审查 Prompt）
                    </Label>
                    <Textarea
                      id="custom-rules"
                      className={textareaClass}
                      value={customRules}
                      onChange={(e) => setCustomRules(e.target.value)}
                      placeholder="例如：数据库迁移必须说明回滚方案；禁止提交 TODO 占位代码。"
                    />
                  </div>

                  {error && <p className={errorClass}>{error}</p>}

                  <div className={footerClass}>
                    <Button
                      type="button"
                      variant="outline"
                      className={buttonClass}
                      onClick={() => setOpen(false)}
                    >
                      取消
                    </Button>
                    <Button
                      type="submit"
                      disabled={saving}
                      className={buttonClass}
                    >
                      {saving ? "保存中..." : "保存规则"}
                    </Button>
                  </div>
                </form>
              </CardContent>
            </Card>
          </div>
        </div>
      )}
    </>
  );
}

export default AdminPolicyDialog;
