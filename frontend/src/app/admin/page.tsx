import SiteNavbar from "@/components/shared/site-navbar";
import AdminSubmissionsClient from "@/components/submissions/admin-submissions-client";
import { requireUser } from "@/lib/api/auth";
import { serverApifetch } from "@/lib/api/server";
import { PoliciesResponse, SubmissionsResponse } from "@/types/submissions";

async function AdminPage() {
  const user = await requireUser(["admin"]);

  const [submissionsRes, policiesRes] = await Promise.all([
    serverApifetch<SubmissionsResponse>("/admin/submissions"),
    serverApifetch<PoliciesResponse>("/admin/policies"),
  ]);

  return (
    <>
      <SiteNavbar user={user} />
      <AdminSubmissionsClient
        initialSubmissions={submissionsRes?.submissions ?? []}
        initialPolicies={policiesRes?.policies ?? []}
      />
    </>
  );
}
export default AdminPage;
