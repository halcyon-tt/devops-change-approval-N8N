import { AdminStatus } from "@/types/submissions";
import { Badge } from "../ui/badge";

const labels: Record<AdminStatus, string> = {
  pending: "待审核",
  approved: "已通过",
  auto_approved: "自动放行",
  rejected: "已拒绝",
};

function AdminStatusBadge({ status }: { status: AdminStatus }) {
  if (status === "approved") {
    return (
      <Badge variant="default" className="rounded-none">
        {labels[status]}
      </Badge>
    );
  }

  if (status === "auto_approved") {
    return (
      <Badge
        variant="outline"
        className="rounded-none border-emerald-200 bg-emerald-50 text-emerald-800"
      >
        {labels[status]}
      </Badge>
    );
  }

  if (status === "rejected") {
    return (
      <Badge variant="destructive" className="rounded-none">
        {labels[status]}
      </Badge>
    );
  }

  return (
    <Badge variant="ghost" className="rounded-none">
      {labels[status] ?? status}
    </Badge>
  );
}

export default AdminStatusBadge;
