import { RiskLevel } from "@/types/submissions";
import { Badge } from "../ui/badge";

const labels: Record<RiskLevel, string> = {
  low: "低风险",
  medium: "中风险",
  high: "高风险",
};

const styles: Record<RiskLevel, string> = {
  low: "rounded-none border-emerald-200 bg-emerald-50 text-emerald-800",
  medium: "rounded-none border-amber-200 bg-amber-50 text-amber-800",
  high: "rounded-none border-red-200 bg-red-50 text-red-700",
};

export function RiskLevelBadge({ level }: { level?: RiskLevel }) {
  const safeLevel: RiskLevel = level && labels[level] ? level : "medium";
  return (
    <Badge variant="outline" className={styles[safeLevel]}>
      {labels[safeLevel]}
    </Badge>
  );
}
