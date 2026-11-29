import { ReadinessStatus } from "@/types/submissions";
import { Badge } from "../ui/badge";

const labels: Record<ReadinessStatus, string> = {
  ready: "资料完整",
  missing_info: "资料待补充",
};

export function ReadinessBadge({ status }: { status: ReadinessStatus }) {
  if (status === "ready") {
    return <Badge variant="default">{labels[status]}</Badge>;
  }

  return <Badge variant="destructive">{labels[status]}</Badge>;
}
