"use client";

import { cn } from "@/lib/utils";
import {
  CreateSubmissionInput,
  CreateSubmissionResponse,
} from "@/types/submissions";
import { Button, buttonVariants } from "../ui/button";
import { FormEvent, ReactNode, useEffect, useState } from "react";
import { Card, CardContent, CardHeader, CardTitle } from "../ui/card";
import { Label } from "../ui/label";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { clientApiFetch } from "@/lib/api/client";
import { AuthMeResponse } from "@/types/auth";

const initialForm: CreateSubmissionInput = {
  client_name: "",
  client_email: "",
  service_package: "Automation / Operations",
  project_goal: "",
  desired_timeline: "immediate",
  assets_provided: "Ready",
};

const scenarioPresets: Array<{
  id: string;
  label: string;
  desc: string;
  service_package: string;
  desired_timeline: string;
  template: string;
}> = [
  {
    id: "sql",
    label: "SQL 数据订正",
    desc: "线上库手动 SQL 变更",
    service_package: "Automation / Operations",
    desired_timeline: "今日窗口期执行",
    template:
      "【变更对象】生产库 / 表名：\n【执行 SQL】\n【影响行数与范围】\n【回滚方案与备份确认】已确认备份 / 回滚 SQL 如下：",
  },
  {
    id: "config",
    label: "线上配置变更",
    desc: "云控制台 / Redis / 开关调整",
    service_package: "Automation / Operations",
    desired_timeline: "1 小时内",
    template:
      "【变更系统】K8s / 云控制台 / 环境变量：\n【变更前后对比】\n【影响面评估与回滚方式】",
  },
  {
    id: "hotfix",
    label: "紧急 Hotfix",
    desc: "线上故障紧急止血",
    service_package: "Software / App Development",
    desired_timeline: "立即执行",
    template:
      "【故障现象】\n【止血/修复措施】\n【验证结果与后续补测计划】",
  },
  {
    id: "rfc",
    label: "变更前预审 (RFC)",
    desc: "高危改动前方案评估",
    service_package: "Other",
    desired_timeline: "本周内排期",
    template:
      "【方案背景】\n【涉及核心模块/数据库迁移】\n【灰度发布与降级预案】",
  },
];

const serviceOptions = [
  { value: "Automation / Operations", label: "运维 / SQL / 配置变更" },
  { value: "Software / App Development", label: "应用代码 / Hotfix" },
  { value: "Website / Landing Page", label: "前端 / 静态资源" },
  { value: "Other", label: "架构方案 / RFC 预审" },
];

const assetOptions = [
  { value: "Ready", label: "已完备（含回滚方案与验证）" },
  { value: "Partially Ready", label: "部分就绪（待补充验证）" },
  { value: "Not Ready", label: "仅预审草案" },
];

function Field({ children, label }: { children: ReactNode; label: string }) {
  return (
    <section className="grid gap-2">
      <Label>{label}</Label>
      {children}
    </section>
  );
}

