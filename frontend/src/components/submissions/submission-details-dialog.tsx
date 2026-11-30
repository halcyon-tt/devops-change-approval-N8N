"use client";

import { Submission } from "@/types/submissions";
import { Card, CardContent, CardHeader, CardTitle } from "../ui/card";
import { ReadinessBadge } from "../shared/readiness-badge";
import AdminStatusBadge from "../shared/admin-status-badge";
import { RiskLevelBadge } from "../shared/risk-level-badge";
import { formatDate } from "@/lib/utils";
import { Button } from "../ui/button";
import {
  formatAssetStatus,
  formatServicePackage,
} from "@/lib/submission-labels";

const detailRowClass =
  "grid gap-1 border-b border-border pb-3 last:border-b-0 last:pb-0";

const detailLabelClass =
  "text-xs font-medium uppercase tracking-[0.16em] text-muted-foreground";

const detailValueClass = "text-sm leading-6 text-foreground";

const textBlockClass = "grid gap-2";

const textBlockTitleClass = "text-sm font-medium text-foreground";

const textBlockValueClass =
  "min-h-20 whitespace-pre-wrap border border-border bg-muted/40 p-4 text-sm leading-6 text-muted-foreground";

const overlayClass =
  "fixed inset-0 z-50 overflow-y-auto bg-foreground/10 px-4 py-8 backdrop-blur-sm";

const dialogWrapperClass = "mx-auto w-full max-w-5xl";

const cardClass = "rounded-none border-border shadow-none";

const cardHeaderClass = "gap-5 border-b border-border pb-5";

const headerContentClass =
  "flex flex-col gap-4 md:flex-row md:items-start md:justify-between";

const clientInfoClass = "grid gap-2";

const clientNameClass = "text-2xl font-semibold tracking-tight";

const clientEmailClass = "text-sm text-muted-foreground";

const badgeWrapperClass = "flex flex-wrap gap-2 md:justify-end";

const cardContentClass = "grid gap-6 pt-6";

const detailsGridClass = "grid gap-4 md:grid-cols-2 xl:grid-cols-3";

const aiSectionClass = "grid gap-4 border-t border-border pt-6 md:grid-cols-2";

const missingItemsSectionClass = "grid gap-3";

const missingItemsTitleClass = "text-sm font-medium text-foreground";

const missingItemsWrapperClass = "flex flex-wrap gap-2";

const missingItemClass =
  "border border-amber-200 bg-amber-50 px-3 py-1.5 text-sm text-amber-800";

const changedFileClass =
  "border border-border bg-muted/40 px-3 py-1.5 font-mono text-xs text-foreground";

const linkValueClass =
  "break-all font-mono text-xs text-foreground underline underline-offset-4 hover:text-muted-foreground";

const emptyMissingItemsClass =
  "border border-border bg-muted/40 p-4 text-sm text-muted-foreground";

const footerClass = "flex justify-end border-t border-border pt-5";

const closeButtonClass =
  "h-11 rounded-none px-5 text-sm font-medium shadow-none";

function DetailRow({ value, label }: { label: string; value: string }) {
  return (
    <div className={detailRowClass}>
      <span className={detailLabelClass}>{label}</span>
      <span className={detailValueClass}>{value}</span>
    </div>
  );
}

function TextBlock({ title, value }: { title: string; value: string }) {
  return (
    <section className={textBlockClass}>
      <p className={textBlockTitleClass}>{title}</p>
      <div className={textBlockValueClass}>{value}</div>
    </section>
  );
}

