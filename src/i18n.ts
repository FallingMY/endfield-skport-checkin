export type Locale = "zh_Hans" | "en_US";
export type LanguagePref = "system" | "zh_Hans" | "en_US";

export interface Messages {
  // Brand & window titles
  appTitleZhOrMain: string;
  toastTitle: string;
  toastTitleError: string;
  modeMockPrefix: string;

  // Aria / tooltips
  ariaOpenConfig: string;
  ariaCloseExit: string;
  ariaCloseCard: string;
  ariaTabsNav: string;
  ariaDelayProgress: string;
  ariaDecrease: string;
  ariaIncrease: string;
  ariaSignedNotify: string;
  ariaLanguage: string;
  ariaProxyMode: string;
  ariaServer: string;

  // Tabs
  tabStatus: string;
  tabConfig: string;
  tabLogs: string;

  // Auth badges
  authChecking: string;
  authValid: string;
  authRefreshed: string;
  authExpired: string;
  authError: string;
  authUnbound: string;
  authUnknown: string;

  // Servers
  serverAsia: string;
  serverAmericasEurope: string;

  // Toast states
  microDailyCheckin: string;
  toastNoCredsTitle: string;
  toastNoCredsDesc: string;
  btnLater: string;
  btnGoConfig: string;
  toastExpiredTitle: string;
  toastQueryFailedTitle: string;
  btnClose: string;
  btnUpdateCreds: string;
  btnOpenPanel: string;
  toastAutoExit3s: string;
  toastAutoClose3s: string;
  toastAlreadySignedTitle: string;
  toastAlreadySignedAutostartDesc: string;
  toastAlreadySignedPanelDesc: string;
  toastHoverHint: string;
  toastPausedHint: string;
  toastPausedVal: (sec: string) => string;
  toastUnsignedTitle: string;
  toastUnsignedDesc: string;
  btnSkip: string;
  btnCheckInNow: string;
  btnCheckingIn: string;
  toastPreparing: string;
  toastConnecting: string;
  toastSyncing: string;
  toastNoResponse: string;
  toastWillExit: string;
  toastWillClose: string;
  toastSignInDoneTitle: string;
  toastSignInDoneFallbackDesc: string;
  toastSignInFailedTitle: string;

  // Panel — Status tab
  hintToastRunning: string;
  hintCacheHit: (exp: string) => string;
  hintCacheUntil: (exp: string) => string;
  hintEphemeral: string;
  statusCheckingTitle: string;
  statusCheckingDesc: string;
  statusNoCredsTitle: string;
  statusNoCredsDesc: string;
  statusExpiredFallback: string;
  statusQueryFailedTitle: string;
  statusSignedCachedDesc: (exp: string) => string;
  statusSignedDoneDesc: string;
  statusUnsignedDesc: string;
  statusWaitingTitle: string;
  statusWaitingDesc: string;
  statRoleLabel: string;
  statRoleUnbound: string;
  btnRefresh: string;
  btnRefreshing: string;
  btnCardCheckingIn: string;
  errLaunchToast: string;

  // Panel — Config tab
  loginBoxTitle: string;
  loginBoxDesc: string;
  btnOpenOfficialLogin: string;
  btnWaitingLogin: string;
  btnClearSession: string;
  roleDefaultName: string;
  btnPickRole: string;
  encNote: (mode: string, bound: string) => string;
  boundNone: string;
  fieldLanguage: string;
  langSystem: string;
  langZh: string;
  langEn: string;
  fieldProxy: string;
  proxySystem: string;
  proxyManual: string;
  proxyDirect: string;
  btnDetectProxy: string;
  btnDetectingProxy: string;
  placeholderProxyUrl: string;
  fieldDelay: string;
  fieldDelayUnit: string;
  fieldSignedNotify: string;
  notifyPopup: string;
  notifyNative: string;
  notifySilent: string;
  switchAutostartTitle: string;
  switchAutostartSub: string;
  manualToggleLabel: string;
  fieldCurrentPrefix: string;
  placeholderKeepCurrent: string;
  fieldGameId: string;
  placeholderGameId: string;
  fieldServer: string;
  btnFetchRoles: string;
  btnSaveManualCreds: string;

