"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { SubmissionFileItem, SubmissionFilesResponse } from "@/types/submissions";
import { clientApiFetch } from "@/lib/api/client";
import { Input } from "../ui/input";
import { Button } from "../ui/button";

function parseLegacyDiffSummary(diffSummary: string): SubmissionFileItem[] {
  if (!diffSummary.trim()) return [];
  const sections = diffSummary.split(/\n(?=File: )/);
  return sections
    .map((sec, idx) => {
      const lines = sec.split("\n");
      const firstLine = lines[0] ?? "";
      const path = firstLine.startsWith("File: ")
        ? firstLine.replace("File: ", "").trim()
        : `diff-part-${idx + 1}`;
      const patch = firstLine.startsWith("File: ")
        ? lines.slice(1).join("\n").trim()
        : sec.trim();
      return {
        id: `legacy-${idx}`,
        submission_id: "",
        path,
        previous_path: "",
        status: "modified",
        additions: 0,
        deletions: 0,
        patch,
        truncated_reason: patch ? "" : "binary_or_empty",
        is_sensitive: false,
        created_at: "",
      };
    })
    .filter((item) => item.path);
}

const statusLabelMap: Record<string, { text: string; cls: string }> = {
  added: { text: "A", cls: "border-emerald-300 bg-emerald-50 text-emerald-700" },
  modified: { text: "M", cls: "border-amber-300 bg-amber-50 text-amber-800" },
  deleted: { text: "D", cls: "border-red-300 bg-red-50 text-red-700" },
  renamed: { text: "R", cls: "border-blue-300 bg-blue-50 text-blue-700" },
  copied: { text: "C", cls: "border-purple-300 bg-purple-50 text-purple-700" },
};

const truncatedReasonText: Record<string, string> = {
  ignored_lock_or_generated:
    "已自动过滤 lockfile / 静态资源 / 压缩产物的 Diff 正文（保留变更记录以节省存储与审查 Token）。",
  patch_too_large: "单文件 Diff 超过 16KB，已做截断展示。",
  binary_or_empty: "该文件为二进制文件或无文本 Diff 内容。",
};

