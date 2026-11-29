import SiteNavbar from "@/components/shared/site-navbar";
import { buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { getUserInfo } from "@/lib/api/auth";
import { publicApiBaseUrl } from "@/lib/config";
import { cn } from "@/lib/utils";
import Link from "next/link";

const workflowSteps = [
  "填写并提交项目资料",
  "获取 AI 入驻评估",
  "等待团队审核结果",
];

const benefits = [
  {
    title: "结构化管理需求",
    description:
      "在统一流程中收集服务类型、项目目标、期望周期、素材准备情况与补充说明。",
  },
  {
    title: "AI 辅助快速审核",
    description:
      "提交后自动生成资料完整度、缺失项、需求摘要和下一步建议，减少人工沟通成本。",
  },
  {
    title: "审核状态清晰可追踪",
    description:
      "客户可随时查看申请状态，团队集中完成审批，无需额外的线下确认流程。",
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
              面向自动化服务团队的客户入驻平台
            </p>
            <h1 className={headingClass}>
              让每个客户项目，从清晰完整的入驻资料开始。
            </h1>
            <p className={descriptionClass}>
              在线提交项目需求，由 AI 自动评估资料完整度，再交由团队完成审核。
            </p>
          </div>

          <div className={actionsClass}>
            {user ? (
              <Link href={workspaceHref} className={primaryButtonClass}>
                进入工作台
              </Link>
            ) : (
              <a href={loginHref} className={primaryButtonClass}>
                开始入驻
              </a>
            )}

            <Link className={secondaryButtonClass} href={viewProcessHref}>
              查看流程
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
            <CardTitle>入驻流程</CardTitle>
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
