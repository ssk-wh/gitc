(() => {
  const REPO = "ssk-wh/gitc";
  const API = `https://api.github.com/repos/${REPO}/releases?per_page=30`;
  const lang = (document.documentElement.lang || "en").toLowerCase().startsWith("zh") ? "zh" : "en";
  const strings = {
    en: {
      latest: "Latest release",
      detected: "Detected %s · change the platform below",
      detecting: "Detecting your platform…",
      fetching: "Fetching release list…",
      unavailable: "Could not reach GitHub. Use the release page to download.",
      assetMissing: "No build for this platform in this release. Opening the release page.",
      selected: "Selected %s · %s",
      download: "Download %s",
      downloadFor: "Download for %s",
      copied: "Copied",
      copyFailed: "Select the command and copy it manually",
    },
    zh: {
      latest: "最新版本",
      detected: "已识别 %s · 可在下方切换平台",
      detecting: "正在识别你的系统…",
      fetching: "正在获取版本列表…",
      unavailable: "暂时无法连接 GitHub，请打开 Release 页面下载。",
      assetMissing: "该版本没有此平台的构建，正在打开 Release 页面。",
      selected: "已选择 %s · %s",
      download: "下载 %s",
      downloadFor: "下载 %s 版",
      copied: "已复制",
      copyFailed: "请选中命令后手动复制",
    },
  }[lang];

  // 优先提供带版本号的安装包；旧版本/API 受限时回退到单文件二进制。
  const platforms = [
    { id: "windows-amd64", label: "Windows x64", asset: "gitc-setup-%TAG%-windows-amd64.exe", alt: "gitc-%TAG%-windows-amd64.exe", legacy: "gitc-windows-amd64.exe" },
    { id: "windows-arm64", label: "Windows ARM64", asset: "gitc-setup-%TAG%-windows-arm64.exe", alt: "gitc-%TAG%-windows-arm64.exe", legacy: "gitc-windows-arm64.exe" },
    { id: "macos-amd64", label: "macOS Intel", asset: "gitc-%TAG%-darwin-amd64.pkg", alt: "gitc-%TAG%-darwin-amd64", legacy: "gitc-darwin-amd64" },
    { id: "macos-arm64", label: "macOS Apple Silicon", asset: "gitc-%TAG%-darwin-arm64.pkg", alt: "gitc-%TAG%-darwin-arm64", legacy: "gitc-darwin-arm64" },
    { id: "linux-amd64", label: "Linux x64", asset: "gitc-%TAG%-linux-amd64.deb", alt: "gitc-%TAG%-linux-amd64", legacy: "gitc-linux-amd64" },
    { id: "linux-arm64", label: "Linux ARM64", asset: "gitc-%TAG%-linux-arm64.deb", alt: "gitc-%TAG%-linux-arm64", legacy: "gitc-linux-arm64" },
  ];

  function withTag(name, tag) {
    return tag ? name.replace("%TAG%", tag) : name;
  }

  const state = { releases: [], latest: null, version: "", platform: "linux-amd64", ready: false };
  const $ = (sel) => document.querySelector(sel);
  const platformSelect = $("#platformSelect");
  const versionSelect = $("#versionSelect");
  const heroDownload = $("#heroDownload");
  const panelDownload = $("#panelDownload");
  const heroPlatform = $("#heroPlatform");
  const detectNote = $("#detectNote");
  const downloadHint = $("#downloadHint");

  function platformById(id) {
    return platforms.find((p) => p.id === id) || platforms[4];
  }

  function detectPlatform() {
    const ua = (navigator.userAgent || "").toLowerCase();
    const p = ((navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || "").toLowerCase();
    let os = "linux";
    if (p.includes("win") || ua.includes("windows")) os = "windows";
    else if (p.includes("mac") || ua.includes("mac os")) os = "macos";
    let arch = /arm64|aarch64/.test(ua) ? "arm64" : "amd64";
    return `${os}-${arch}`;
  }

  function updateDetectNote() {
    if (!detectNote) return;
    detectNote.textContent = strings.detected.replace("%s", platformById(state.platform).label);
  }

  function releaseByTag(tag) {
    return state.releases.find((r) => r.tag_name === tag) || state.latest;
  }

  function assetFor(release, pid) {
    if (!release || !Array.isArray(release.assets)) return null;
    const p = platformById(pid);
    const tag = release.tag_name || "";
    const names = [withTag(p.asset, tag), withTag(p.alt, tag), p.legacy]
      .filter(Boolean)
      .map((n) => n.toLowerCase());
    for (const name of names) {
      const hit = release.assets.find((a) => (a.name || "").toLowerCase() === name);
      if (hit) return hit;
    }
    return null;
  }

  function setLink(el, href) {
    if (!el) return;
    el.href = href;
  }

  function updateDownloadLinks() {
    const release = releaseByTag(state.version) || state.latest;
    const latest = state.latest;
    const platform = platformById(state.platform);
    const asset = assetFor(release, state.platform);
    const latestAsset = assetFor(latest, state.platform);
    // GitHub 的 /releases/latest/download/<asset> 即使 API 被限流也能直接下载最新构建。
    const fallbackLatest = `https://github.com/${REPO}/releases/latest/download/${platform.legacy}`;
    const latestUrl = latestAsset ? latestAsset.browser_download_url : fallbackLatest;

    if (heroDownload) {
      setLink(heroDownload, latestUrl);
      if (heroPlatform) heroPlatform.textContent = platform.label;
    }
    document.querySelectorAll("[data-download]").forEach((el) => setLink(el, latestUrl));

    if (panelDownload) {
      const panelUrl = asset ? asset.browser_download_url : release ? (release === latest ? fallbackLatest : release.html_url) : fallbackLatest;
      setLink(panelDownload, panelUrl);
      panelDownload.textContent = strings.download.replace("%s", release ? `${release.tag_name} · ${platform.label}` : platform.label);
    }
    if (downloadHint) {
      if (!state.ready) {
        downloadHint.textContent = strings.fetching;
      } else if (!latest) {
        downloadHint.textContent = strings.unavailable;
      } else {
        downloadHint.textContent = strings.selected.replace("%s", release.tag_name).replace("%s", platform.label);
      }
    }
  }

  function fillPlatforms() {
    if (!platformSelect) return;
    platformSelect.innerHTML = "";
    platforms.forEach((p) => {
      const option = document.createElement("option");
      option.value = p.id;
      option.textContent = p.label;
      platformSelect.append(option);
    });
    platformSelect.value = state.platform;
  }

  function fillVersions() {
    if (!versionSelect) return;
    versionSelect.innerHTML = "";
    state.releases.forEach((release, index) => {
      const option = document.createElement("option");
      option.value = release.tag_name;
      option.textContent = index === 0 ? `${release.tag_name} · ${strings.latest}` : release.tag_name;
      versionSelect.append(option);
    });
    if (state.releases.length) {
      state.version = state.releases[0].tag_name;
      versionSelect.value = state.version;
    }
  }

  async function loadReleases() {
    try {
      const response = await fetch(API, { headers: { Accept: "application/vnd.github+json" } });
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const data = await response.json();
      state.releases = (Array.isArray(data) ? data : []).filter((r) => !r.draft);
      state.latest = state.releases[0] || null;
      state.ready = true;
      fillVersions();
      updateDownloadLinks();
    } catch (error) {
      state.ready = true;
      state.latest = null;
      updateDownloadLinks();
    }
  }

  if (platformSelect) {
    state.platform = detectPlatform();
    fillPlatforms();
    updateDetectNote();
    platformSelect.addEventListener("change", () => {
      state.platform = platformSelect.value;
      updateDetectNote();
      updateDownloadLinks();
    });
  }
  if (versionSelect) {
    versionSelect.addEventListener("change", () => {
      state.version = versionSelect.value;
      updateDownloadLinks();
    });
  }

  if (navigator.userAgentData && navigator.userAgentData.getHighEntropyValues) {
    navigator.userAgentData.getHighEntropyValues(["architecture", "bitness"]).then((values) => {
      const arch = values.architecture === "arm" ? "arm64" : values.bitness === "64" ? "amd64" : "";
      if (!arch) return;
      const os = state.platform.split("-")[0];
      state.platform = `${os}-${arch}`;
      if (platformSelect) platformSelect.value = state.platform;
      updateDetectNote();
      updateDownloadLinks();
    }).catch(() => {});
  }

  document.querySelectorAll("[data-copy]").forEach((button) => {
    button.addEventListener("click", async () => {
      const text = button.getAttribute("data-copy") || "";
      try {
        await navigator.clipboard.writeText(text);
        toast(strings.copied);
      } catch (error) {
        const range = document.createRange();
        const code = button.parentElement && button.parentElement.querySelector("code");
        if (code) {
          range.selectNodeContents(code);
          const selection = window.getSelection();
          selection.removeAllRanges();
          selection.addRange(range);
          toast(strings.copyFailed);
        }
      }
    });
  });

  let toastTimer = 0;
  function toast(message) {
    const el = $("#toast");
    if (!el) return;
    el.textContent = message;
    el.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.remove("show"), 1800);
  }

  // 首屏命令行：gitc → 删除 → gitc -C repo → 删除，循环
  const typeEl = document.getElementById("heroType");
  if (typeEl) {
    const phrases = ["gitc", "gitc -C repo"];
    const reduce = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (reduce) {
      typeEl.textContent = phrases[0];
    } else {
      let idx = 0;
      let chars = 0;
      let deleting = false;
      const step = () => {
        const text = phrases[idx];
        chars += deleting ? -1 : 1;
        typeEl.textContent = text.slice(0, chars);
        let wait = deleting ? 55 : 120;
        if (!deleting && chars >= text.length) {
          deleting = true;
          wait = 1500;
        } else if (deleting && chars <= 0) {
          deleting = false;
          idx = (idx + 1) % phrases.length;
          wait = 550;
        }
        setTimeout(step, wait);
      };
      setTimeout(step, 600);
    }
  }

  updateDownloadLinks();
  loadReleases();
})();
