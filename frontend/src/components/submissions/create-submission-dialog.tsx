"use client";

import { cn } from "@/lib/utils";
import {
  CreateSubmissionInput,
  CreateSubmissionResponse,
} from "@/types/submissions";
import { Button, buttonVariants } from "../ui/button";
import { FormEvent, ReactNode, useState } from "react";
import { Card, CardContent, CardHeader, CardTitle } from "../ui/card";
import { Label } from "../ui/label";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { clientApiFetch } from "@/lib/api/client";

const initialForm: CreateSubmissionInput = {
  client_name: "",
  client_email: "",
  service_package: "Website / Landing Page",
  project_goal: "",
  desired_timeline: "",
  assets_provided: "Ready",
};

const serviceOptions = [
  { value: "Website / Landing Page", label: "网站 / 落地页" },
  { value: "Automation / Operations", label: "自动化 / 运营流程" },
  { value: "Software / App Development", label: "软件 / 应用开发" },
  { value: "Other", label: "其他" },
];

const assetOptions = [
  { value: "Ready", label: "已准备" },
  { value: "Partially Ready", label: "部分准备" },
  { value: "Not Ready", label: "尚未准备" },
];

const fieldClass = "grid gap-2";

const openButtonClass =
  "h-11 rounded-none px-5 text-sm font-medium shadow-none";

const overlayClass =
  "fixed inset-0 z-50 overflow-y-auto bg-foreground/10 px-4 py-8 backdrop-blur-sm";

const dialogCardClass =
  "mx-auto w-full max-w-4xl rounded-none border-border shadow-none";

const dialogHeaderClass = "border-b border-border pb-5";

const dialogTitleClass = "text-2xl font-semibold tracking-tight";

const dialogDescriptionClass = "text-sm leading-6 text-muted-foreground";

const dialogContentClass = "pt-6";

const formClass = "grid gap-5";

const formGridClass = "grid gap-5 md:grid-cols-2";

const selectClass =
  "h-11 rounded-none border border-input bg-background px-3 text-sm shadow-none focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring";

const errorMessageClass =
  "border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700";

const formActionsClass = "flex flex-wrap gap-3 border-t border-border pt-5";

const submitButtonClass =
  "h-11 rounded-none px-5 text-sm font-medium shadow-none";

const cancelButtonClass = cn(
  buttonVariants({ variant: "outline" }),
  "h-11 rounded-none border-border px-5 text-sm font-medium shadow-none",
);

function Field({ children, label }: { children: ReactNode; label: string }) {
  return (
    <section className={fieldClass}>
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
  const [isSubmitting, setIsSubmitting] = useState(false);

  function closeDialog() {
    if (isSubmitting) {
      return;
    }

    setOpen(false);
    setForm(initialForm);
  }

  function setField(name: keyof CreateSubmissionInput, value: string) {
    setForm((current) => ({
      ...current,
      [name]: value,
    }));
  }

  async function handleFormSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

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
      console.log(err);
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <>
      <Button className={openButtonClass} onClick={() => setOpen(true)}>
        新建入驻申请
      </Button>
      {open ? (
        <div className={overlayClass}>
          <Card className={dialogCardClass}>
            <CardHeader className={dialogHeaderClass}>
              <CardTitle className={dialogTitleClass}>
                提交项目入驻申请
              </CardTitle>
            </CardHeader>
            <CardContent className={dialogContentClass}>
              <form onSubmit={handleFormSubmit} className={formClass}>
                <section className={formGridClass}>
                  <Field label="客户名称">
                    <Input
                      value={form.client_name}
                      onChange={(event) =>
                        setField("client_name", event.target.value)
                      }
                      placeholder="请输入客户名称"
                      required
                    />
                  </Field>
                  <Field label="客户邮箱">
                    <Input
                      value={form.client_email}
                      onChange={(event) =>
                        setField("client_email", event.target.value)
                      }
                      placeholder="name@example.com"
                      required
                    />
                  </Field>
                  <Field label="服务类型">
                    <select
                      className={selectClass}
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
                  <Field label="期望周期">
                    <Input
                      value={form.desired_timeline}
                      onChange={(event) =>
                        setField("desired_timeline", event.target.value)
                      }
                      placeholder="例如：4 周"
                      required
                    />
                  </Field>
                  <Field label="素材准备情况">
                    <select
                      className={selectClass}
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
                </section>
                <Field label="项目目标">
                  <Textarea
                    rows={5}
                    value={form.project_goal}
                    onChange={(event) =>
                      setField("project_goal", event.target.value)
                    }
                    placeholder="请简要描述项目目标、预期成果和关键要求"
                    required
                  />
                </Field>
                <section className={formActionsClass}>
                  <Button
                    className={submitButtonClass}
                    disabled={isSubmitting}
                    type="submit"
                  >
                    {isSubmitting ? "AI 正在评估资料..." : "提交申请"}
                  </Button>
                  <Button
                    className={submitButtonClass}
                    type="button"
                    variant="destructive"
                    onClick={closeDialog}
                  >
                    取消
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
