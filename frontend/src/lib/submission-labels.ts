const servicePackageLabels: Record<string, string> = {
  "Website / Landing Page": "网站 / 落地页",
  "Automation / Operations": "自动化 / 运营流程",
  "Software / App Development": "软件 / 应用开发",
  Other: "其他",
};

const assetStatusLabels: Record<string, string> = {
  Ready: "已准备",
  "Partially Ready": "部分准备",
  "Not Ready": "尚未准备",
};

export function formatServicePackage(value: string) {
  return servicePackageLabels[value] ?? value;
}

export function formatAssetStatus(value: string) {
  return assetStatusLabels[value] ?? value;
}
