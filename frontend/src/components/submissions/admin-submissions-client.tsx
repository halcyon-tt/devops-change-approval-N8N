"use client";

import {
  AdminStatus,
  RepoPolicy,
  Submission,
  UpdateSubmissionStatusResponse,
} from "@/types/submissions";
import { useState } from "react";
import { Card, CardContent, CardHeader, CardTitle } from "../ui/card";
import { ReadinessBadge } from "../shared/readiness-badge";
import AdminStatusBadge from "../shared/admin-status-badge";
import { RiskLevelBadge } from "../shared/risk-level-badge";
import { formatDate } from "@/lib/utils";
import { Button } from "../ui/button";
import { Textarea } from "../ui/textarea";
import SubmissionDetails from "./submission-details-dialog";
import AdminPolicyDialog from "./admin-policy-dialog";
import AdminIntegrationsDialog from "./admin-integrations-dialog";
import { clientApiFetch } from "@/lib/api/client";
import { formatServicePackage } from "@/lib/submission-labels";

const summaryCardClass = "rounded-none border-border shadow-none";

const summaryCardContentClass = "grid gap-1 p-5";

const summaryLabelClass = "text-sm text-muted-foreground";

const summaryValueClass = "text-3xl font-semibold tracking-tight";

const mainClass = "mx-auto grid max-w-7xl gap-6 px-6 py-8 lg:py-10";

const pageHeaderClass = "grid gap-2";

const pageTitleClass = "text-3xl font-semibold tracking-tight";

const pageDescriptionClass =
  "max-w-3xl text-base leading-7 text-muted-foreground";

const statsGridClass = "grid gap-4 md:grid-cols-3";

const errorMessageClass =
  "border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700";

const tableCardClass = "rounded-none border-border shadow-none";

const tableCardContentClass = "p-0";

const tableScrollClass = "overflow-x-auto";

const tableClass = "w-full min-w-[900px] border-collapse text-sm";

const tableHeadClass =
  "border-b border-border bg-muted/50 text-left text-xs uppercase tracking-[0.16em] text-muted-foreground";

const tableHeaderCellClass = "px-5 py-4 font-medium";

const tableRowClass = "border-b border-border last:border-b-0";

const tableCellClass = "px-5 py-4 align-top";

const mutedTableCellClass = "px-5 py-4 align-top text-muted-foreground";

const clientInfoClass = "grid gap-1";

const clientNameClass = "font-medium text-foreground";

const clientEmailClass = "text-muted-foreground";

const tableActionsClass = "flex flex-wrap gap-2";

const tableButtonClass = "h-9 rounded-none px-3 text-xs shadow-none";

const emptyStateClass = "px-6 py-10";

const emptyTitleClass = "text-lg font-medium tracking-tight";

const emptyDescriptionClass = "mt-2 text-base leading-7 text-muted-foreground";

function replaceSubmission(items: Submission[], nextSubmission: Submission) {
  return items.map((item) =>
    item.id === nextSubmission.id ? nextSubmission : item,
  );
}

