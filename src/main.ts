import "@fontsource/outfit/latin-500.css";
import "@fontsource/outfit/latin-700.css";
import "@fontsource/space-grotesk/latin-400.css";
import "@fontsource/space-grotesk/latin-500.css";
import "@fontsource/space-grotesk/latin-700.css";

import {
  AppService,
  events,
  type AuthCapturePayload,
  type BindingRole,
  type BootstrapState,
  type RewardItem,
  type SignInResult,
  type StateSyncPayload,
  type StatusResult,
} from "./mygo";
import {
  ICON_ARROW_SE,
  ICON_CLOSE,
  ICON_PLUS,
  ICON_REWARD_FALLBACK,
  ICON_SETTINGS,
  ICON_STATUS_DANGER,
  ICON_STATUS_INFO,
  ICON_STATUS_SUCCESS,
  ICON_STATUS_WARNING,
  ICON_TERMINAL,
} from "./icons";
import { resolveClientLocale, setActiveLocale, t } from "./i18n";
import appIconUrl from "../resources/icon.png";

const root = document.getElementById("app")!;

function esc(text: string): string {
  return text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function todayStamp(): string {
  const d = new Date();
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}.${m}.${day}`;
}

function modeBadge(boot: BootstrapState): string {
  if (boot.runMode === "mock") {
    return `<span class="ef-mode-tag">${esc(t().modeMockPrefix)} · ${esc(boot.mockScenario || "unsigned")}</span>`;
  }
  if (boot.runMode === "dry-run") {
    return `<span class="ef-mode-tag">Dry-Run</span>`;
  }
  return "";
}

function serverLabel(server: string): string {
  return server === "3" ? t().serverAmericasEurope : t().serverAsia;
}

function rewardsFromStatus(status?: StatusResult | null): RewardItem[] {
  if (!status) return [];
  if (status.todayRewards && status.todayRewards.length > 0) {
    return status.todayRewards;
  }
  if (status.todayReward) {
    return [status.todayReward];
  }
  return [];
}

function renderRewards(awards?: RewardItem[]): string {
  if (!awards || awards.length === 0) return "";
  return `<div class="ef-rewards">${awards
    .map((a) => {
      const iconHtml = a.icon
        ? `<img class="ef-reward-icon-img" src="${esc(a.icon)}" alt="${esc(a.name)}" loading="eager" referrerpolicy="no-referrer" /><span class="ef-reward-icon-fallback" hidden>${ICON_REWARD_FALLBACK}</span>`
        : `<span class="ef-reward-icon-fallback">${ICON_REWARD_FALLBACK}</span>`;
      return `
        <div class="ef-reward-card">
          <div class="ef-reward-icon-box">${iconHtml}</div>
          <div class="ef-reward-meta">
            <span class="ef-reward-name">${esc(a.name)}</span>
            <span class="ef-reward-qty">×${a.count}</span>
          </div>
        </div>`;
    })
    .join("")}</div>`;
}

function bindRewardImageFallbacks(container: ParentNode) {
  container.querySelectorAll<HTMLImageElement>(".ef-reward-icon-img").forEach((img) => {
    const showFallback = () => {
      img.hidden = true;
      const fb = img.parentElement?.querySelector<HTMLElement>(".ef-reward-icon-fallback");
      if (fb) fb.hidden = false;
    };
    img.addEventListener("error", showFallback, { once: true });
    if (img.complete && img.naturalWidth === 0) {
      showFallback();
    }
  });
}

function renderCompletionBanner(title: string, desc: string, awards?: RewardItem[]): string {
  return `
    <div class="ef-completion" role="status">
      <span class="ef-completion-ghost" aria-hidden="true">COMPLETED</span>
      <div class="ef-completion-inner">
        <div class="ef-completion-head">
          <span class="ef-completion-icon">${ICON_STATUS_SUCCESS}</span>
          <span class="ef-completion-title">${esc(title)}</span>
        </div>
        <div class="ef-completion-desc">${esc(desc)}</div>
        ${renderRewards(awards)}
      </div>
    </div>`;
}

function renderAlert(tone: "info" | "success" | "warning" | "danger", title: string, desc: string): string {
  const iconMap = {
    info: ICON_STATUS_INFO,
    success: ICON_STATUS_SUCCESS,
    warning: ICON_STATUS_WARNING,
    danger: ICON_STATUS_DANGER,
  };
  return `
    <div class="ef-alert tone-${tone}" role="${tone === "danger" || tone === "warning" ? "alert" : "status"}">
      <span class="ef-alert-icon">${iconMap[tone]}</span>
      <div>
        <div class="ef-alert-title">${esc(title)}</div>
        <div class="ef-alert-desc">${esc(desc)}</div>
      </div>
    </div>`;
}

function renderExpiredSweep(innerHtml: string, delayMs = 0): string {
  return `
    <div class="ef-expired-reveal" style="--sweep-delay: ${delayMs}ms;">
      <div class="ef-expired-inner">${innerHtml}</div>
      <div class="ef-expired-wipe" aria-hidden="true"></div>
    </div>`;
}

function renderAuthBadge(authState: string, checking = false): string {
  const m = t();
  if (checking) {
    return `<span class="ef-auth-badge"><span class="dot"></span>${esc(m.authChecking)}</span>`;
  }
  switch (authState) {
    case "valid":
      return `<span class="ef-auth-badge auth-valid"><span class="dot"></span>${esc(m.authValid)}</span>`;
    case "refreshed":
      return `<span class="ef-auth-badge auth-refreshed"><span class="dot"></span>${esc(m.authRefreshed)}</span>`;
    case "expired":
      return `<span class="ef-auth-badge auth-expired"><span class="dot"></span>${esc(m.authExpired)}</span>`;
    case "error":
      return `<span class="ef-auth-badge auth-error"><span class="dot"></span>${esc(m.authError)}</span>`;
    case "unbound":
      return `<span class="ef-auth-badge auth-unbound"><span class="dot"></span>${esc(m.authUnbound)}</span>`;
    default:
      return `<span class="ef-auth-badge"><span class="dot"></span>${esc(m.authUnknown)}</span>`;
  }
}

function formatExpiryTime(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  return `${hh}:${mm}`;
}

// ============================================================================
// PART A: BOTTOM-RIGHT POPUP — Game AnimatedDialog Shell
// ============================================================================

function buildAnimatedDialogFrame(
  title: string,
  badgeHtml: string,
  bodyHtml: string,
  hazardTop = false,
  fromPanel = false,
): string {
  const m = t();
  const closeLabel = fromPanel ? m.ariaCloseCard : m.ariaCloseExit;
  return `
    <div class="ef-ad-stage">
      <div class="ef-ad" id="ef-ad" data-open>
        <div class="ef-ad__header">
          <div class="ef-ad__top-strip" aria-hidden="true">
            <div class="ef-ad__yellow-block"></div>
            <div class="ef-ad__top-deco">
              <span>ARKNIGHTS: ENDFIELD</span>
              ${ICON_PLUS}
            </div>
          </div>
          ${hazardTop ? `<div class="ef-hazard-strip" aria-hidden="true"></div>` : ""}
          <div class="ef-ad__title-band">
            <div class="ef-ad__icon-slot">
              <div class="ef-ad__icon">${ICON_TERMINAL}</div>
            </div>
            <div class="ef-ad__title">
              <span>${esc(title)}</span>
              ${badgeHtml}
            </div>
            <span class="ef-ad__title-deco" aria-hidden="true">ENDFIELD</span>
            <div class="ef-ad__close-motion">
              <button class="ef-ad__settings" id="btn-settings" aria-label="${esc(m.ariaOpenConfig)}" title="${esc(m.ariaOpenConfig)}">${ICON_SETTINGS}</button>
              <button class="ef-ad__close" id="btn-close" aria-label="${esc(closeLabel)}" title="${esc(closeLabel)}">${ICON_CLOSE}</button>
            </div>
          </div>
          <div class="ef-ad__separator" aria-hidden="true"></div>
        </div>
        <div class="ef-ad__content" id="ad-content">
          <div class="ef-ad__sizer" id="ad-sizer">${bodyHtml}</div>
          <div class="ef-ad__registration" aria-hidden="true"></div>
        </div>
        <div class="ef-ad__footer" aria-hidden="true">
          <span class="ef-ad__footer-sq"></span>
          <span class="ef-ad__footer-outline"></span>
          <span class="ef-ad__footer-hatch"></span>
        </div>
      </div>
    </div>`;
}

// Smoothly animates container height when toast content swaps between states
// (e.g. countdown -> CompletionBanner) instead of jumping abruptly.
function transitionToastContent(nextHtml: string, afterRender?: () => void) {
  const sizer = document.getElementById("ad-sizer");
  if (!sizer) return;

  const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (reduced) {
    sizer.innerHTML = nextHtml;
    bindRewardImageFallbacks(sizer);
    afterRender?.();
    return;
  }

  const fromH = sizer.getBoundingClientRect().height;
  sizer.style.height = `${fromH}px`;
  // Force reflow so the browser registers the starting height.
  void sizer.offsetHeight;

  sizer.innerHTML = nextHtml;
  bindRewardImageFallbacks(sizer);
  afterRender?.();

  // Measure natural target height with height: auto temporarily disabled via scrollHeight.
  sizer.style.height = "auto";
  const toH = sizer.getBoundingClientRect().height;
  sizer.style.height = `${fromH}px`;
  void sizer.offsetHeight;

  requestAnimationFrame(() => {
    sizer.style.height = `${toH}px`;
  });

  window.setTimeout(() => {
    sizer.style.height = "";
  }, 300);
}

function animateDialogExitAndQuit(reason: string, delayMs = 0) {
  const triggerExit = () => {
    const dlg = document.getElementById("ef-ad");
    if (!dlg || dlg.hasAttribute("data-ending")) {
      void AppService.closeToast(reason);
      return;
    }
    dlg.removeAttribute("data-open");
    dlg.setAttribute("data-ending", "");
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    window.setTimeout(() => {
      void AppService.closeToast(reason);
    }, reduced ? 20 : 320);
  };

  if (delayMs > 0) {
    window.setTimeout(triggerExit, delayMs);
  } else {
    triggerExit();
  }
}

function renderToast(boot: BootstrapState, fromPanel = false) {
  document.body.classList.remove("panel-mode");
  const stamp = todayStamp();
  const m = t();

  // Case 1: Missing credentials
  if (!boot.hasCredentials) {
    const body = `
      <div class="ef-micro-row" style="margin-bottom: 10px;">
        <span>${esc(m.microDailyCheckin)}　${stamp}</span>
      </div>
      ${renderAlert("warning", m.toastNoCredsTitle, m.toastNoCredsDesc)}
      <div class="ef-ad-actions">
        <button class="ef-btn ef-btn-light" id="btn-later">${esc(m.btnLater)}</button>
        <button class="ef-btn ef-btn-action" id="btn-config">${esc(m.btnGoConfig)}</button>
      </div>`;
    root.innerHTML = buildAnimatedDialogFrame(m.toastTitle, modeBadge(boot), body, false, fromPanel);
    document.getElementById("btn-settings")?.addEventListener("click", () => void AppService.switchToPanel("config"));
    document.getElementById("btn-close")?.addEventListener("click", () => animateDialogExitAndQuit("toast_closed_no_creds"));
    document.getElementById("btn-later")?.addEventListener("click", () => animateDialogExitAndQuit("toast_later_no_creds"));
    document.getElementById("btn-config")?.addEventListener("click", () => void AppService.switchToPanel("config"));
    return;
  }

  // Case 2: Init error or credentials expired
  if (boot.initError) {
    const alertHtml = renderAlert(
      "danger",
      boot.credentialsExpired ? m.toastExpiredTitle : m.toastQueryFailedTitle,
      boot.initError,
    );
    const body = `
      <div class="ef-micro-row" style="margin-bottom: 10px;">
        <span>${esc(m.microDailyCheckin)}　${stamp}</span>
      </div>
      ${boot.credentialsExpired ? renderExpiredSweep(alertHtml, 180) : alertHtml}
      <div class="ef-ad-actions">
        <button class="ef-btn ef-btn-light" id="btn-later">${esc(m.btnClose)}</button>
        <button class="ef-btn ef-btn-action" id="btn-config">${esc(boot.credentialsExpired ? m.btnUpdateCreds : m.btnOpenPanel)}</button>
      </div>`;
    root.innerHTML = buildAnimatedDialogFrame(m.toastTitleError, modeBadge(boot), body, true, fromPanel);
    document.getElementById("btn-settings")?.addEventListener("click", () => void AppService.switchToPanel("config"));
    document.getElementById("btn-close")?.addEventListener("click", () => animateDialogExitAndQuit("toast_closed_error"));
    document.getElementById("btn-later")?.addEventListener("click", () => animateDialogExitAndQuit("toast_dismissed_error"));
    document.getElementById("btn-config")?.addEventListener("click", () => {
      void AppService.switchToPanel(boot.credentialsExpired ? "config" : "logs");
    });
    return;
  }

  // Case 3: Already signed in today (for panel-summoned mock/dry-run we still allow triggering sign-in preview)
  if (boot.status?.signedToday && (!fromPanel || boot.runMode === "real")) {
    const rewards = rewardsFromStatus(boot.status);
    const body = `
      <div class="ef-micro-row" style="margin-bottom: 10px;">
        <span>${esc(m.microDailyCheckin)}　${stamp}</span>
        <span>${esc(fromPanel ? m.toastAutoClose3s : m.toastAutoExit3s)}</span>
      </div>
      ${renderCompletionBanner(
        m.toastAlreadySignedTitle,
        fromPanel ? m.toastAlreadySignedPanelDesc : m.toastAlreadySignedAutostartDesc,
        rewards,
      )}`;
    root.innerHTML = buildAnimatedDialogFrame(m.toastTitle, modeBadge(boot), body, false, fromPanel);
    bindRewardImageFallbacks(root);
    let stopped = false;
    const autoExitTimer = window.setTimeout(() => {
      if (!stopped) animateDialogExitAndQuit("already_signed_auto_exit");
    }, 3000);
    document.getElementById("btn-settings")?.addEventListener("click", () => {
      stopped = true;
      clearTimeout(autoExitTimer);
      void AppService.switchToPanel("config");
    });
    document.getElementById("btn-close")?.addEventListener("click", () => {
      stopped = true;
      clearTimeout(autoExitTimer);
      animateDialogExitAndQuit("toast_closed_already_signed");
    });
    return;
  }

  // Case 4: Unsigned today -> 10s countdown (pause on hover) -> auto sign-in -> CompletionBanner -> exit
  const totalSec = boot.autoCheckinDelaySec || 10;
  let remainingMs = totalSec * 1000;
  let paused = false;
  let running = false;
  let cancelled = false;

  const body = `
    <div id="ad-state-area">
      <div class="ef-micro-row" style="margin-bottom: 8px;">
        <span>${esc(m.microDailyCheckin)}　${stamp}</span>
        <span id="hover-hint">${esc(m.toastHoverHint)}</span>
      </div>
      ${renderAlert("info", m.toastUnsignedTitle, m.toastUnsignedDesc)}
      <div class="ef-progress-row" style="margin-top: 12px;">
        <div class="ef-progress-track" role="progressbar" aria-label="${esc(m.ariaDelayProgress)}" aria-valuemin="0" aria-valuemax="${totalSec}" aria-valuenow="${totalSec}" id="progress-track">
          <div class="ef-progress-fill" id="progress-fill" style="width: 100%"></div>
        </div>
        <span class="ef-progress-value" id="countdown-val">${totalSec.toFixed(1)}s</span>
      </div>
      <div class="ef-ad-actions">
        <button class="ef-btn ef-btn-light" id="btn-skip">${esc(m.btnSkip)}</button>
        <button class="ef-btn ef-btn-action" id="btn-now">
          <span id="btn-now-label">${esc(m.btnCheckInNow)}</span>
          <span class="ef-spinner-slot" id="btn-now-spin" hidden><span class="ef-spinner-box"></span></span>
        </button>
      </div>
    </div>`;

  root.innerHTML = buildAnimatedDialogFrame(m.toastTitle, modeBadge(boot), body, false, fromPanel);

  const dlgEl = document.getElementById("ef-ad")!;
  const hoverHint = document.getElementById("hover-hint")!;
  const progressTrack = document.getElementById("progress-track")!;
  const progressFill = document.getElementById("progress-fill") as HTMLElement;
  const countdownVal = document.getElementById("countdown-val")!;
  const btnNow = document.getElementById("btn-now") as HTMLButtonElement;
  const btnNowLabel = document.getElementById("btn-now-label")!;
  const btnNowSpin = document.getElementById("btn-now-spin") as HTMLElement;
  const btnSkip = document.getElementById("btn-skip") as HTMLButtonElement;
  let exitTimer: number | undefined;

  dlgEl.addEventListener("mouseenter", () => {
    if (running || cancelled) return;
    paused = true;
    hoverHint.textContent = m.toastPausedHint;
    countdownVal.classList.add("paused");
    countdownVal.textContent = m.toastPausedVal((remainingMs / 1000).toFixed(1));
  });

  dlgEl.addEventListener("mouseleave", () => {
    if (running || cancelled) return;
    paused = false;
    hoverHint.textContent = m.toastHoverHint;
    countdownVal.classList.remove("paused");
    countdownVal.textContent = `${(remainingMs / 1000).toFixed(1)}s`;
  });

  const executeSignIn = async (trigger: string) => {
    if (running || cancelled) return;
    running = true;
    clearInterval(timer);

    btnNow.disabled = true;
    btnSkip.disabled = true;
    btnNowLabel.textContent = m.btnCheckingIn;
    btnNowSpin.hidden = false;
    hoverHint.textContent = m.toastConnecting;
    countdownVal.classList.remove("paused");
    countdownVal.textContent = m.toastSyncing;
    progressTrack.removeAttribute("aria-valuenow");
    progressFill.classList.add("indeterminate");

    try {
      const res = await AppService.signInNow();
      if (!res) throw new Error(m.toastNoResponse);
      if (cancelled) return;

      const awards = res.awards && res.awards.length > 0 ? res.awards : res.tomorrowAwards;
      transitionToastContent(`
        <div class="ef-micro-row" style="margin-bottom: 10px;">
          <span>${esc(m.microDailyCheckin)}　${stamp}</span>
          <span>${esc(fromPanel ? m.toastWillClose : m.toastWillExit)}</span>
        </div>
        ${renderCompletionBanner(
          res.alreadySigned ? m.toastAlreadySignedTitle : m.toastSignInDoneTitle,
          res.message || m.toastSignInDoneFallbackDesc,
          awards,
        )}`);
      exitTimer = window.setTimeout(() => {
        if (!cancelled) animateDialogExitAndQuit(`signin_success_${trigger}`);
      }, 3000);
    } catch (err) {
      if (cancelled) return;
      const errText = String(err);
      const isExpired = errText.includes("expired") || errText.includes("过期") || errText.includes("10003") || errText.includes("10000");
      const alertHtml = renderAlert("danger", isExpired ? m.toastExpiredTitle : m.toastSignInFailedTitle, errText);
      transitionToastContent(
        `
        <div class="ef-micro-row" style="margin-bottom: 10px;">
          <span>${esc(m.microDailyCheckin)}　${stamp}</span>
        </div>
        ${isExpired ? renderExpiredSweep(alertHtml, 40) : alertHtml}
        <div class="ef-ad-actions">
          <button class="ef-btn ef-btn-light" id="btn-err-exit">${esc(m.btnClose)}</button>
          <button class="ef-btn ef-btn-action" id="btn-err-panel">${esc(isExpired ? m.btnUpdateCreds : m.btnOpenPanel)}</button>
        </div>`,
        () => {
          document.getElementById("btn-err-exit")?.addEventListener("click", () => animateDialogExitAndQuit("signin_failed_exit"));
          document.getElementById("btn-err-panel")?.addEventListener("click", () => void AppService.switchToPanel(isExpired ? "config" : "logs"));
        },
      );
    }
  };

  const timer = window.setInterval(() => {
    if (fromPanel || running || cancelled || paused) return;
    remainingMs = Math.max(0, remainingMs - 100);
    const sec = remainingMs / 1000;
    const pct = (remainingMs / (totalSec * 1000)) * 100;
    progressFill.style.width = `${pct}%`;
    progressTrack.setAttribute("aria-valuenow", sec.toFixed(1));
    countdownVal.textContent = `${sec.toFixed(1)}s`;
    if (remainingMs <= 0) {
      void executeSignIn("countdown");
    }
  }, 100);

  if (fromPanel) {
    hoverHint.textContent = m.toastPreparing;
    countdownVal.textContent = m.toastSyncing;
    progressFill.classList.add("indeterminate");
    btnNow.disabled = true;
    btnSkip.disabled = true;
    btnNowLabel.textContent = m.btnCheckingIn;
    btnNowSpin.hidden = false;
    window.setTimeout(() => {
      if (!cancelled) void executeSignIn("panel_click");
    }, 260);
  }

  document.getElementById("btn-settings")?.addEventListener("click", () => {
    cancelled = true;
    clearInterval(timer);
    if (exitTimer) clearTimeout(exitTimer);
    void AppService.switchToPanel("config");
  });
  document.getElementById("btn-close")?.addEventListener("click", () => {
    cancelled = true;
    clearInterval(timer);
    if (exitTimer) clearTimeout(exitTimer);
    animateDialogExitAndQuit("toast_closed_by_user");
  });
  btnSkip.addEventListener("click", () => {
    cancelled = true;
    clearInterval(timer);
    if (exitTimer) clearTimeout(exitTimer);
    animateDialogExitAndQuit("toast_skipped_by_user");
  });
  btnNow.addEventListener("click", () => {
    void executeSignIn("manual_click");
  });
}

// ============================================================================
// PART B: MANUAL PANEL — Website Industrial Editorial Light Theme (3 Tabs)
// ============================================================================

type PanelTab = "status" | "config" | "logs";

function syncSegmentIndicator(container: HTMLElement, animate: boolean) {
  const indicator = container.querySelector<HTMLElement>(".ed-seg-indicator");
  const active = container.querySelector<HTMLElement>('.ed-seg-btn[aria-selected="true"]');
  if (!indicator || !active) return;

  if (!animate) {
    indicator.classList.add("no-anim");
  } else {
    indicator.classList.remove("no-anim");
  }
  indicator.style.width = `${active.offsetWidth}px`;
  indicator.style.transform = `translateX(${active.offsetLeft}px)`;
  if (!animate) {
    void indicator.offsetWidth;
    indicator.classList.remove("no-anim");
  }
}

async function renderPanel(boot: BootstrapState, initialTab: PanelTab = "status") {
  document.body.classList.add("panel-mode");

  let activeTab: PanelTab = initialTab;
  let lastStatus: StatusResult | null = boot.status ?? null;
  let lastSignIn: SignInResult | null = boot.lastSignIn ?? null;
  let toastActive = Boolean(boot.toastActive);
  let isChecking = false;
  let manualExpanded = false;
  let logsExpanded = initialTab === "logs";
  let delaySaveTimer: number | undefined;
  let lastRenderedStatusKey = "";
  let captureStage = "";
  let captureMessage = "";
  let capturedRoles: BindingRole[] = [];
  let serverVal = boot.server || "2";
  let signedModeVal = boot.signedNotifyMode || "popup";
  let langVal = boot.language || "system";
  let proxyModeVal = boot.proxyMode || "system";
  let proxyUrlVal = boot.proxyUrl || "";
  let detectingProxy = false;
  let proxyFeedbackTone: "" | "ok" | "err" = "";
  let proxyFeedbackText = "";
  let proxyInputInvalid = false;
  let delayVal = boot.autoCheckinDelaySec || 10;
  let openAtLoginVal = boot.openAtLogin;

  const renderPanelShellChrome = () => {
    const m = t();
    const titleEl = document.getElementById("panel-main-title");
    if (titleEl) titleEl.textContent = m.appTitleZhOrMain;
    const badgeHost = document.getElementById("panel-mode-badge");
    if (badgeHost) badgeHost.innerHTML = `${modeBadge(boot)}<span>// ${todayStamp()}</span>`;
    const tabMap: Record<PanelTab, string> = {
      status: m.tabStatus,
      config: m.tabConfig,
      logs: m.tabLogs,
    };
    document.querySelectorAll<HTMLButtonElement>("#main-tabs .ed-seg-btn").forEach((b) => {
      const k = b.dataset.tab as PanelTab | undefined;
      if (k && tabMap[k]) b.textContent = tabMap[k];
    });
    const tabsEl = document.getElementById("main-tabs");
    if (tabsEl) requestAnimationFrame(() => syncSegmentIndicator(tabsEl, false));
  };

  const mInit = t();
  root.innerHTML = `
    <div class="ed-shell">
      <header class="ed-header">
        <div class="ed-header-dots" aria-hidden="true"></div>
        <div class="ed-section-top">
          <span class="ed-slider-clip" aria-hidden="true">
            <span class="ed-slider-block">
              <span class="ed-slider-arrow">${ICON_ARROW_SE}</span>
            </span>
          </span>
          <span class="ed-title-en">SKPORT CHECK-IN</span>
        </div>
        <div class="ed-title-row">
          <h1 class="ed-title-zh" id="panel-main-title">${esc(mInit.appTitleZhOrMain)}</h1>
          <span class="ef-micro-row" id="panel-mode-badge">
            ${modeBadge(boot)}
            <span>// ${todayStamp()}</span>
          </span>
        </div>
      </header>

      <nav class="ed-tabs-bar" aria-label="${esc(mInit.ariaTabsNav)}">
        <div class="ed-seg is-tabs" id="main-tabs" role="tablist">
          <div class="ed-seg-indicator" aria-hidden="true"></div>
          <button class="ed-seg-btn" role="tab" data-tab="status" aria-selected="${activeTab === "status"}">${esc(mInit.tabStatus)}</button>
          <button class="ed-seg-btn" role="tab" data-tab="config" aria-selected="${activeTab === "config"}">${esc(mInit.tabConfig)}</button>
          <button class="ed-seg-btn" role="tab" data-tab="logs" aria-selected="${activeTab === "logs"}">${esc(mInit.tabLogs)}</button>
        </div>
      </nav>

      <main class="ed-body" id="ed-body"></main>
    </div>`;

  const mainTabs = document.getElementById("main-tabs")!;
  const bodyEl = document.getElementById("ed-body")!;
  requestAnimationFrame(() => syncSegmentIndicator(mainTabs, false));

  const syncFromBackend = async () => {
    boot = await AppService.getBootstrap();
    setActiveLocale(resolveClientLocale(boot.resolvedLanguage, boot.language));
    lastStatus = boot.status ?? null;
    lastSignIn = boot.lastSignIn ?? null;
    toastActive = Boolean(boot.toastActive);
    serverVal = boot.server || "2";
    signedModeVal = boot.signedNotifyMode || "popup";
    langVal = boot.language || "system";
    proxyModeVal = boot.proxyMode || "system";
    proxyUrlVal = boot.proxyUrl || "";
    delayVal = boot.autoCheckinDelaySec || 10;
    openAtLoginVal = boot.openAtLogin;
    renderPanelShellChrome();
  };

  const renderStatusPane = () => {
    const m = t();
    const expTime = formatExpiryTime(boot.statusExpiresAt);
    const cacheHint = toastActive
      ? m.hintToastRunning
      : expTime
        ? boot.statusFromCache
          ? m.hintCacheHit(expTime)
          : m.hintCacheUntil(expTime)
        : m.hintEphemeral;

    let feedbackKey = "";
    let feedbackHtml = "";
    if (isChecking) {
      feedbackKey = `checking:${boot.resolvedLanguage}`;
      feedbackHtml = `
        ${renderAlert("info", m.statusCheckingTitle, m.statusCheckingDesc)}
        <div class="ef-progress-row" style="margin-top: 10px;">
          <div class="ef-progress-track"><div class="ef-progress-fill indeterminate"></div></div>
        </div>`;
    } else if (lastSignIn) {
      const awards = lastSignIn.awards && lastSignIn.awards.length > 0 ? lastSignIn.awards : lastSignIn.tomorrowAwards;
      feedbackKey = `signin:${boot.resolvedLanguage}:${lastSignIn.signedAt}:${lastSignIn.alreadySigned}:${awards?.length || 0}`;
      feedbackHtml = renderCompletionBanner(
        lastSignIn.alreadySigned ? m.toastAlreadySignedTitle : m.toastSignInDoneTitle,
        lastSignIn.message || m.toastSignInDoneFallbackDesc,
        awards,
      );
    } else if (!boot.hasCredentials) {
      feedbackKey = `nocreds:${boot.resolvedLanguage}`;
      feedbackHtml = renderAlert("warning", m.statusNoCredsTitle, m.statusNoCredsDesc);
    } else if (boot.credentialsExpired || boot.authState === "expired") {
      feedbackKey = `expired:${boot.resolvedLanguage}:${boot.initError || ""}`;
      feedbackHtml = renderExpiredSweep(
        renderAlert("danger", m.toastExpiredTitle, boot.initError || m.statusExpiredFallback),
        0,
      );
    } else if (boot.initError) {
      feedbackKey = `error:${boot.resolvedLanguage}:${boot.initError}`;
      feedbackHtml = renderAlert("danger", m.statusQueryFailedTitle, boot.initError);
    } else if (lastStatus?.signedToday) {
      const rewards = rewardsFromStatus(lastStatus);
      feedbackKey = `signed:${boot.resolvedLanguage}:${lastStatus.checkedAt}:${rewards.length}`;
      feedbackHtml = renderCompletionBanner(
        m.toastAlreadySignedTitle,
        expTime ? m.statusSignedCachedDesc(expTime) : m.statusSignedDoneDesc,
        rewards,
      );
    } else if (lastStatus && !lastStatus.signedToday) {
      feedbackKey = `unsigned:${boot.resolvedLanguage}`;
      feedbackHtml = renderAlert("info", m.toastUnsignedTitle, m.statusUnsignedDesc);
    } else {
      feedbackKey = `waiting:${boot.resolvedLanguage}`;
      feedbackHtml = renderAlert("info", m.statusWaitingTitle, m.statusWaitingDesc);
    }

    const roleDisplayText = boot.gameId
      ? `${boot.roleNickname ? `${boot.roleNickname} · ` : ""}${boot.gameId} · ${serverLabel(serverVal)}`
      : m.statRoleUnbound;

    // If the feedback block represents the exact same state (e.g. toast card closing
    // 3s after sign-in already completed), patch only the controls & hint in-place so
    // CompletionBanner / expired-sweep animations never replay a second time.
    const existingFb = document.getElementById("status-feedback");
    if (existingFb && lastRenderedStatusKey === feedbackKey) {
      const roleValEl = document.getElementById("status-role-val");
      if (roleValEl) roleValEl.textContent = roleDisplayText;
      const badgeSlot = document.getElementById("status-auth-slot");
      if (badgeSlot) badgeSlot.innerHTML = renderAuthBadge(boot.authState, isChecking);
      const hintEl = document.getElementById("status-cache-hint");
      if (hintEl) hintEl.textContent = cacheHint;
      const btnCheckEl = document.getElementById("btn-check") as HTMLButtonElement | null;
      if (btnCheckEl) {
        btnCheckEl.disabled = isChecking || toastActive;
        btnCheckEl.textContent = isChecking ? m.btnRefreshing : m.btnRefresh;
      }
      const btnSigninEl = document.getElementById("btn-signin") as HTMLButtonElement | null;
      const signinLabelEl = document.getElementById("signin-label");
      const signinSpinEl = document.getElementById("signin-spin") as HTMLElement | null;
      if (btnSigninEl) btnSigninEl.disabled = isChecking || toastActive;
      if (signinLabelEl) signinLabelEl.textContent = toastActive ? m.btnCardCheckingIn : m.btnCheckInNow;
      if (signinSpinEl) signinSpinEl.hidden = !toastActive;
      return;
    }
    lastRenderedStatusKey = feedbackKey;

    bodyEl.innerHTML = `
      <section class="ed-pane">
        <div class="ed-stat-grid">
          <div class="ed-stat">
            <div class="ed-stat-label">${esc(m.statRoleLabel)}</div>
            <div class="ed-stat-val" id="status-role-val">${esc(roleDisplayText)}</div>
          </div>
          <span id="status-auth-slot">${renderAuthBadge(boot.authState, isChecking)}</span>
        </div>

        <div id="status-feedback">${feedbackHtml}</div>

        <div class="ed-action-bar">
          <span class="ed-save-msg" id="status-cache-hint">${esc(cacheHint)}</span>
          <div style="display:flex;gap:10px;">
            <button class="ef-btn ef-btn-light" id="btn-check" ${isChecking || toastActive ? "disabled" : ""}>${esc(isChecking ? m.btnRefreshing : m.btnRefresh)}</button>
            <button class="ef-btn ef-btn-action" id="btn-signin" ${isChecking || toastActive ? "disabled" : ""}>
              <span id="signin-label">${esc(toastActive ? m.btnCardCheckingIn : m.btnCheckInNow)}</span>
              <span class="ef-spinner-slot" id="signin-spin" ${toastActive ? "" : "hidden"}><span class="ef-spinner-box"></span></span>
            </button>
          </div>
        </div>
      </section>`;

    bindRewardImageFallbacks(bodyEl);
    const fb = document.getElementById("status-feedback")!;
    const btnCheck = document.getElementById("btn-check") as HTMLButtonElement;
    const btnSignin = document.getElementById("btn-signin") as HTMLButtonElement;

    btnCheck.addEventListener("click", async () => {
      isChecking = true;
      lastSignIn = null;
      renderStatusPane();
      try {
        await AppService.checkStatus(true);
      } catch {
        // Error & authState are captured into BootstrapState on the backend.
      }
      await syncFromBackend();
      isChecking = false;
      if (activeTab === "status") renderStatusPane();
    });

    btnSignin.addEventListener("click", async () => {
      toastActive = true;
      renderStatusPane();
      try {
        await AppService.launchCheckinToast();
      } catch (err) {
        toastActive = false;
        fb.innerHTML = renderAlert("danger", m.errLaunchToast, String(err));
        renderStatusPane();
      }
    });
  };

  const renderConfigPane = () => {
    const m = t();
    const loginBusy = captureStage === "opened" || captureStage === "fetching_roles";
    const rolesHtml =
      capturedRoles.length > 0
        ? `<div class="ed-role-list">${capturedRoles
            .map(
              (r, idx) => `
              <button type="button" class="ed-role-item" data-role-idx="${idx}">
                <div>
                  <div class="ed-role-name">${esc(r.nickname || m.roleDefaultName)} <span style="font-weight:500;color:var(--ef-ink-secondary)">Lv.${r.level}</span></div>
                  <div class="ed-role-sub">ID: ${esc(r.roleId)} · ${esc(r.serverName || serverLabel(r.serverId))}</div>
                </div>
                <span class="ed-role-pick">${esc(m.btnPickRole)}</span>
              </button>`,
            )
            .join("")}</div>`
        : "";

    const captureStatusHtml = captureMessage
      ? `<div class="ed-save-msg ${captureStage === "completed" ? "ok" : captureStage === "error" ? "err" : ""}">${esc(captureMessage)}</div>`
      : "";

    const boundText = boot.gameId
      ? `${boot.roleNickname || boot.gameId} (${serverLabel(serverVal)})`
      : m.boundNone;

    bodyEl.innerHTML = `
      <form class="ed-pane" id="cfg-form">
        <div class="ed-login-box">
          <div class="ed-login-head">
            <span class="ed-login-title">${esc(m.loginBoxTitle)}</span>
            ${renderAuthBadge(boot.authState, isChecking)}
          </div>
          <div class="ed-login-desc">${esc(m.loginBoxDesc)}</div>
          <div class="ed-login-actions">
            <button type="button" class="ef-btn ef-btn-action" id="btn-web-login" ${loginBusy ? "disabled" : ""}>
              <span>${esc(loginBusy ? m.btnWaitingLogin : m.btnOpenOfficialLogin)}</span>
              <span class="ef-spinner-slot" ${loginBusy ? "" : "hidden"}><span class="ef-spinner-box"></span></span>
            </button>
            <button type="button" class="ef-btn ef-btn-light" id="btn-clear-session" ${loginBusy ? "disabled" : ""}>${esc(m.btnClearSession)}</button>
          </div>
          ${captureStatusHtml}
          ${rolesHtml}
          <div class="ed-enc-note">${esc(m.encNote(boot.encryptionMode || "AES-256-GCM", boundText))}</div>
        </div>

        <div class="ed-field">
          <span class="ed-field-label"><span>${esc(m.fieldLanguage)}</span></span>
          <div class="ed-seg" id="seg-lang" role="radiogroup" aria-label="${esc(m.ariaLanguage)}">
            <div class="ed-seg-indicator" aria-hidden="true"></div>
            <button type="button" class="ed-seg-btn" data-val="system" aria-selected="${langVal === "system"}">${esc(m.langSystem)}</button>
            <button type="button" class="ed-seg-btn" data-val="zh_Hans" aria-selected="${langVal === "zh_Hans"}">${esc(m.langZh)}</button>
            <button type="button" class="ed-seg-btn" data-val="en_US" aria-selected="${langVal === "en_US"}">${esc(m.langEn)}</button>
          </div>
        </div>

        <div class="ed-field">
          <label class="ed-field-label" for="in-proxy-url"><span>${esc(m.fieldProxy)}</span></label>
          <div class="ed-proxy-stack">
            <div class="ed-seg" id="seg-proxy" role="radiogroup" aria-label="${esc(m.ariaProxyMode)}">
              <div class="ed-seg-indicator" aria-hidden="true"></div>
              <button type="button" class="ed-seg-btn" data-val="system" aria-selected="${proxyModeVal === "system"}">${esc(m.proxySystem)}</button>
              <button type="button" class="ed-seg-btn" data-val="manual" aria-selected="${proxyModeVal === "manual"}">${esc(m.proxyManual)}</button>
              <button type="button" class="ed-seg-btn" data-val="direct" aria-selected="${proxyModeVal === "direct"}">${esc(m.proxyDirect)}</button>
            </div>
            <div class="ed-collapse" id="proxy-manual-collapse" data-open="${proxyModeVal === "manual"}">
              <div class="ed-collapse-inner" id="proxy-manual-inner" ${proxyModeVal === "manual" ? "" : "inert"}>
                <div class="ed-proxy-manual-row">
                  <div class="ed-input-wrap${proxyInputInvalid ? " is-invalid" : ""}" id="proxy-input-wrap">
                    <input class="ed-input" id="in-proxy-url" type="text" value="${esc(proxyUrlVal)}" placeholder="${esc(m.placeholderProxyUrl)}" autocomplete="off" aria-invalid="${proxyInputInvalid}" aria-describedby="proxy-feedback-text" />
                    <span class="ed-input-err-icon" aria-hidden="true">${ICON_STATUS_DANGER}</span>
                  </div>
                  <button type="button" class="ef-btn ef-btn-light ed-proxy-detect-btn${detectingProxy ? " is-loading" : ""}" id="btn-detect-proxy" aria-busy="${detectingProxy}">
                    <span class="ef-spinner-slot-left" ${detectingProxy ? "" : "hidden"}><span class="ef-spinner-box"></span></span>
                    <span id="btn-detect-proxy-label">${esc(detectingProxy ? m.btnDetectingProxy : m.btnDetectProxy)}</span>
                  </button>
                </div>
              </div>
            </div>
            <div class="ed-collapse is-compact" id="proxy-feedback-wrap" data-open="${Boolean(proxyFeedbackText)}">
              <div class="ed-collapse-inner">
                <div class="ed-proxy-feedback${proxyFeedbackTone === "ok" ? " tone-ok" : proxyFeedbackTone === "err" ? " tone-err" : ""}" id="proxy-feedback" role="${proxyFeedbackTone === "err" ? "alert" : "status"}">
                  <span class="ed-proxy-feedback-icon" id="proxy-feedback-icon" aria-hidden="true">${proxyFeedbackTone === "ok" ? ICON_STATUS_SUCCESS : proxyFeedbackTone === "err" ? ICON_STATUS_DANGER : ""}</span>
                  <span id="proxy-feedback-text">${esc(proxyFeedbackText)}</span>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="ed-grid-2">
          <div class="ed-field">
            <span class="ed-field-label"><span>${esc(m.fieldDelay)}</span><span class="ed-field-hint">${esc(m.fieldDelayUnit)}</span></span>
            <div class="ed-stepper">
              <button type="button" class="ed-stepper-btn" id="step-minus" aria-label="${esc(m.ariaDecrease)}">−</button>
              <span class="ed-stepper-val" id="step-val">${delayVal}s</span>
              <button type="button" class="ed-stepper-btn" id="step-plus" aria-label="${esc(m.ariaIncrease)}">+</button>
            </div>
          </div>

          <div class="ed-field">
            <span class="ed-field-label"><span>${esc(m.fieldSignedNotify)}</span></span>
            <div class="ed-seg" id="seg-notify" role="radiogroup" aria-label="${esc(m.ariaSignedNotify)}">
              <div class="ed-seg-indicator" aria-hidden="true"></div>
              <button type="button" class="ed-seg-btn" data-val="popup" aria-selected="${signedModeVal === "popup"}">${esc(m.notifyPopup)}</button>
              <button type="button" class="ed-seg-btn" data-val="native" aria-selected="${signedModeVal === "native"}">${esc(m.notifyNative)}</button>
              <button type="button" class="ed-seg-btn" data-val="silent" aria-selected="${signedModeVal === "silent"}">${esc(m.notifySilent)}</button>
            </div>
          </div>
        </div>

        <label class="ed-switch-row">
          <div>
            <div class="ed-switch-text">${esc(m.switchAutostartTitle)}</div>
            <div class="ed-switch-sub">${esc(m.switchAutostartSub)}</div>
          </div>
          <span class="ed-switch">
            <input type="checkbox" id="in-autostart" ${openAtLoginVal ? "checked" : ""} />
            <span class="ed-switch-track"><span class="ed-switch-thumb"></span></span>
          </span>
        </label>

        <div class="ed-pref-status" id="pref-msg"></div>

        <div>
          <button type="button" class="ed-manual-toggle" id="btn-manual-toggle" aria-expanded="${manualExpanded}">
            <span>${manualExpanded ? "▾" : "▸"}</span>
            <span>${esc(m.manualToggleLabel)}</span>
          </button>
          <div class="ed-manual-body" id="manual-body" ${manualExpanded ? "" : "hidden"}>
            <div class="ed-field">
              <label class="ed-field-label" for="in-cred">
                <span>SK_OAUTH_CRED_KEY</span>
                <span class="ed-field-hint">${esc(m.fieldCurrentPrefix)}${esc(boot.credMasked)}</span>
              </label>
              <div class="ed-input-wrap">
                <input class="ed-input" id="in-cred" type="password" placeholder="${esc(m.placeholderKeepCurrent)}" autocomplete="off" />
              </div>
            </div>

            <div class="ed-field">
              <label class="ed-field-label" for="in-token">
                <span>SK_TOKEN_CACHE_KEY</span>
                <span class="ed-field-hint">${esc(m.fieldCurrentPrefix)}${esc(boot.tokenMasked)}</span>
              </label>
              <div class="ed-input-wrap">
                <input class="ed-input" id="in-token" type="password" placeholder="${esc(m.placeholderKeepCurrent)}" autocomplete="off" />
              </div>
            </div>

            <div class="ed-grid-2">
              <div class="ed-field">
                <label class="ed-field-label" for="in-gameid"><span>${esc(m.fieldGameId)}</span></label>
                <div class="ed-input-wrap">
                  <input class="ed-input" id="in-gameid" type="text" value="${esc(boot.gameId || "")}" placeholder="${esc(m.placeholderGameId)}" />
                </div>
              </div>

              <div class="ed-field">
                <span class="ed-field-label"><span>${esc(m.fieldServer)}</span></span>
                <div class="ed-seg" id="seg-server" role="radiogroup" aria-label="${esc(m.ariaServer)}">
                  <div class="ed-seg-indicator" aria-hidden="true"></div>
                  <button type="button" class="ed-seg-btn" data-val="2" aria-selected="${serverVal === "2"}">${esc(m.serverAsia)}</button>
                  <button type="button" class="ed-seg-btn" data-val="3" aria-selected="${serverVal === "3"}">${esc(m.serverAmericasEurope)}</button>
                </div>
              </div>
            </div>

            <div class="ed-manual-actions">
              <button type="button" class="ef-btn ef-btn-light" id="btn-fetch-roles" style="height:30px;font-size:12px;">${esc(m.btnFetchRoles)}</button>
              <button class="ef-btn ef-btn-control" type="submit" style="height:30px;font-size:12px;">${esc(m.btnSaveManualCreds)}</button>
            </div>
            <div class="ed-save-msg" id="save-msg"></div>
          </div>
        </div>
      </form>`;

    const segLang = document.getElementById("seg-lang")!;
    const segProxy = document.getElementById("seg-proxy")!;
    const segServer = document.getElementById("seg-server");
    const segNotify = document.getElementById("seg-notify")!;
    const prefMsgEl = document.getElementById("pref-msg")!;
    requestAnimationFrame(() => {
      syncSegmentIndicator(segLang, false);
      syncSegmentIndicator(segProxy, false);
      if (segServer && manualExpanded) syncSegmentIndicator(segServer, false);
      syncSegmentIndicator(segNotify, false);
    });

    const proxyManualCollapse = document.getElementById("proxy-manual-collapse") as HTMLElement;
    const proxyManualInner = document.getElementById("proxy-manual-inner") as HTMLElement;
    const proxyInputWrap = document.getElementById("proxy-input-wrap") as HTMLElement;
    const proxyUrlInput = document.getElementById("in-proxy-url") as HTMLInputElement;
    const proxyFeedbackWrap = document.getElementById("proxy-feedback-wrap") as HTMLElement;
    const proxyFeedbackEl = document.getElementById("proxy-feedback") as HTMLElement;
    const proxyFeedbackIcon = document.getElementById("proxy-feedback-icon") as HTMLElement;
    const proxyFeedbackTextEl = document.getElementById("proxy-feedback-text") as HTMLElement;
    const detectProxyBtn = document.getElementById("btn-detect-proxy") as HTMLButtonElement;
    const detectProxyLabel = document.getElementById("btn-detect-proxy-label") as HTMLElement;
    const detectProxySpinner = detectProxyBtn.querySelector<HTMLElement>(".ef-spinner-slot-left")!;

    const setProxyFeedback = (tone: "" | "ok" | "err", text: string, invalid = false) => {
      proxyFeedbackTone = tone;
      proxyFeedbackText = text;
      proxyInputInvalid = invalid;
      proxyInputWrap.classList.toggle("is-invalid", invalid);
      proxyUrlInput.setAttribute("aria-invalid", String(invalid));
      proxyFeedbackWrap.dataset.open = String(Boolean(text));
      proxyFeedbackEl.className = `ed-proxy-feedback${tone === "ok" ? " tone-ok" : tone === "err" ? " tone-err" : ""}`;
      proxyFeedbackEl.setAttribute("role", tone === "err" ? "alert" : "status");
      proxyFeedbackIcon.innerHTML =
        tone === "ok" ? ICON_STATUS_SUCCESS : tone === "err" ? ICON_STATUS_DANGER : "";
      proxyFeedbackTextEl.textContent = text;
    };

    const setProxyManualOpen = (open: boolean) => {
      proxyManualCollapse.dataset.open = String(open);
      if (open) {
        proxyManualInner.removeAttribute("inert");
      } else {
        proxyManualInner.setAttribute("inert", "");
      }
    };

    const setDetectProxyBusy = (busy: boolean) => {
      detectingProxy = busy;
      detectProxyBtn.classList.toggle("is-loading", busy);
      detectProxyBtn.setAttribute("aria-busy", String(busy));
      detectProxySpinner.hidden = !busy;
      detectProxyLabel.textContent = busy ? t().btnDetectingProxy : t().btnDetectProxy;
    };

    const savePrefsNow = async (rerenderForLang = false, fromProxy = false) => {
      try {
        const nextBoot = await AppService.savePreferences({
          autoCheckinDelaySec: delayVal,
          signedNotifyMode: signedModeVal,
          language: langVal,
          proxyMode: proxyModeVal,
          proxyUrl: proxyUrlVal,
          openAtLogin: openAtLoginVal,
        });
        boot = nextBoot;
        langVal = boot.language || langVal;
        proxyModeVal = boot.proxyMode || proxyModeVal;
        proxyUrlVal = boot.proxyUrl ?? proxyUrlVal;
        signedModeVal = boot.signedNotifyMode || signedModeVal;
        delayVal = boot.autoCheckinDelaySec || delayVal;
        openAtLoginVal = boot.openAtLogin;
        if (rerenderForLang) {
          setActiveLocale(resolveClientLocale(boot.resolvedLanguage, boot.language));
          renderPanelShellChrome();
          renderConfigPane();
          const msgAfter = document.getElementById("pref-msg");
          if (msgAfter) {
            msgAfter.className = "ed-pref-status ed-save-msg ok";
            msgAfter.textContent = t().msgPrefSaved;
          }
          return;
        }
        if (proxyUrlInput.value !== proxyUrlVal && document.activeElement !== proxyUrlInput) {
          proxyUrlInput.value = proxyUrlVal;
        }
        if (fromProxy && proxyInputInvalid) {
          setProxyFeedback("", "", false);
        }
        prefMsgEl.className = "ed-pref-status ed-save-msg ok";
        prefMsgEl.textContent = t().msgPrefSaved;
      } catch (err) {
        if (fromProxy) {
          setProxyFeedback("err", String(err), true);
          return;
        }
        const target = document.getElementById("pref-msg") || prefMsgEl;
        target.className = "ed-pref-status ed-save-msg err";
        target.textContent = String(err);
      }
    };

    segLang.querySelectorAll<HTMLButtonElement>(".ed-seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        const nextLang = btn.dataset.val || "system";
        if (nextLang === langVal) return;
        langVal = nextLang;
        segLang.querySelectorAll(".ed-seg-btn").forEach((b) => b.setAttribute("aria-selected", String(b === btn)));
        syncSegmentIndicator(segLang, true);
        void savePrefsNow(true);
      });
    });

    segProxy.querySelectorAll<HTMLButtonElement>(".ed-seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        const nextMode = btn.dataset.val || "system";
        if (nextMode === proxyModeVal) return;
        proxyModeVal = nextMode;
        segProxy.querySelectorAll(".ed-seg-btn").forEach((b) => b.setAttribute("aria-selected", String(b === btn)));
        syncSegmentIndicator(segProxy, true);
        const isManual = proxyModeVal === "manual";
        setProxyManualOpen(isManual);
        if (!isManual) {
          setProxyFeedback("", "", false);
        } else {
          proxyUrlVal = proxyUrlInput.value.trim();
          if (!proxyUrlVal) {
            requestAnimationFrame(() => proxyUrlInput.focus());
          }
        }
        void savePrefsNow(false, true);
      });
    });

    proxyUrlInput.addEventListener("input", () => {
      if (proxyInputInvalid) {
        setProxyFeedback("", "", false);
      }
    });

    const commitProxyUrl = () => {
      const nextUrl = proxyUrlInput.value.trim();
      if (nextUrl === proxyUrlVal && boot.proxyUrl === nextUrl && !proxyInputInvalid) return;
      proxyUrlVal = nextUrl;
      void savePrefsNow(false, true);
    };
    proxyUrlInput.addEventListener("blur", commitProxyUrl);
    proxyUrlInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        commitProxyUrl();
        proxyUrlInput.blur();
      }
    });

    detectProxyBtn.addEventListener("click", async () => {
      if (detectingProxy) return;
      setDetectProxyBusy(true);
      try {
        const res = await AppService.detectProxy();
        setDetectProxyBusy(false);
        if (res?.bootstrap) {
          boot = res.bootstrap;
          proxyModeVal = boot.proxyMode || proxyModeVal;
          proxyUrlVal = boot.proxyUrl || "";
        }
        if (res?.found) {
          segProxy.querySelectorAll<HTMLButtonElement>(".ed-seg-btn").forEach((b) => {
            b.setAttribute("aria-selected", String(b.dataset.val === proxyModeVal));
          });
          syncSegmentIndicator(segProxy, true);
          setProxyManualOpen(proxyModeVal === "manual");
          proxyUrlInput.value = proxyUrlVal;
          setProxyFeedback("ok", res.message || "", false);
        } else {
          setProxyFeedback("err", res?.message || "", false);
        }
      } catch (err) {
        setDetectProxyBusy(false);
        setProxyFeedback("err", String(err), false);
      }
    });

    document.getElementById("btn-web-login")?.addEventListener("click", async () => {
      captureStage = "opened";
      captureMessage = t().msgOpeningLogin;
      capturedRoles = [];
      renderConfigPane();
      try {
        await AppService.startWebLogin();
      } catch (err) {
        captureStage = "error";
        captureMessage = t().msgOpenLoginFailed + String(err);
        renderConfigPane();
      }
    });

    document.getElementById("btn-clear-session")?.addEventListener("click", async () => {
      try {
        await AppService.clearLoginSession();
        captureStage = "";
        captureMessage = t().msgSessionCleared;
        capturedRoles = [];
        renderConfigPane();
      } catch (err) {
        captureStage = "error";
        captureMessage = t().msgClearSessionFailed + String(err);
        renderConfigPane();
      }
    });

    document.querySelectorAll<HTMLButtonElement>(".ed-role-item").forEach((item) => {
      item.addEventListener("click", async () => {
        const idx = Number(item.dataset.roleIdx);
        const role = capturedRoles[idx];
        if (!role) return;
        captureStage = "fetching_roles";
        captureMessage = t().msgBindingRole(role.nickname || role.roleId);
        capturedRoles = [];
        renderConfigPane();
        try {
          const res = await AppService.applyCapturedRole(role.roleId, role.serverId, role.nickname || "");
          if (res?.bootstrap) {
            boot = res.bootstrap;
            lastStatus = boot.status ?? null;
            lastSignIn = null;
            serverVal = boot.server || "2";
          } else {
            await syncFromBackend();
          }
          captureStage = "completed";
          captureMessage = res?.message || t().msgRoleBound;
          renderConfigPane();
        } catch (err) {
          captureStage = "error";
          captureMessage = t().msgRoleBindFailed + String(err);
          renderConfigPane();
        }
      });
    });

    document.getElementById("btn-manual-toggle")?.addEventListener("click", () => {
      manualExpanded = !manualExpanded;
      renderConfigPane();
    });

    document.getElementById("btn-fetch-roles")?.addEventListener("click", async () => {
      const credInput = (document.getElementById("in-cred") as HTMLInputElement)?.value || "";
      const tokenInput = (document.getElementById("in-token") as HTMLInputElement)?.value || "";
      const saveMsg = document.getElementById("save-msg");
      if (saveMsg) saveMsg.textContent = t().msgFetchingRoles;
      try {
        const roles = await AppService.fetchRolesForManual(credInput, tokenInput);
        if (!roles || roles.length === 0) {
          if (saveMsg) {
            saveMsg.className = "ed-save-msg err";
            saveMsg.textContent = t().msgNoRolesFound;
          }
          return;
        }
        if (roles.length === 1) {
          const r = roles[0];
          if (!r) return;
          const idEl = document.getElementById("in-gameid") as HTMLInputElement | null;
          if (idEl) idEl.value = r.roleId;
          serverVal = r.serverId || "2";
          if (segServer) {
            segServer.querySelectorAll(".ed-seg-btn").forEach((b) =>
              b.setAttribute("aria-selected", String((b as HTMLElement).dataset.val === serverVal)),
            );
            syncSegmentIndicator(segServer, true);
          }
          if (saveMsg) {
            saveMsg.className = "ed-save-msg ok";
            saveMsg.textContent = t().msgRoleAutoFilled(r.nickname || r.roleId, r.serverName);
          }
        } else {
          capturedRoles = roles;
          captureStage = "need_role_select";
          captureMessage = t().msgMultiRolesFound(roles.length);
          renderConfigPane();
        }
      } catch (err) {
        if (saveMsg) {
          saveMsg.className = "ed-save-msg err";
          saveMsg.textContent = String(err);
        }
      }
    });

    segServer?.querySelectorAll<HTMLButtonElement>(".ed-seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        serverVal = btn.dataset.val || "2";
        segServer.querySelectorAll(".ed-seg-btn").forEach((b) => b.setAttribute("aria-selected", String(b === btn)));
        syncSegmentIndicator(segServer, true);
      });
    });

    segNotify.querySelectorAll<HTMLButtonElement>(".ed-seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        const nextMode = btn.dataset.val || "popup";
        if (nextMode === signedModeVal) return;
        signedModeVal = nextMode;
        segNotify.querySelectorAll(".ed-seg-btn").forEach((b) => b.setAttribute("aria-selected", String(b === btn)));
        syncSegmentIndicator(segNotify, true);
        void savePrefsNow(false);
      });
    });

    const autostartInput = document.getElementById("in-autostart") as HTMLInputElement;
    autostartInput.addEventListener("change", () => {
      openAtLoginVal = autostartInput.checked;
      void savePrefsNow(false);
    });

    const stepValEl = document.getElementById("step-val")!;
    const btnMinus = document.getElementById("step-minus") as HTMLButtonElement;
    const btnPlus = document.getElementById("step-plus") as HTMLButtonElement;
    const updateStepper = () => {
      stepValEl.textContent = `${delayVal}s`;
      btnMinus.disabled = delayVal <= 3;
      btnPlus.disabled = delayVal >= 60;
    };
    const scheduleDelaySave = () => {
      if (delaySaveTimer) clearTimeout(delaySaveTimer);
      delaySaveTimer = window.setTimeout(() => {
        void savePrefsNow(false);
      }, 240);
    };
    updateStepper();
    btnMinus.addEventListener("click", () => {
      if (delayVal > 3) {
        delayVal--;
        updateStepper();
        scheduleDelaySave();
      }
    });
    btnPlus.addEventListener("click", () => {
      if (delayVal < 60) {
        delayVal++;
        updateStepper();
        scheduleDelaySave();
      }
    });

    document.getElementById("cfg-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      const saveMsg = document.getElementById("save-msg")!;
      saveMsg.className = "ed-save-msg";
      saveMsg.textContent = t().msgSavingConfig;
      const credEl = document.getElementById("in-cred") as HTMLInputElement | null;
      const tokenEl = document.getElementById("in-token") as HTMLInputElement | null;
      const gameEl = document.getElementById("in-gameid") as HTMLInputElement | null;
      try {
        const res = await AppService.saveConfig({
          cred: credEl?.value || "",
          token: tokenEl?.value || "",
          gameId: gameEl?.value || boot.gameId || "",
          server: serverVal,
          roleNickname: boot.roleNickname || "",
          autoCheckinDelaySec: delayVal,
          signedNotifyMode: signedModeVal,
          language: langVal,
          openAtLogin: openAtLoginVal,
        });
        if (res?.bootstrap) {
          boot = res.bootstrap;
          setActiveLocale(resolveClientLocale(boot.resolvedLanguage, boot.language));
          lastStatus = boot.status ?? null;
          lastSignIn = null;
          langVal = boot.language || langVal;
          renderPanelShellChrome();
        } else {
          await syncFromBackend();
        }
        renderConfigPane();
        const msgAfter = document.getElementById("save-msg");
        if (msgAfter) {
          msgAfter.className = boot.credentialsExpired || boot.authState === "error" ? "ed-save-msg err" : "ed-save-msg ok";
          msgAfter.textContent = res?.message || t().msgSavedFallback;
        }
      } catch (err) {
        saveMsg.className = "ed-save-msg err";
        saveMsg.textContent = String(err);
      }
    });
  };

  const renderAboutPane = async () => {
    const m = t();
    const ver = boot.appVersion || "0.1.0";
    let logsSectionHtml = "";
    if (logsExpanded) {
      const logs = await AppService.getRecentLogs(60);
      logsSectionHtml = `
        <div class="ed-logs-collapse-body">
          <div class="ef-micro-row">
            <span>// ${esc(m.logsPathLabel)}${esc(boot.logPath)}</span>
            <button type="button" class="ef-btn ef-btn-light" id="btn-refresh-log" style="height:26px;min-width:60px;padding:0 10px;font-size:12px;">${esc(m.logsRefresh)}</button>
          </div>
          <pre class="ed-log-box" id="log-box">${esc((logs || []).join("\n") || m.logsEmpty)}</pre>
        </div>`;
    }

    bodyEl.innerHTML = `
      <section class="ed-pane">
        <div class="ed-about-card">
          <div class="ed-about-hero">
            <img class="ed-about-icon" src="${esc(appIconUrl)}" alt="Endfield SKPORT Check-In" />
            <div class="ed-about-meta">
              <div class="ed-about-title-row">
                <span class="ed-about-name">Endfield SKPORT Check-In</span>
                <span class="ed-about-ver">v${esc(ver)}</span>
              </div>
              <div class="ed-about-license">${esc(m.aboutLicense)}</div>
            </div>
          </div>
          <div class="ed-about-tagline">${esc(m.aboutTagline)}</div>
          <div class="ed-about-links">
            <button type="button" class="ef-btn ef-btn-light" data-ext-url="https://github.com/FallingMY/endfield-skport-checkin" style="height:28px;font-size:12px;">${esc(m.aboutGithub)}</button>
            <button type="button" class="ef-btn ef-btn-light" data-ext-url="https://github.com/FallingMY/endfield-skport-checkin/releases" style="height:28px;font-size:12px;">${esc(m.aboutReleases)}</button>
            <button type="button" class="ef-btn ef-btn-light" data-ext-url="https://github.com/FallingMY/endfield-skport-checkin/issues" style="height:28px;font-size:12px;">${esc(m.aboutIssues)}</button>
          </div>
          <div class="ed-about-disclaimer">${esc(m.aboutDisclaimer)}</div>
        </div>

        <div>
          <button type="button" class="ed-manual-toggle" id="btn-logs-toggle" aria-expanded="${logsExpanded}">
            <span>${logsExpanded ? "▾" : "▸"}</span>
            <span>${esc(m.aboutLogsToggle)}</span>
          </button>
          ${logsSectionHtml}
        </div>
      </section>`;

    bodyEl.querySelectorAll<HTMLButtonElement>("[data-ext-url]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const u = btn.dataset.extUrl;
        if (u) void AppService.openExternalURL(u);
      });
    });

    document.getElementById("btn-logs-toggle")?.addEventListener("click", () => {
      logsExpanded = !logsExpanded;
      void renderAboutPane();
    });

    const logBox = document.getElementById("log-box");
    if (logBox) logBox.scrollTop = logBox.scrollHeight;
    document.getElementById("btn-refresh-log")?.addEventListener("click", () => void renderAboutPane());
  };

  const switchTab = async (next: PanelTab, animate: boolean) => {
    activeTab = next;
    if (next !== "status") {
      lastRenderedStatusKey = "";
    }
    mainTabs.querySelectorAll<HTMLButtonElement>(".ed-seg-btn").forEach((b) => {
      b.setAttribute("aria-selected", String(b.dataset.tab === next));
    });
    syncSegmentIndicator(mainTabs, animate);
    if (next === "status") renderStatusPane();
    else if (next === "config") renderConfigPane();
    else await renderAboutPane();
  };

  mainTabs.querySelectorAll<HTMLButtonElement>(".ed-seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const next = (btn.dataset.tab as PanelTab) || "status";
      if (next !== activeTab) {
        void switchTab(next, true);
      }
    });
  });

  events.authCapture.on((payload: AuthCapturePayload) => {
    captureStage = payload.stage || "";
    captureMessage = payload.message || "";
    capturedRoles = payload.roles || [];
    if (payload.bootstrap) {
      boot = payload.bootstrap;
      lastStatus = boot.status ?? null;
      lastSignIn = boot.lastSignIn ?? null;
      serverVal = boot.server || "2";
    }
    if (activeTab === "config") {
      renderConfigPane();
    } else if (activeTab === "status" && payload.stage === "completed") {
      renderStatusPane();
    }
  });

  events.stateSync.on((payload: StateSyncPayload) => {
    if (payload.bootstrap) {
      boot = payload.bootstrap;
      lastStatus = boot.status ?? null;
      serverVal = boot.server || "2";
    }
    if (payload.error || boot.initError) {
      lastSignIn = null;
    } else if (payload.lastSignIn) {
      lastSignIn = payload.lastSignIn;
    } else if (boot.lastSignIn) {
      lastSignIn = boot.lastSignIn;
    }
    toastActive = Boolean(payload.toastActive);

    if (payload.switchTab && (payload.switchTab === "status" || payload.switchTab === "config" || payload.switchTab === "logs")) {
      if (payload.switchTab === "logs") logsExpanded = true;
      void switchTab(payload.switchTab, true);
      return;
    }
    if (activeTab === "status") {
      renderStatusPane();
    } else if (activeTab === "config") {
      renderConfigPane();
    }
  });

  await switchTab(activeTab, false);

  // When manually opened with configured credentials and no fresh 5m cache,
  // automatically run a read-only status & token check in the background.
  const hasFreshCache = Boolean(boot.status && boot.statusExpiresAt && Date.now() < Date.parse(boot.statusExpiresAt));
  if (boot.hasCredentials && !hasFreshCache && !boot.initError && boot.authState === "unknown") {
    isChecking = true;
    if (activeTab === "status") renderStatusPane();
    try {
      await AppService.checkStatus(false);
    } catch {
      // Captured in backend BootstrapState.
    }
    await syncFromBackend();
    isChecking = false;
    if (activeTab === "status") renderStatusPane();
    else if (activeTab === "config") renderConfigPane();
  }
}

async function init() {
  const boot = await AppService.getBootstrap();
  setActiveLocale(resolveClientLocale(boot.resolvedLanguage, boot.language));
  const params = new URLSearchParams(window.location.search);
  const viewParam = params.get("view");
  const fromPanel = params.get("from") === "panel";
  const mode = viewParam || boot.viewMode;
  if (mode === "toast") {
    renderToast(boot, fromPanel);
  } else {
    const tab = (boot.initialTab as PanelTab) || "status";
    await renderPanel(boot, tab);
  }
}

void init();
