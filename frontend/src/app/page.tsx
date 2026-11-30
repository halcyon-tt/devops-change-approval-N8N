import SiteNavbar from "@/components/shared/site-navbar";
import { buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { getUserInfo } from "@/lib/api/auth";
import { publicApiBaseUrl } from "@/lib/config";
import { cn } from "@/lib/utils";
import Link from "next/link";

const workflowSteps = [
  "推送分支或发起 PR，自动捕获提交记录",
  "AI 自动读取代码 Diff，判断合规性与风险等级",
  "低风险自动放行，高风险转交负责人审批",
];

const benefits = [
  {
    title: "推代码即触发",
    description:
      "绑定 GitHub 仓库后，每次 git push 或提 PR 都会自动生成记录，无需手动填表。",
  },
  {
    title: "AI 读懂真实改动",
    description:
      "自动拉取本次修改的文件清单与代码 Diff，快速识别数据库变更、密钥泄露或说明缺失。",
  },
  {
    title: "分级自动放行",
    description:
      "文档、文案等低风险提交自动通过；涉及核心逻辑或高风险改动时，才需要负责人人工审批。",
  },
];

const mainClass =
  "mx-auto grid max-w-7xl gap-10 px-6 py-14 lg:grid-cols-[1.15fr_0.85fr] lg:items-start";

const heroSectionClass = "grid gap-8";

const heroContentClass = "grid gap-5";

const eyebrowClass =
  "text-sm font-semibold uppercase tracking-[0.2em] text-muted-foreground";

const headingClass =
  "max-w-4xl text-5xl font-semibold leading-tight tracking-tight sm:text-6xl";

const descriptionClass = "max-w-3xl text-lg leading-8 text-muted-foreground";

const actionsClass = "flex flex-wrap gap-3";

const primaryButtonClass = cn(
  buttonVariants({ variant: "default", size: "lg" }),
  "h-12 rounded-none px-6 text-base font-medium shadow-none",
);

const secondaryButtonClass = cn(
  buttonVariants({ variant: "outline", size: "lg" }),
  "h-12 rounded-none border-border px-6 text-base font-medium shadow-none",
);

const benefitsGridClass = "grid gap-4 sm:grid-cols-3";

const benefitTitleClass = "text-lg";

const benefitDescriptionClass = "text-base leading-7 text-muted-foreground";

const workflowContentClass = "grid gap-5";

const workflowItemClass = "flex gap-4";

const workflowNumberClass =
  "flex h-9 w-9 shrink-0 items-center justify-center border border-border bg-card text-sm font-semibold";

const workflowTextClass = "grid gap-1";

const workflowTitleClass = "font-medium text-foreground";

const workflowDescriptionClass = "text-sm leading-6 text-muted-foreground";

export default async function Home() {
  const user = await getUserInfo();
  const workspaceHref = user?.role === "admin" ? "/admin" : "/submissions";
  const loginHref = `${publicApiBaseUrl}/auth/github`;
  const viewProcessHref = user ? workspaceHref : "/";

  return (
    <>
      {/* navbar */}
      <SiteNavbar user={user} />
      <main className={mainClass}>
        <section className={heroSectionClass}>
          <div className={heroContentClass}>
            <p className={eyebrowClass}>
              AUTO-PR · 代码变更自动审查与审批
            </p>
            <h1 className={headingClass}>
              每次 git push，自动帮你把关代码风险。
            </h1>
            <p className={descriptionClass}>
              推送分支或提交 PR 后，自动拉取代码改动并由 AI 评估风险：低风险直接自动放行，高风险交由负责人审批。
            </p>
          </div>

          <div className={actionsClass}>
            {user ? (
              <Link href={workspaceHref} className={primaryButtonClass}>
                进入我的工作台
              </Link>
            ) : (
              <a href={loginHref} className={primaryButtonClass}>
                使用 GitHub 登录
              </a>
            )}

            <Link className={secondaryButtonClass} href={viewProcessHref}>
              查看提交记录
            </Link>
          </div>

          <div className={benefitsGridClass}>
            {benefits.map((benefit) => (
              <Card key={benefit.title}>
                <CardHeader>
                  <CardTitle className={benefitTitleClass}>
                    {benefit.title}
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <p className={benefitDescriptionClass}>
                    {benefit.description}
                  </p>
                </CardContent>
              </Card>
            ))}
          </div>
        </section>

        <Card>
          <CardHeader>
            <CardTitle>工作流程</CardTitle>
          </CardHeader>
          <CardContent className={workflowContentClass}>
            {workflowSteps.map((step, index) => (
              <div key={step} className={workflowItemClass}>
                <span className={workflowNumberClass}>{index + 1}</span>

                <div className={workflowTextClass}>
                  <p className={workflowTitleClass}>{step}</p>
                </div>
              </div>
            ))}
          </CardContent>
        </Card>
      </main>
    </>
  );
}
