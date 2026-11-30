import { ReadinessStatus } from "@/types/submissions";
import { Badge } from "../ui/badge";

const labels: Record<ReadinessStatus, string> = {
  analyzing: "AI 评估中",
  ready: "合规就绪",
  missing_info: "待补充项",
  failed: "评估失败",
};

export function ReadinessBadge({ status }: { status: ReadinessStatus }) {
  if (status === "ready") {
    return (
      <Badge variant="default" className="rounded-none">
        {labels[status]}
      </Badge>
    );
  }

  if (status === "analyzing") {
    return (
      <Badge
        variant="outline"
        className="rounded-none border-blue-200 bg-blue-50 text-blue-800"
      >
        {labels[status]}
      </Badge>
    );
  }

  return (
    <Badge variant="destructive" className="rounded-none">
      {labels[status] ?? status}
    </Badge>
  );
}