function SubmissionDetails({
  submission,
  onClose,
}: {
  submission: Submission | null;
  onClose: () => void;
}) {
  if (!submission) return null;

  const isGitHub = submission.source === "github_webhook";
  const shortSha = submission.commit_sha
    ? submission.commit_sha.slice(0, 7)
    : "-";
  const changedFiles = submission.changed_files ?? [];
  const missingItems = submission.missing_items ?? [];
  const aiSummary =
    submission.ai_summary ||
    (submission.readiness_status === "analyzing"
      ? "AI 正在拉取代码 Diff 并进行合规评估，请稍后刷新查看..."
      : "暂无 AI 摘要");
  const nextAction =
    submission.recommended_next_action ||
    (submission.readiness_status === "analyzing"
      ? "等待自动评估完成"
      : "暂无建议动作");

  return (
    <div className={overlayClass}>
      <div className={dialogWrapperClass}>
        <Card className={cardClass}>
          <CardHeader className={cardHeaderClass}>
            <div className={headerContentClass}>
              <div className={clientInfoClass}>
                <CardTitle className={clientNameClass}>
                  {isGitHub && submission.repo_name
                    ? submission.repo_name
                    : submission.client_name}
                </CardTitle>
                <p className={clientEmailClass}>
                  {isGitHub
                    ? `提交人：@${submission.client_name} · 分支：${submission.branch_name || "-"}`
                    : submission.client_email}
                </p>
              </div>
              <div className={badgeWrapperClass}>
                <ReadinessBadge status={submission.readiness_status} />
                <RiskLevelBadge level={submission.risk_level} />
                <AdminStatusBadge status={submission.admin_status} />
              </div>
            </div>
          </CardHeader>

          <CardContent className={cardContentClass}>
            {isGitHub ? (
              <section className={detailsGridClass}>
                <DetailRow label="仓库" value={submission.repo_name || "-"} />
                <DetailRow
                  label="分支"
                  value={submission.branch_name || "-"}
                />
                <DetailRow label="Commit SHA" value={shortSha} />
                <div className={detailRowClass}>
                  <span className={detailLabelClass}>GitHub 链接</span>
                  {submission.pr_url ? (
                    <a
                      href={submission.pr_url}
                      target="_blank"
                      rel="noreferrer"
                      className={linkValueClass}
                    >
                      {submission.pr_number > 0
                        ? `PR #${submission.pr_number}`
                        : `Commit ${shortSha}`}
                    </a>
                  ) : (
                    <span className={detailValueClass}>-</span>
                  )}
                </div>
                <DetailRow
                  label="提交时间"
                  value={formatDate(submission.created_at)}
                />
                <DetailRow
                  label="更新时间"
                  value={formatDate(submission.updated_at)}
                />
              </section>
            ) : (
              <section className={detailsGridClass}>
                <DetailRow label="提交人邮箱" value={submission.client_email} />
                <DetailRow
                  label="变更类型"
                  value={formatServicePackage(submission.service_package)}
                />
                <DetailRow
                  label="期望周期"
                  value={submission.desired_timeline}
                />
                <DetailRow
                  label="资料状态"
                  value={formatAssetStatus(submission.assets_provided)}
                />
                <DetailRow
                  label="提交时间"
                  value={formatDate(submission.created_at)}
                />
                <DetailRow
                  label="更新时间"
                  value={formatDate(submission.updated_at)}
                />
              </section>
            )}

            <TextBlock
              title={isGitHub ? "Commit / PR 变更说明" : "变更目标"}
              value={submission.project_goal}
            />

            <section className={aiSectionClass}>
              <TextBlock title="AI 合规摘要" value={aiSummary} />
              <TextBlock title="建议下一步" value={nextAction} />
            </section>

            {isGitHub && (
              <section className={missingItemsSectionClass}>
                <p className={missingItemsTitleClass}>改动文件列表</p>
                {changedFiles.length ? (
                  <div className={missingItemsWrapperClass}>
                    {changedFiles.map((filePath) => (
                      <span className={changedFileClass} key={filePath}>
                        {filePath}
                      </span>
                    ))}
                  </div>
                ) : (
                  <p className={emptyMissingItemsClass}>暂无改动文件记录</p>
                )}
              </section>
            )}

            <section className={missingItemsSectionClass}>
              <p className={missingItemsTitleClass}>待补充 / 不合规项</p>
              {missingItems.length ? (
                <div className={missingItemsWrapperClass}>
                  {missingItems.map((missingItem) => (
                    <span className={missingItemClass} key={missingItem}>
                      {missingItem}
                    </span>
                  ))}
                </div>
              ) : (
                <p className={emptyMissingItemsClass}>未发现不合规或缺失项</p>
              )}
            </section>

            {submission.diff_summary && (
              <section className={missingItemsSectionClass}>
                <p className={missingItemsTitleClass}>代码 Diff 预览</p>
                <div className="max-h-80 overflow-auto border border-border bg-muted/40 p-4 font-mono text-xs leading-5">
                  {submission.diff_summary.split("\n").map((line, idx) => {
                    const lineClass = line.startsWith("File: ")
                      ? "mt-2 first:mt-0 font-semibold text-foreground"
                      : line.startsWith("+") && !line.startsWith("+++")
                        ? "bg-emerald-50 text-emerald-800"
                        : line.startsWith("-") && !line.startsWith("---")
                          ? "bg-red-50 text-red-700"
                          : "text-muted-foreground";
                    return (
                      <div key={idx} className={`whitespace-pre ${lineClass}`}>
                        {line || " "}
                      </div>
                    );
                  })}
                </div>
              </section>
            )}

            {submission.review_comment && (
              <TextBlock
                title="负责人审批 / 打回意见"
                value={submission.review_comment}
              />
            )}

            <section className={footerClass}>
              <Button
                className={closeButtonClass}
                onClick={onClose}
                type="button"
              >
                关闭
              </Button>
            </section>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

export default SubmissionDetails;
