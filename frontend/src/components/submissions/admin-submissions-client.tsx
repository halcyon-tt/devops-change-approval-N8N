"use client";

import {
  AdminStatus,
  Submission,
  UpdateSubmissionStatusResponse,
} from "@/types/submissions";
import { useState } from "react";
import { Card, CardContent } from "../ui/card";
import { ReadinessBadge } from "../shared/readiness-badge";
import AdminStatusBadge from "../shared/admin-status-badge";
import { RiskLevelBadge } from "../shared/risk-level-badge";
import { formatDate } from "@/lib/utils";
import { Button } from "../ui/button";
import SubmissionDetails from "./submission-details-dialog";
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
}: {
  initialSubmissions: Submission[];
}) {
  const [submissions, setSubmissions] = useState(initialSubmissions);
  const [selectedSubmission, setSelectedSubmission] =
    useState<Submission | null>(null);
  const [pendingSubmissionId, setPendingSubmissionId] = useState<string | null>(
    null,
  );

  async function updateStatus(
    currentSubmissionID: string,
    adminStatus: AdminStatus,
  ) {
    try {
      setPendingSubmissionId(currentSubmissionID);

      const response = await clientApiFetch<UpdateSubmissionStatusResponse>(
        `/admin/submissions/${currentSubmissionID}/status`,
        {
          method: "PATCH",
          body: JSON.stringify({ admin_status: adminStatus }),
        },
      );

      setSubmissions((current) =>
        replaceSubmission(current, response.submission),
      );

      setSelectedSubmission((current) =>
        current?.id === response.submission.id ? response.submission : current,
      );
    } catch (error) {
      console.log(error);
    } finally {
      setPendingSubmissionId(null);
    }
  }

  return (
    <main className={mainClass}>
      <section className={pageHeaderClass}>
        <h1 className={pageTitleClass}>变更发布审核队列</h1>
        <p className={pageDescriptionClass}>
          集中查看 Git 分支变更、AI 风险定级与合规结果，并完成发布审批决策。
        </p>
      </section>

      <Card className={tableCardClass}>
        <CardContent className={tableCardContentClass}>
          {submissions.length ? (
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
                  {submissions.map((submission) => {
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
                              disabled={isPending || isTerminal}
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
                              onClick={() =>
                                updateStatus(submission.id, "rejected")
                              }
                              type="button"
                            >
                              {isRejected ? "已拒绝" : "拒绝"}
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

      <SubmissionDetails
        submission={selectedSubmission}
        onClose={() => setSelectedSubmission(null)}
      />
    </main>
  );
}

export default AdminSubmissionsClient;
