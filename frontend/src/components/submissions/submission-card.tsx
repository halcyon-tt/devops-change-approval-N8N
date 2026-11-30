"use client";

import { Submission } from "@/types/submissions";
import { Card, CardContent, CardHeader, CardTitle } from "../ui/card";
import { ReadinessBadge } from "../shared/readiness-badge";
import { formatDate } from "@/lib/utils";
import AdminStatusBadge from "../shared/admin-status-badge";
import { RiskLevelBadge } from "../shared/risk-level-badge";
import { Button } from "../ui/button";
import { formatServicePackage } from "@/lib/submission-labels";

const cardClass = "rounded-none border-border bg-card shadow-none";

const cardHeaderClass = "gap-4 border-b border-border pb-5";

const headerContentClass = "flex items-start justify-between gap-4";

const clientInfoClass = "grid gap-1 min-w-0";

const clientNameClass = "truncate text-xl font-semibold tracking-tight";

const clientEmailClass = "truncate text-sm text-muted-foreground";

const badgesColClass = "flex shrink-0 flex-wrap justify-end gap-1.5";

const cardContentClass = "grid gap-5 pt-5";

const projectGoalClass =
  "line-clamp-2 text-base leading-7 text-muted-foreground";

const metaSectionClass = "grid gap-3 border-t border-border pt-4 text-sm";

const metaRowClass = "flex items-center justify-between gap-4";

const metaLabelClass = "text-muted-foreground";

const metaValueClass = "truncate text-right text-foreground";

const monoValueClass = "font-mono text-xs text-foreground";

const viewButtonClass =
  "h-11 rounded-none px-5 text-sm font-medium shadow-none";

function SubmissionCard({
  submission,
  onView,
}: {
  submission: Submission;
  onView: (submission: Submission) => void;
}) {
  const isGitHub = submission.source === "github_webhook";
  const shortSha = submission.commit_sha
    ? submission.commit_sha.slice(0, 7)
    : "";

  return (
    <Card className={cardClass}>
      <CardHeader className={cardHeaderClass}>
        <section className={headerContentClass}>
          <div className={clientInfoClass}>
            <CardTitle className={clientNameClass}>
              {isGitHub && submission.repo_name
                ? submission.repo_name
                : submission.client_name}
            </CardTitle>
            <p className={clientEmailClass}>
              {isGitHub
                ? `@${submission.client_name}${shortSha ? ` · ${shortSha}` : ""}`
                : submission.client_email}
            </p>
          </div>

          <div className={badgesColClass}>
            <ReadinessBadge status={submission.readiness_status} />
            <RiskLevelBadge level={submission.risk_level} />
          </div>
        </section>
      </CardHeader>

      <CardContent className={cardContentClass}>
        <p className={projectGoalClass}>{submission.project_goal}</p>

        <section className={metaSectionClass}>
          {isGitHub ? (
            <div className={metaRowClass}>
              <span className={metaLabelClass}>变更分支</span>
              <span className={monoValueClass}>
                {submission.branch_name || "-"}
              </span>
            </div>
          ) : (
            <div className={metaRowClass}>
              <span className={metaLabelClass}>服务类型</span>
              <span className={metaValueClass}>
                {formatServicePackage(submission.service_package)}
              </span>
            </div>
          )}
          <div className={metaRowClass}>
            <span className={metaLabelClass}>提交时间</span>
            <span className={metaValueClass}>
              {formatDate(submission.created_at)}
            </span>
          </div>
          <div className={metaRowClass}>
            <span className={metaLabelClass}>审核状态</span>
            <AdminStatusBadge status={submission.admin_status} />
          </div>
        </section>

        <Button
          onClick={() => onView(submission)}
          className={viewButtonClass}
          type="button"
          variant="default"
        >
          查看详情
        </Button>
      </CardContent>
    </Card>
  );
}

export default SubmissionCard;