  // Config feedback messages
  msgOpeningLogin: string;
  msgOpenLoginFailed: string;
  msgSessionCleared: string;
  msgClearSessionFailed: string;
  msgBindingRole: (name: string) => string;
  msgRoleBound: string;
  msgRoleBindFailed: string;
  msgFetchingRoles: string;
  msgNoRolesFound: string;
  msgRoleAutoFilled: (name: string, server: string) => string;
  msgMultiRolesFound: (count: number) => string;
  msgSavingConfig: string;
  msgSavedFallback: string;
  msgPrefSaved: string;

  // Panel — About & collapsible logs tab
  aboutTagline: string;
  aboutGithub: string;
  aboutIssues: string;
  aboutReleases: string;
  aboutLicense: string;
  aboutDisclaimer: string;
  aboutLogsToggle: string;
  logsRefresh: string;
  logsEmpty: string;
  logsPathLabel: string;
}

const zhHans: Messages = {
  appTitleZhOrMain: "终末地每日签到",
  toastTitle: "终末地每日签到",
  toastTitleError: "签到状态异常",
  modeMockPrefix: "演练",

  ariaOpenConfig: "打开配置页面",
  ariaCloseExit: "关闭并退出",
  ariaCloseCard: "关闭卡片",
  ariaTabsNav: "功能分区",
  ariaDelayProgress: "自动签到倒计时",
  ariaDecrease: "减少",
  ariaIncrease: "增加",
  ariaSignedNotify: "已签到提示方式",
  ariaLanguage: "界面语言",
  ariaProxyMode: "网络代理模式",
  ariaServer: "服务器",

  tabStatus: "今日签到",
  tabConfig: "凭据设置",
  tabLogs: "关于",

  authChecking: "校验中",
  authValid: "令牌有效",
  authRefreshed: "令牌已自动续期",
  authExpired: "令牌已过期",
  authError: "状态异常",
  authUnbound: "未绑定凭据",
  authUnknown: "待校验",

  serverAsia: "亚洲服",
  serverAmericasEurope: "欧美服",

  microDailyCheckin: "// 每日签到",
  toastNoCredsTitle: "尚未配置 SKPORT 凭据",
  toastNoCredsDesc: "请登录获取凭据并绑定角色，以启用每日开机自动签到。",
  btnLater: "稍后",
  btnGoConfig: "前往配置",
  toastExpiredTitle: "SKPORT 凭据已过期",
  toastQueryFailedTitle: "签到状态查询失败",
  btnClose: "关闭",
  btnUpdateCreds: "更新凭据",
  btnOpenPanel: "打开面板",
  toastAutoExit3s: "3 秒后自动退出",
  toastAutoClose3s: "3 秒后自动关闭",
  toastAlreadySignedTitle: "今日已完成签到",
  toastAlreadySignedAutostartDesc: "签到记录已同步，进程即将自动结束。",
  toastAlreadySignedPanelDesc: "签到状态与奖励已同步至配置界面。",
  toastHoverHint: "悬停可暂停倒计时",
  toastPausedHint: "倒计时已暂停",
  toastPausedVal: (sec) => `暂停 ${sec}s`,
  toastUnsignedTitle: "今日尚未签到",
  toastUnsignedDesc: "倒计时结束后将自动执行终末地 SKPORT 每日签到，完成后自动退出。",
  btnSkip: "跳过",
  btnCheckInNow: "立即签到",
  btnCheckingIn: "签到中",
  toastPreparing: "准备执行签到...",
  toastConnecting: "正在连接 SKPORT...",
  toastSyncing: "同步中",
  toastNoResponse: "未收到签到响应",
  toastWillExit: "即将自动退出",
  toastWillClose: "即将自动关闭",
  toastSignInDoneTitle: "每日签到完成",
  toastSignInDoneFallbackDesc: "签到奖励已发放到游戏邮箱。",
  toastSignInFailedTitle: "签到执行失败",

  hintToastRunning: "已在左下角卡片执行签到，结果将自动同步",
  hintCacheHit: (exp) => `命中 5 分钟缓存 · ${exp} 后重查`,
  hintCacheUntil: (exp) => `状态缓存至 ${exp}`,
  hintEphemeral: "关闭窗口即退出，不驻留后台",
  statusCheckingTitle: "正在校验凭据并查询状态",
  statusCheckingDesc: "执行只读查询，不消耗今日签到次数。",
  statusNoCredsTitle: "尚未配置凭据",
  statusNoCredsDesc: "请先切换到「凭据设置」登录 SKPORT 账号或手动填写凭据。",
  statusExpiredFallback: "请切换到「凭据设置」重新登录或更新最新的 cred 与 token。",
  statusQueryFailedTitle: "状态查询失败",
  statusSignedCachedDesc: (exp) => `状态与奖励已保存至 ${exp}，期间不会重复请求`,
  statusSignedDoneDesc: "今日签到已完成。",
  statusUnsignedDesc: "点击下方「立即签到」将唤起左下角卡片执行签到。",
  statusWaitingTitle: "等待检查状态",
  statusWaitingDesc: "点击「刷新状态」执行只读核验（不消耗签到次数），或直接执行签到。",
  statRoleLabel: "// 绑定角色与区服",
  statRoleUnbound: "未绑定角色",
  btnRefresh: "刷新状态",
  btnRefreshing: "查询中",
  btnCardCheckingIn: "卡片签到中",
  errLaunchToast: "无法唤起签到卡片",

  loginBoxTitle: "一键登录获取凭据（免 F12）",
  loginBoxDesc: "打开内置 SKPORT 官方页面完成登录，自动读取凭据与终末地角色并加密保存。持久化独立会话便于后续续期。",
  btnOpenOfficialLogin: "打开官方页面登录",
  btnWaitingLogin: "等待登录中",
  btnClearSession: "清除登录会话",
  roleDefaultName: "终末地管理员",
  btnPickRole: "选择",
  encNote: (mode, bound) => `凭据保护：${mode} · 当前绑定：${bound}`,
  boundNone: "未绑定",
  fieldLanguage: "界面与奖励语言",
  langSystem: "跟随系统",
  langZh: "简体中文",
  langEn: "English",
  fieldProxy: "网络代理",
  proxySystem: "跟随系统",
  proxyManual: "手动",
  proxyDirect: "直连",
  btnDetectProxy: "自动识别端口",
  btnDetectingProxy: "识别中...",
  placeholderProxyUrl: "例如 http://127.0.0.1:7897 或 socks5://127.0.0.1:10808",
  fieldDelay: "自动签到倒计时",
  fieldDelayUnit: "秒",
  fieldSignedNotify: "已签到时提示",
  notifyPopup: "短弹窗",
  notifyNative: "通知",
  notifySilent: "静默",
  switchAutostartTitle: "开机自动检查并签到",
  switchAutostartSub: "仅开机触发一次，签到完毕后自动结束进程",
  manualToggleLabel: "手动填写凭据（高级 / 兜底）",
  fieldCurrentPrefix: "当前：",
  placeholderKeepCurrent: "留空则保持当前凭据不变",
  fieldGameId: "角色 ID",
  placeholderGameId: "纯数字 Game ID",
  fieldServer: "服务器",
  btnFetchRoles: "自动查角色",
  btnSaveManualCreds: "保存并校验凭据",

  msgOpeningLogin: "正在打开官方登录窗口...",
  msgOpenLoginFailed: "无法打开登录窗口：",
  msgSessionCleared: "已清除内置浏览器登录会话，下次登录将重新输入账号",
  msgClearSessionFailed: "清除会话失败：",
  msgBindingRole: (name) => `正在绑定 ${name} 并校验状态...`,
  msgRoleBound: "角色已绑定并校验完成",
  msgRoleBindFailed: "绑定角色失败：",
  msgFetchingRoles: "正在查询终末地角色...",
  msgNoRolesFound: "未查询到终末地绑定角色",
  msgRoleAutoFilled: (name, server) => `已自动填入：${name} (${server})`,
  msgMultiRolesFound: (count) => `发现 ${count} 个角色，请在上方点击选择`,
  msgSavingConfig: "加密保存并校验中...",
  msgSavedFallback: "凭据已加密保存",
  msgPrefSaved: "设置已自动保存",

  aboutTagline: "《明日方舟：终末地》SKPORT 每日签到轻量桌面工具 — 用完即退，零后台驻留。",
  aboutGithub: "GitHub 仓库",
  aboutIssues: "反馈问题",
  aboutReleases: "查看版本",
  aboutLicense: "MIT License · 本地 AES-256-GCM 加密",
  aboutDisclaimer: "本工具为玩家自制开源项目，与鹰角网络（Hypergryph / GRYPHLINE）及 SKPORT 无官方关联。凭据仅加密存储于本机，绝不上传第三方服务器。",
  aboutLogsToggle: "诊断日志（最近 60 条 · 凭据已脱敏）",
  logsRefresh: "刷新",
  logsEmpty: "暂无日志记录",
  logsPathLabel: "日志路径：",
};