function CreateSubmissionClient({
  onCreated,
}: {
  onCreated: (payload: CreateSubmissionResponse) => void;
}) {
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState<CreateSubmissionInput>(initialForm);
  const [activePreset, setActivePreset] = useState<string>("");
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    clientApiFetch<AuthMeResponse>("/auth/me")
      .then((res) => {
        if (!res?.user) return;
        const fallbackEmail =
          res.user.email ||
          `${res.user.name || "dev"}@users.noreply.github.com`;
        setForm((current) => ({
          ...current,
          client_name: current.client_name || res.user.name || "developer",
          client_email: current.client_email || fallbackEmail,
        }));
      })
      .catch(() => {
        // 忽略拉取失败，用户可手动展开填写
      });
  }, [open]);

  function closeDialog() {
    if (isSubmitting) return;
    setOpen(false);
    setForm(initialForm);
    setActivePreset("");
    setShowAdvanced(false);
    setError("");
  }

  function setField(name: keyof CreateSubmissionInput, value: string) {
    setForm((current) => ({
      ...current,
      [name]: value,
    }));
  }

  function applyPreset(preset: (typeof scenarioPresets)[number]) {
    setActivePreset(preset.id);
    setForm((current) => ({
      ...current,
      service_package: preset.service_package,
      desired_timeline: preset.desired_timeline,
      project_goal: preset.template,
    }));
  }

  async function handleFormSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");

    try {
      setIsSubmitting(true);
      const response = await clientApiFetch<CreateSubmissionResponse>(
        "/submissions/",
        {
          method: "POST",
          body: JSON.stringify(form),
        },
      );

      onCreated(response);
      closeDialog();
    } catch (err) {
      setError(err instanceof Error ? err.message : "提交评估失败，请检查输入");
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <>
      <Button
        className="h-11 rounded-none px-5 text-sm font-medium shadow-none"
        onClick={() => setOpen(true)}
      >
        手动发起变更评估
      </Button>
      {open ? (
        <div className="fixed inset-0 z-50 overflow-y-auto bg-foreground/10 px-4 py-8 backdrop-blur-sm">
          <Card className="mx-auto w-full max-w-3xl rounded-none border-border shadow-none">
            <CardHeader className="border-b border-border pb-4">
              <CardTitle className="text-xl font-semibold tracking-tight">
                非代码 / 紧急变更合规评估
              </CardTitle>
              <p className="text-xs leading-5 text-muted-foreground">
                常规代码改动通过 GitHub Push / PR 自动触发，无需填表；仅 SQL 订正、配置调整或方案预审需在此提交。
              </p>
            </CardHeader>
            <CardContent className="pt-5">
              <form onSubmit={handleFormSubmit} className="grid gap-4">
                <div className="grid gap-2">
                  <Label>选择快捷场景模板（一键预填）</Label>
                  <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
                    {scenarioPresets.map((preset) => (
                      <button
                        key={preset.id}
                        type="button"
                        onClick={() => applyPreset(preset)}
                        className={cn(
                          "border p-2.5 text-left transition-colors",
                          activePreset === preset.id
                            ? "border-foreground bg-muted font-medium"
                            : "border-border hover:bg-muted/40",
                        )}
                      >
                        <div className="text-xs font-medium text-foreground">
                          {preset.label}
                        </div>
                        <div className="mt-0.5 text-[11px] text-muted-foreground">
                          {preset.desc}
                        </div>
                      </button>
                    ))}
                  </div>
                </div>

                <div className="grid gap-4 md:grid-cols-2">
                  <Field label="变更类型">
                    <select
                      className="h-10 rounded-none border border-input bg-background px-3 text-sm shadow-none focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                      value={form.service_package}
                      onChange={(event) =>
                        setField("service_package", event.target.value)
                      }
                    >
                      {serviceOptions.map((option) => (
                        <option key={option.value} value={option.value}>
                          {option.label}
                        </option>
                      ))}
                    </select>
                  </Field>
                  <Field label="期望执行窗口">
                    <Input
                      className="h-10 rounded-none shadow-none"
                      value={form.desired_timeline}
                      onChange={(event) =>
                        setField("desired_timeline", event.target.value)
                      }
                      placeholder="例如：immediate / 今日 20:00"
                      required
                    />
                  </Field>
                </div>

                <Field label="变更内容与回滚说明">
                  <Textarea
                    rows={6}
                    className="rounded-none font-mono text-xs shadow-none"
                    value={form.project_goal}
                    onChange={(event) =>
                      setField("project_goal", event.target.value)
                    }
                    placeholder="请描述具体变更操作、影响范围与回滚方案（可先点上方模板自动生成结构）"
                    required
                  />
                </Field>

                <div className="border border-border bg-muted/20">
                  <button
                    type="button"
                    onClick={() => setShowAdvanced((v) => !v)}
                    className="flex w-full items-center justify-between px-3 py-2 text-xs text-muted-foreground hover:text-foreground"
                  >
                    <span>
                      更多可选信息（已自动带出提交人：{form.client_name || "待加载"}）
                    </span>
                    <span>{showAdvanced ? "收起 ▲" : "展开 ▼"}</span>
                  </button>
                  {showAdvanced && (
                    <div className="grid gap-4 border-t border-border p-3 md:grid-cols-3">
                      <Field label="提交人">
                        <Input
                          className="h-9 rounded-none shadow-none"
                          value={form.client_name}
                          onChange={(event) =>
                            setField("client_name", event.target.value)
                          }
                          required
                        />
                      </Field>
                      <Field label="联系邮箱">
                        <Input
                          className="h-9 rounded-none shadow-none"
                          value={form.client_email}
                          onChange={(event) =>
                            setField("client_email", event.target.value)
                          }
                          required
                        />
                      </Field>
                      <Field label="预案完备度">
                        <select
                          className="h-9 rounded-none border border-input bg-background px-2 text-xs shadow-none"
                          value={form.assets_provided}
                          onChange={(event) =>
                            setField("assets_provided", event.target.value)
                          }
                        >
                          {assetOptions.map((option) => (
                            <option key={option.value} value={option.value}>
                              {option.label}
                            </option>
                          ))}
                        </select>
                      </Field>
                    </div>
                  )}
                </div>

                {error && (
                  <p className="border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700">
                    {error}
                  </p>
                )}

                <section className="flex flex-wrap justify-end gap-3 border-t border-border pt-4">
                  <Button
                    className={cn(
                      buttonVariants({ variant: "outline" }),
                      "h-10 rounded-none border-border px-4 text-sm font-medium shadow-none",
                    )}
                    type="button"
                    onClick={closeDialog}
                  >
                    取消
                  </Button>
                  <Button
                    className="h-10 rounded-none px-5 text-sm font-medium shadow-none"
                    disabled={isSubmitting}
                    type="submit"
                  >
                    {isSubmitting ? "AI 正在评估风险..." : "提交评估"}
                  </Button>
                </section>
              </form>
            </CardContent>
          </Card>
        </div>
      ) : null}
    </>
  );
}

export default CreateSubmissionClient;
