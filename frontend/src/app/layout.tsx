import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "N8N 客户入驻中心",
  description: "面向自动化服务客户的项目入驻、AI 评估与审核平台。",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="zh-CN" className="h-full antialiased">
      <body className="min-h-full flex flex-col">{children}</body>
    </html>
  );
}
