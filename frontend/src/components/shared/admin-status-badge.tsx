import { AdminStatus } from "@/types/submissions";
import { Badge } from "../ui/badge";

const labels: Record<AdminStatus, string> = {
  pending: "待审核",
  approved: "已通过",
  rejected: "已拒绝",
};

function AdminStatusBadge({ status }: { status: AdminStatus }) {
  if (status === "approved") {
    return <Badge variant="default">{labels[status]}</Badge>;
  }

  if (status === "rejected") {
    return <Badge variant="destructive">{labels[status]}</Badge>;
  }

  return <Badge variant="ghost">{labels[status]}</Badge>;
}

export default AdminStatusBadge;
