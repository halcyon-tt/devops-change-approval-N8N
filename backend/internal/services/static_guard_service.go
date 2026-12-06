package services

import (
	"backend/internal/models"
	"regexp"
	"strings"
	"time"
)

type StaticGuardResult struct {
	ForceHighRisk    bool
	ForceMissingInfo bool
	Findings         []string
}

var (
	secretPatterns = []*regexp.Regexp{
		regexp.MustCompile(`ghp_[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`),
		regexp.MustCompile(`sk-[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
		regexp.MustCompile(`-----BEGIN (?:RSA |OPENSSH |EC )?PRIVATE KEY-----`),
	}
	destructiveSQLPattern = regexp.MustCompile(`(?i)\b(DROP\s+TABLE|TRUNCATE\s+TABLE|DROP\s+DATABASE)\b`)
)

// EvaluateStaticGuardrails 对改动文件和 Diff 进行确定性安全扫描，防止 LLM 幻觉漏放高危变更。
func EvaluateStaticGuardrails(policy *models.RepoPolicy, changedFiles []string, diffSummary string) StaticGuardResult {
	var res StaticGuardResult

	// 1. 敏感目录前缀命中检查
	if policy != nil {
		for _, file := range changedFiles {
			normalized := strings.TrimPrefix(strings.TrimSpace(file), "/")
			for _, prefix := range policy.SensitivePaths {
				p := strings.TrimPrefix(strings.TrimSpace(prefix), "/")
				if p != "" && (strings.HasPrefix(normalized, p) || strings.Contains(normalized, "/"+p)) {
					res.ForceHighRisk = true
					res.Findings = append(res.Findings, "静态门禁：命中敏感目录 "+prefix+"（"+file+"）")
					break
				}
			}
		}
	}

	// 2. 硬编码密钥 / 私钥扫描
	for _, re := range secretPatterns {
		if re.MatchString(diffSummary) {
			res.ForceHighRisk = true
			res.ForceMissingInfo = true
			res.Findings = append(res.Findings, "静态门禁：Diff 中疑似包含硬编码密钥或私钥")
			break
		}
	}

	// 3. 破坏性 SQL 拦截
	if destructiveSQLPattern.MatchString(diffSummary) {
		res.ForceHighRisk = true
		res.ForceMissingInfo = true
		res.Findings = append(res.Findings, "静态门禁：检测到高危破坏性 SQL（DROP/TRUNCATE）")
	}

	return res
}

// IsInFreezeWindow 判断当前是否处于封网期（hotfix/ 分支可豁免自动检查阻塞，但仍需人工特批）。
func IsInFreezeWindow(policy *models.RepoPolicy, branchName string, now time.Time) (bool, string) {
	if policy == nil {
		return false, ""
	}
	if policy.FreezeUntil != nil && now.Before(*policy.FreezeUntil) {
		return true, "当前处于指定封网期（至 " + policy.FreezeUntil.Format("2006-01-02 15:04") + "），禁止自动放行"
	}
	if policy.FreezeFridayEvening && now.Weekday() == time.Friday && now.Hour() >= 18 {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(branchName)), "hotfix/") {
			return false, ""
		}
		return true, "当前处于周五 18:00 后封网窗口，非 hotfix 分支禁止自动放行"
	}
	return false, ""
}