function FileDiffViewer({
  submissionId,
  fallbackDiffSummary,
  changedFiles,
  prUrl,
}: {
  submissionId: string;
  fallbackDiffSummary: string;
  changedFiles: string[];
  prUrl?: string;
}) {
  const [files, setFiles] = useState<SubmissionFileItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [fullscreen, setFullscreen] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [onlySensitive, setOnlySensitive] = useState(false);
  const [selectedPath, setSelectedPath] = useState<string>("");

  const loadFiles = useCallback(
    async (refresh = false) => {
      if (refresh) {
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      try {
        const query = refresh ? "?refresh=1" : "";
        const res = await clientApiFetch<SubmissionFilesResponse>(
          `/submissions/${submissionId}/files${query}`,
        );
        const loaded = res.files ?? [];
        if (loaded.length > 0) {
          setFiles(loaded);
          setSelectedPath((prev) =>
            loaded.some((item) => item.path === prev) ? prev : loaded[0].path,
          );
          return;
        }
        const legacy = parseLegacyDiffSummary(fallbackDiffSummary);
        if (legacy.length > 0) {
          setFiles(legacy);
          setSelectedPath(legacy[0].path);
        } else {
          const fromPaths = changedFiles.map((p, idx) => ({
            id: `path-${idx}`,
            submission_id: submissionId,
            path: p,
            previous_path: "",
            status: "modified",
            additions: 0,
            deletions: 0,
            patch: "",
            truncated_reason: "binary_or_empty",
            is_sensitive: false,
            created_at: "",
          }));
          setFiles(fromPaths);
          if (fromPaths.length > 0) setSelectedPath(fromPaths[0].path);
        }
      } catch {
        const legacy = parseLegacyDiffSummary(fallbackDiffSummary);
        setFiles(legacy);
        if (legacy.length > 0) setSelectedPath(legacy[0].path);
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [submissionId, fallbackDiffSummary, changedFiles],
  );

  useEffect(() => {
    void loadFiles(false);
  }, [loadFiles]);

  const filteredFiles = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return files.filter((f) => {
      if (onlySensitive && !f.is_sensitive) return false;
      if (!q) return true;
      return (
        f.path.toLowerCase().includes(q) ||
        (f.previous_path && f.previous_path.toLowerCase().includes(q))
      );
    });
  }, [files, searchQuery, onlySensitive]);

  const activeFile = useMemo(() => {
    return (
      filteredFiles.find((f) => f.path === selectedPath) ??
      filteredFiles[0] ??
      null
    );
  }, [filteredFiles, selectedPath]);

  const sensitiveCount = useMemo(
    () => files.filter((f) => f.is_sensitive).length,
    [files],
  );

  if (loading) {
    return (
      <div className="border border-border bg-muted/30 p-4 text-sm text-muted-foreground">
        正在从 GitHub 同步文件级 Diff...
      </div>
    );
  }

  if (files.length === 0) {
    return (
      <div className="border border-border bg-muted/30 p-4 text-sm text-muted-foreground">
        暂无文件变更详情
      </div>
    );
  }

  const viewerContent = (
    <div
      className={
        fullscreen
          ? "fixed inset-4 z-[60] flex flex-col gap-3 border border-border bg-background p-4 shadow-xl"
          : "grid gap-3"
      }
    >
      <div className="flex flex-col gap-2 md:flex-row md:items-center md:justify-between">
        <div className="flex flex-1 flex-wrap items-center gap-2">
          <Input
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder={`搜索改动文件（共 ${files.length} 个文件）...`}
            className="h-9 min-w-52 flex-1 rounded-none shadow-none"
          />
          {sensitiveCount > 0 && (
            <Button
              type="button"
              variant={onlySensitive ? "default" : "outline"}
              className="h-9 shrink-0 rounded-none px-3 text-xs shadow-none"
              onClick={() => setOnlySensitive((prev) => !prev)}
            >
              仅看高危 ({sensitiveCount})
            </Button>
          )}
          <Button
            type="button"
            variant="outline"
            disabled={refreshing}
            className="h-9 shrink-0 rounded-none px-3 text-xs shadow-none"
            onClick={() => void loadFiles(true)}
          >
            {refreshing ? "同步中..." : "刷新 GitHub Diff"}
          </Button>
          <Button
            type="button"
            variant="outline"
            className="h-9 shrink-0 rounded-none px-3 text-xs shadow-none"
            onClick={() => setFullscreen((prev) => !prev)}
          >
            {fullscreen ? "退出全屏" : "全屏查看"}
          </Button>
        </div>
        {prUrl && (
          <a
            href={prUrl}
            target="_blank"
            rel="noreferrer"
            className="shrink-0 text-xs underline underline-offset-4 hover:text-muted-foreground"
          >
            在 GitHub 中查看 ↗
          </a>
        )}
      </div>

      <div
        className={`grid border border-border lg:grid-cols-[300px_1fr] ${
          fullscreen ? "min-h-0 flex-1" : ""
        }`}
      >
        <div
          className={`overflow-y-auto border-b border-border bg-muted/20 lg:border-b-0 lg:border-r ${
            fullscreen ? "h-full" : "max-h-96"
          }`}
        >
          {filteredFiles.length ? (
            filteredFiles.map((f) => {
              const badge = statusLabelMap[f.status] ?? statusLabelMap.modified;
              const isSelected = activeFile?.path === f.path;
              return (
                <button
                  key={f.id || f.path}
                  type="button"
                  onClick={() => setSelectedPath(f.path)}
                  className={`flex w-full items-start justify-between gap-2 border-b border-border px-3 py-2.5 text-left text-xs transition-colors last:border-b-0 ${
                    isSelected ? "bg-muted font-medium" : "hover:bg-muted/50"
                  }`}
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span
                        className={`inline-flex h-4 w-4 shrink-0 items-center justify-center border font-mono text-[10px] ${badge.cls}`}
                      >
                        {badge.text}
                      </span>
                      <span
                        className="truncate font-mono text-foreground"
                        title={f.path}
                      >
                        {f.path}
                      </span>
                    </div>
                    {f.status === "renamed" && f.previous_path && (
                      <p className="mt-0.5 truncate pl-5 font-mono text-[10px] text-muted-foreground">
                        ← {f.previous_path}
                      </p>
                    )}
                    {f.is_sensitive && (
                      <span className="mt-1 inline-block border border-red-200 bg-red-50 px-1.5 py-0.5 text-[10px] text-red-700">
                        敏感路径
                      </span>
                    )}
                  </div>
                  {(f.additions > 0 || f.deletions > 0) && (
                    <span className="shrink-0 font-mono text-[10px]">
                      <span className="text-emerald-700">+{f.additions}</span>{" "}
                      <span className="text-red-600">-{f.deletions}</span>
                    </span>
                  )}
                </button>
              );
            })
          ) : (
            <p className="p-4 text-xs text-muted-foreground">没有匹配的文件</p>
          )}
        </div>

        <div
          className={`overflow-auto bg-background p-4 font-mono text-xs leading-5 ${
            fullscreen ? "h-full" : "max-h-96"
          }`}
        >
          {activeFile ? (
            <>
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2 border-b border-border pb-2">
                <span className="break-all font-semibold text-foreground">
                  {activeFile.status === "renamed" && activeFile.previous_path
                    ? `${activeFile.previous_path} → ${activeFile.path}`
                    : activeFile.path}
                </span>
                {(activeFile.additions > 0 || activeFile.deletions > 0) && (
                  <span className="text-[11px]">
                    <span className="text-emerald-700">
                      +{activeFile.additions}
                    </span>{" "}
                    <span className="text-red-600">
                      -{activeFile.deletions}
                    </span>
                  </span>
                )}
              </div>

              {activeFile.truncated_reason && (
                <div className="mb-3 border border-amber-200 bg-amber-50 px-3 py-2 font-sans text-xs text-amber-800">
                  {truncatedReasonText[activeFile.truncated_reason] ||
                    activeFile.truncated_reason}
                </div>
              )}

              {activeFile.patch ? (
                activeFile.patch.split("\n").map((line, idx) => {
                  const lineClass =
                    line.startsWith("+") && !line.startsWith("+++")
                      ? "bg-emerald-50 text-emerald-800"
                      : line.startsWith("-") && !line.startsWith("---")
                        ? "bg-red-50 text-red-700"
                        : line.startsWith("@@")
                          ? "bg-blue-50/70 text-blue-700"
                          : "text-muted-foreground";
                  return (
                    <div
                      key={idx}
                      className={`flex whitespace-pre ${lineClass}`}
                    >
                      <span className="mr-3 inline-block w-7 shrink-0 select-none text-right text-[10px] text-muted-foreground/60">
                        {idx + 1}
                      </span>
                      <span>{line || " "}</span>
                    </div>
                  );
                })
              ) : (
                <p className="font-sans text-xs text-muted-foreground">
                  无文本 Diff 可预览。
                </p>
              )}
            </>
          ) : (
            <p className="font-sans text-xs text-muted-foreground">
              请从左侧选择一个文件查看改动详情。
            </p>
          )}
        </div>
      </div>
    </div>
  );

  return viewerContent;
}

export default FileDiffViewer;