const enUS: Messages = {
  appTitleZhOrMain: "Endfield Daily Check-In",
  toastTitle: "Endfield Daily Check-In",
  toastTitleError: "Check-In Error",
  modeMockPrefix: "Mock",

  ariaOpenConfig: "Open settings panel",
  ariaCloseExit: "Close and quit",
  ariaCloseCard: "Close card",
  ariaTabsNav: "Navigation",
  ariaDelayProgress: "Auto check-in countdown",
  ariaDecrease: "Decrease",
  ariaIncrease: "Increase",
  ariaSignedNotify: "Already signed notification mode",
  ariaLanguage: "Interface language",
  ariaProxyMode: "Network proxy mode",
  ariaServer: "Server region",

  tabStatus: "Check-In",
  tabConfig: "Settings",
  tabLogs: "About",

  authChecking: "Checking",
  authValid: "Valid",
  authRefreshed: "Refreshed",
  authExpired: "Expired",
  authError: "Error",
  authUnbound: "Unbound",
  authUnknown: "Pending",

  serverAsia: "Asia",
  serverAmericasEurope: "Americas / EU",

  microDailyCheckin: "// DAILY CHECK-IN",
  toastNoCredsTitle: "SKPORT Credentials Required",
  toastNoCredsDesc: "Sign in to bind your Endfield character and enable automatic login check-in.",
  btnLater: "Later",
  btnGoConfig: "Configure",
  toastExpiredTitle: "SKPORT Session Expired",
  toastQueryFailedTitle: "Status Check Failed",
  btnClose: "Close",
  btnUpdateCreds: "Update Auth",
  btnOpenPanel: "Open Panel",
  toastAutoExit3s: "Exiting in 3s",
  toastAutoClose3s: "Closing in 3s",
  toastAlreadySignedTitle: "Already Checked In Today",
  toastAlreadySignedAutostartDesc: "Attendance is synced. App will exit automatically.",
  toastAlreadySignedPanelDesc: "Status and rewards have been synced to the panel.",
  toastHoverHint: "Hover to pause countdown",
  toastPausedHint: "Countdown paused",
  toastPausedVal: (sec) => `Paused ${sec}s`,
  toastUnsignedTitle: "Not Checked In Yet",
  toastUnsignedDesc: "Will automatically check in via SKPORT when countdown ends, then exit.",
  btnSkip: "Skip",
  btnCheckInNow: "Check In Now",
  btnCheckingIn: "Checking In",
  toastPreparing: "Starting check-in...",
  toastConnecting: "Connecting to SKPORT...",
  toastSyncing: "Syncing",
  toastNoResponse: "No check-in response received",
  toastWillExit: "Exiting soon",
  toastWillClose: "Closing soon",
  toastSignInDoneTitle: "Daily Check-In Complete",
  toastSignInDoneFallbackDesc: "Rewards have been delivered to your in-game mailbox.",
  toastSignInFailedTitle: "Check-In Failed",

  hintToastRunning: "Checking in via bottom-left card; result will sync automatically",
  hintCacheHit: (exp) => `5m cache hit · refresh after ${exp}`,
  hintCacheUntil: (exp) => `Cached until ${exp}`,
  hintEphemeral: "Exits on close · zero background residency",
  statusCheckingTitle: "Verifying Credentials & Status",
  statusCheckingDesc: "Running a read-only check without consuming today's check-in.",
  statusNoCredsTitle: "No Credentials Configured",
  statusNoCredsDesc: "Switch to Settings to sign in via SKPORT or enter credentials manually.",
  statusExpiredFallback: "Switch to Settings to sign in again or update your cred & token.",
  statusQueryFailedTitle: "Status Check Failed",
  statusSignedCachedDesc: (exp) => `Status & rewards cached until ${exp}`,
  statusSignedDoneDesc: "Today's daily check-in is complete.",
  statusUnsignedDesc: "Click \"Check In Now\" below to run check-in via the bottom-left card.",
  statusWaitingTitle: "Ready to Check Status",
  statusWaitingDesc: "Click Refresh for a read-only check, or Check In Now directly.",
  statRoleLabel: "// BOUND CHARACTER & SERVER",
  statRoleUnbound: "Not Bound",
  btnRefresh: "Refresh",
  btnRefreshing: "Checking",
  btnCardCheckingIn: "Card Active",
  errLaunchToast: "Failed to open check-in card",

  loginBoxTitle: "One-Click Official Sign-In (No F12)",
  loginBoxDesc: "Sign in via the embedded SKPORT page to automatically capture credentials, bind your Endfield character, and encrypt locally.",
  btnOpenOfficialLogin: "Sign In via SKPORT",
  btnWaitingLogin: "Waiting for Login",
  btnClearSession: "Clear Session",
  roleDefaultName: "Endministrator",
  btnPickRole: "Select",
  encNote: (mode, bound) => `Protection: ${mode} · Bound: ${bound}`,
  boundNone: "None",
  fieldLanguage: "Language",
  langSystem: "System",
  langZh: "简体中文",
  langEn: "English",
  fieldProxy: "Network Proxy",
  proxySystem: "System",
  proxyManual: "Manual",
  proxyDirect: "Direct",
  btnDetectProxy: "Auto-Detect Port",
  btnDetectingProxy: "Scanning...",
  placeholderProxyUrl: "e.g. http://127.0.0.1:7897 or socks5://127.0.0.1:10808",
  fieldDelay: "Auto Check-In Delay",
  fieldDelayUnit: "sec",
  fieldSignedNotify: "When Already Signed",
  notifyPopup: "Popup",
  notifyNative: "Notify",
  notifySilent: "Silent",
  switchAutostartTitle: "Check & Sign In at Login",
  switchAutostartSub: "Runs once on OS login and exits immediately after completion",
  manualToggleLabel: "Manual Credentials (Advanced / Fallback)",
  fieldCurrentPrefix: "Current: ",
  placeholderKeepCurrent: "Leave empty to keep existing value",
  fieldGameId: "Game Role ID",
  placeholderGameId: "Numeric Game ID",
  fieldServer: "Server",
  btnFetchRoles: "Auto-Detect Role",
  btnSaveManualCreds: "Save & Verify Credentials",

  msgOpeningLogin: "Opening official SKPORT login window...",
  msgOpenLoginFailed: "Unable to open login window: ",
  msgSessionCleared: "Embedded browser login session cleared. Next login will prompt for sign-in.",
  msgClearSessionFailed: "Failed to clear session: ",
  msgBindingRole: (name) => `Binding ${name} and verifying status...`,
  msgRoleBound: "Character bound and verified",
  msgRoleBindFailed: "Failed to bind character: ",
  msgFetchingRoles: "Querying bound Endfield characters...",
  msgNoRolesFound: "No bound Endfield character found",
  msgRoleAutoFilled: (name, server) => `Auto-filled: ${name} (${server})`,
  msgMultiRolesFound: (count) => `Found ${count} characters — select one above`,
  msgSavingConfig: "Encrypting & verifying...",
  msgSavedFallback: "Credentials saved (encrypted)",
  msgPrefSaved: "Preferences saved automatically",

  aboutTagline: "Lightweight, zero-background desktop utility for Arknights: Endfield SKPORT daily check-in.",
  aboutGithub: "GitHub Repo",
  aboutIssues: "Report Issue",
  aboutReleases: "Releases",
  aboutLicense: "MIT License · Local AES-256-GCM Encryption",
  aboutDisclaimer: "Unofficial community open-source tool, not affiliated with Hypergryph, GRYPHLINE, or SKPORT. Credentials are encrypted locally and never uploaded to third-party servers.",
  aboutLogsToggle: "Diagnostic Logs (Recent 60 · Secrets Masked)",
  logsRefresh: "Refresh",
  logsEmpty: "No log entries yet",
  logsPathLabel: "Log file: ",
};

let currentLocale: Locale = "zh_Hans";

export function resolveClientLocale(resolvedFromBackend?: string, pref?: string): Locale {
  if (resolvedFromBackend === "en_US" || resolvedFromBackend === "zh_Hans") {
    return resolvedFromBackend;
  }
  if (pref === "en_US") return "en_US";
  if (pref === "zh_Hans") return "zh_Hans";
  const nav = (navigator.language || "").toLowerCase();
  return nav.startsWith("zh") ? "zh_Hans" : "en_US";
}

export function setActiveLocale(locale: Locale): void {
  currentLocale = locale;
  document.documentElement.lang = locale === "en_US" ? "en" : "zh-CN";
}

export function getActiveLocale(): Locale {
  return currentLocale;
}

export function t(): Messages {
  return currentLocale === "en_US" ? enUS : zhHans;
}
