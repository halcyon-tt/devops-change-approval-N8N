import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Auto-PR · 代码变更自动审查与审批平台",
  description: "连接 GitHub 与 AI 工作流，自动检查每次代码提交的风险并完成审批放行。",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="zh-CN" className="h-full antialiased">
      <body className="min-h-full flex flex-col">{children}</body>
    </html>
  );
}
