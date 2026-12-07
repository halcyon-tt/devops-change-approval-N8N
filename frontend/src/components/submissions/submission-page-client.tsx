"use client";

import { useState } from "react";
import CreateSubmissionClient from "./create-submission-dialog";
import { CreateSubmissionResponse, Submission } from "@/types/submissions";
import { Card, CardContent } from "../ui/card";
import SubmissionCard from "./submission-card";
import SubmissionDetails from "./submission-details-dialog";
import RepoBindingDialog from "./repo-binding-dialog";

const mainClass = "mx-auto grid max-w-7xl gap-6 px-6 py-8 lg:py-10";

const headerSectionClass =
  "flex flex-col gap-4 md:flex-row md:items-end md:justify-between";

const headerTextWrapperClass = "grid gap-2";

const pageTitleClass = "text-3xl font-semibold tracking-tight";

const pageDescriptionClass =
  "max-w-2xl text-base leading-7 text-muted-foreground";

const submissionsGridClass = "grid gap-4 md:grid-cols-2 xl:grid-cols-3";

const emptyCardClass = "rounded-none border-border shadow-none";

const emptyCardContentClass = "px-6 py-10";

const emptyTitleClass = "text-lg font-medium tracking-tight";

const emptyDescriptionClass = "mt-2 text-base leading-7 text-muted-foreground";

function SubmissionPageClient({
  initialSubmissions,
}: {
  initialSubmissions: Submission[];
}) {
  const [submissions, setSubmissions] = useState(initialSubmissions);
  const [selectedSubmission, setSelectedSubmission] =
    useState<Submission | null>(null);

  function handleCreated(payload: CreateSubmissionResponse) {
    setSubmissions((current) => [payload.submission, ...current]);
  }

  return (
    <main className={mainClass}>
      <section className={headerSectionClass}>
        <div className={headerTextWrapperClass}>
          <h1 className={pageTitleClass}>我的代码提交</h1>
          <p className={pageDescriptionClass}>
            自动同步你在 GitHub 上的分支推送与 PR，查看 AI 风险评估和放行结果。
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <RepoBindingDialog />
          <CreateSubmissionClient onCreated={handleCreated} />
        </div>
      </section>

      {submissions.length ? (
        <section className={submissionsGridClass}>
          {submissions.map((item) => (
            <SubmissionCard
              onView={setSelectedSubmission}
              key={item.id}
              submission={item}
            />
          ))}
        </section>
      ) : (
        <Card className={emptyCardClass}>
          <CardContent className={emptyCardContentClass}>
            <p className={emptyTitleClass}>暂无变更记录</p>
            <p className={emptyDescriptionClass}>
              向 GitHub 仓库推送分支或提交 PR，或点击右侧手动发起变更评估。
            </p>
          </CardContent>
        </Card>
      )}

      <SubmissionDetails
        submission={selectedSubmission}
        onClose={() => setSelectedSubmission(null)}
      />
    </main>
  );
}

export default SubmissionPageClient;