function AdminSubmissionsClient({
  initialSubmissions,
  initialPolicies,
}: {
  initialSubmissions: Submission[];
  initialPolicies: RepoPolicy[];
}) {
  const [submissions, setSubmissions] = useState(initialSubmissions);
  const [selectedSubmission, setSelectedSubmission] =
    useState<Submission | null>(null);
  const [pendingSubmissionId, setPendingSubmissionId] = useState<string | null>(
    null,
  );
  const [rejectTarget, setRejectTarget] = useState<Submission | null>(null);
  const [rejectComment, setRejectComment] = useState("");
  const [actionError, setActionError] = useState("");
  const [filterTab, setFilterTab] = useState<"pending" | "auto" | "all">(
    "pending",
  );

  const pendingCount = submissions.filter(
    (item) => item.admin_status === "pending",
  ).length;
  const autoCount = submissions.filter(
    (item) => item.admin_status === "auto_approved",
  ).length;
  const highRiskCount = submissions.filter(
    (item) => item.risk_level === "high",
  ).length;

  const visibleSubmissions = submissions.filter((item) => {
    if (filterTab === "pending") return item.admin_status === "pending";
    if (filterTab === "auto") return item.admin_status === "auto_approved";
    return true;
  });

  async function updateStatus(
    currentSubmissionID: string,
    adminStatus: AdminStatus,
    reviewComment = "",
  ) {
    try {
      setActionError("");
      setPendingSubmissionId(currentSubmissionID);

      const response = await clientApiFetch<UpdateSubmissionStatusResponse>(
        `/admin/submissions/${currentSubmissionID}/status`,
        {
          method: "PATCH",
          body: JSON.stringify({
            admin_status: adminStatus,
            review_comment: reviewComment,
          }),
        },
      );

      setSubmissions((current) =>
        replaceSubmission(current, response.submission),
      );

      setSelectedSubmission((current) =>
        current?.id === response.submission.id ? response.submission : current,
      );
      setRejectTarget(null);
      setRejectComment("");
    } catch (error) {
      setActionError(
        error instanceof Error ? error.message : "更新审批状态失败",
      );
    } finally {
      setPendingSubmissionId(null);
    }
  }

  return (
    <main className={mainClass}>
      <section className="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
        <div className={pageHeaderClass}>
          <h1 className={pageTitleClass}>Auto-PR 审批台</h1>
          <p className={pageDescriptionClass}>
            默认聚焦待人工审批的变更，低风险提交由策略自动放行。
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <AdminIntegrationsDialog />
          <AdminPolicyDialog initialPolicies={initialPolicies} />
        </div>
      </section>

      <section className={statsGridClass}>
        <Card className={summaryCardClass}>
          <CardContent className={summaryCardContentClass}>
            <span className={summaryLabelClass}>待人工审批</span>
            <span className={summaryValueClass}>{pendingCount}</span>
          </CardContent>
        </Card>
        <Card className={summaryCardClass}>
          <CardContent className={summaryCardContentClass}>
            <span className={summaryLabelClass}>已自动放行</span>
            <span className={summaryValueClass}>{autoCount}</span>
          </CardContent>
        </Card>
        <Card className={summaryCardClass}>
          <CardContent className={summaryCardContentClass}>
            <span className={summaryLabelClass}>高风险拦截</span>
            <span className={summaryValueClass}>{highRiskCount}</span>
          </CardContent>
        </Card>
      </section>

      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant={filterTab === "pending" ? "default" : "outline"}
          className="h-9 rounded-none px-4 text-xs shadow-none"
          onClick={() => setFilterTab("pending")}
        >
          待人工审批 ({pendingCount})
        </Button>
        <Button
          type="button"
          variant={filterTab === "auto" ? "default" : "outline"}
          className="h-9 rounded-none px-4 text-xs shadow-none"
          onClick={() => setFilterTab("auto")}
        >
          已自动放行 ({autoCount})
        </Button>
        <Button
          type="button"
          variant={filterTab === "all" ? "default" : "outline"}
          className="h-9 rounded-none px-4 text-xs shadow-none"
          onClick={() => setFilterTab("all")}
        >
          全部记录 ({submissions.length})
        </Button>
      </div>

      {actionError && <p className={errorMessageClass}>{actionError}</p>}

      <Card className={tableCardClass}>
        <CardContent className={tableCardContentClass}>
          {visibleSubmissions.length ? (
            <div className={tableScrollClass}>
              <table className={tableClass}>
                <thead className={tableHeadClass}>
                  <tr>
                    <th className={tableHeaderCellClass}>提交人 / 仓库</th>
                    <th className={tableHeaderCellClass}>分支 / 类型</th>
                    <th className={tableHeaderCellClass}>合规状态</th>
                    <th className={tableHeaderCellClass}>风险等级</th>
                    <th className={tableHeaderCellClass}>审核状态</th>
                    <th className={tableHeaderCellClass}>提交时间</th>
                    <th className={tableHeaderCellClass}>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {visibleSubmissions.map((submission) => {
                    const isPending = pendingSubmissionId === submission.id;
                    const isApproved = submission.admin_status === "approved";
                    const isAutoApproved =
                      submission.admin_status === "auto_approved";
                    const isRejected = submission.admin_status === "rejected";
                    const isTerminal =
                      isApproved || isAutoApproved || isRejected;
                    const isGitHub = submission.source === "github_webhook";

                    return (
                      <tr className={tableRowClass} key={submission.id}>
                        <td className={tableCellClass}>
                          <div className={clientInfoClass}>
                            <span className={clientNameClass}>
                              {isGitHub && submission.repo_name
                                ? submission.repo_name
                                : submission.client_name}
                            </span>
                            <span className={clientEmailClass}>
                              {isGitHub
                                ? `@${submission.client_name}${submission.commit_sha ? ` · ${submission.commit_sha.slice(0, 7)}` : ""}`
                                : submission.client_email}
                            </span>
                          </div>
                        </td>
                        <td className={mutedTableCellClass}>
                          {isGitHub ? (
                            <span className="font-mono text-xs text-foreground">
                              {submission.branch_name || "-"}
                            </span>
                          ) : (
                            formatServicePackage(submission.service_package)
                          )}
                        </td>
                        <td className={tableCellClass}>
                          <ReadinessBadge
                            status={submission.readiness_status}
                          />
                        </td>
                        <td className={tableCellClass}>
                          <RiskLevelBadge level={submission.risk_level} />
                        </td>
                        <td className={tableCellClass}>
                          <AdminStatusBadge status={submission.admin_status} />
                        </td>
                        <td className={mutedTableCellClass}>
                          {formatDate(submission.created_at)}
                        </td>
                        <td className={tableCellClass}>
                          <div className={tableActionsClass}>
                            <Button
                              className={tableButtonClass}
                              type="button"
                              onClick={() => setSelectedSubmission(submission)}
                            >
                              查看
                            </Button>
                            <Button
                              disabled={
                                isPending || isApproved || isAutoApproved
                              }
                              className={tableButtonClass}
                              type="button"
                              onClick={() =>
                                updateStatus(submission.id, "approved")
                              }
                            >
                              {isAutoApproved
                                ? "自动放行"
                                : isApproved
                                  ? "已通过"
                                  : "通过"}
                            </Button>
                            <Button
                              disabled={isPending || isTerminal}
                              className={tableButtonClass}
                              onClick={() => {
                                setRejectTarget(submission);
                                setRejectComment("");
                              }}
                              type="button"
                            >
                              {isRejected ? "已打回" : "打回"}
                            </Button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          ) : (
            <div className={emptyStateClass}>
              <p className={emptyTitleClass}>暂无变更记录</p>
              <p className={emptyDescriptionClass}>
                GitHub 仓库有新提交或手动发起变更后，将在这里进入审核队列。
              </p>
            </div>
          )}
        </CardContent>
      </Card>

      {rejectTarget && (
        <div className="fixed inset-0 z-50 overflow-y-auto bg-foreground/10 px-4 py-8 backdrop-blur-sm">
          <div className="mx-auto w-full max-w-lg">
            <Card className="rounded-none border-border shadow-none">
              <CardHeader className="border-b border-border pb-4">
                <CardTitle className="text-xl font-semibold tracking-tight">
                  填写打回原因
                </CardTitle>
              </CardHeader>
              <CardContent className="grid gap-4 pt-5">
                <p className="text-sm text-muted-foreground">
                  仓库：{rejectTarget.repo_name || rejectTarget.client_name}
                  {rejectTarget.branch_name
                    ? ` · 分支：${rejectTarget.branch_name}`
                    : ""}
                </p>
                <Textarea
                  className="min-h-24 rounded-none shadow-none"
                  value={rejectComment}
                  onChange={(e) => setRejectComment(e.target.value)}
                  placeholder="请输入打回原因（将同步展示给提交人并评论到 GitHub PR）"
                />
                <div className="flex justify-end gap-2 border-t border-border pt-4">
                  <Button
                    type="button"
                    variant="outline"
                    className="h-10 rounded-none px-4 text-sm shadow-none"
                    onClick={() => setRejectTarget(null)}
                  >
                    取消
                  </Button>
                  <Button
                    type="button"
                    variant="destructive"
                    disabled={pendingSubmissionId === rejectTarget.id}
                    className="h-10 rounded-none px-4 text-sm shadow-none"
                    onClick={() =>
                      updateStatus(rejectTarget.id, "rejected", rejectComment)
                    }
                  >
                    确认打回
                  </Button>
                </div>
              </CardContent>
            </Card>
          </div>
        </div>
      )}

      <SubmissionDetails
        submission={selectedSubmission}
        onClose={() => setSelectedSubmission(null)}
      />
    </main>
  );
}

export default AdminSubmissionsClient;
