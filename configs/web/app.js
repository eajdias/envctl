"use strict";

(function () {
  const $ = (sel) => document.querySelector(sel);
  const esc = (s) =>
    String(s == null ? "" : s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  const now = () => new Date().toTimeString().slice(0, 8);

  let diagnostics = [];
  let backups = [];
  let pendingCodes = [];
  let applying = null;
  let auditing = false;
  let auditStartedAt = 0;
  let auditTicker = null;

  function appendLog(text, target) {
    const box = $(target || "#log");
    const line = document.createElement("div");
    line.textContent = "[" + now() + "] " + text;
    box.appendChild(line);
    box.scrollTop = box.scrollHeight;
  }

  function toast(msg) {
    const t = $("#toast");
    t.textContent = msg;
    t.classList.add("open");
    clearTimeout(t._timer);
    t._timer = setTimeout(() => t.classList.remove("open"), 2800);
  }

  function csrfToken() {
    const prefix = "envctl_csrf_";
    for (const part of document.cookie.split(";")) {
      const cookie = part.trim();
      if (cookie.startsWith(prefix)) return cookie.slice(cookie.indexOf("=") + 1);
    }
    return "";
  }

  async function api(method, path, body) {
    const opts = { method, credentials: "same-origin", headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    if (method !== "GET") opts.headers["X-Envctl-CSRF"] = csrfToken();
    const res = await fetch(path, opts);
    let data = {};
    try {
      data = await res.json();
    } catch (err) {
      data = {};
    }
    if (!res.ok) {
      throw new Error(data.error || "HTTP " + res.status);
    }
    return data;
  }

  function setArmed(armed) {
    const chip = $("#mode-chip");
    chip.textContent = armed ? "check-mode · mutação autorizada" : "modo inspeção · read-only";
    chip.classList.toggle("armed", armed);
  }

  function counts() {
    const errors = diagnostics.filter((d) => d.status === "ERROR");
    const warns = diagnostics.filter((d) => d.status === "WARNING");
    const manual = diagnostics.filter((d) => d.status === "INFO" || d.status === "WARN_MANUAL");
    const ok = diagnostics.filter((d) => d.status === "OK");
    return { errors, warns, manual, ok };
  }

  function elapsedSeconds() {
    if (!auditStartedAt) return 0;
    return Math.max(0, Math.floor((Date.now() - auditStartedAt) / 1000));
  }

  function metaText() {
    const c = counts();
    if (auditing) {
      let text = "Verificando… " + elapsedSeconds() + "s · " + diagnostics.length + " verificações até agora";
      if (diagnostics.length) {
        text += " · " + c.ok.length + " OK · " + c.warns.length + " avisos · " + c.errors.length + " erros";
      }
      return text;
    }
    if (!diagnostics.length) return "Aguardando o envctl…";
    return (
      diagnostics.length +
      " verificações · " +
      c.ok.length +
      " OK · " +
      c.errors.length +
      " erros · " +
      c.warns.length +
      " avisos · " +
      c.manual.length +
      " manuais"
    );
  }

  function startAuditTicker() {
    stopAuditTicker();
    auditTicker = setInterval(() => {
      if (!auditing) return;
      $("#progress-meta").textContent = metaText();
    }, 500);
  }

  function stopAuditTicker() {
    if (auditTicker) {
      clearInterval(auditTicker);
      auditTicker = null;
    }
  }

  function itemHTML(d, actionable) {
    const sev =
      d.status === "ERROR"
        ? '<span class="sev err">ERRO</span>'
        : d.status === "WARNING"
        ? '<span class="sev warn">AVISO</span>'
        : "";
    const cmd = d.primary_action || d.fix_hint || "";
    const cmdHTML = cmd
      ? '<div class="item-cmd"><b>$</b> ' +
        esc(cmd) +
        (actionable ? ' <span class="ok">· seguro · com backup</span>' : "") +
        "</div>"
      : "";
    const fixBtn =
      actionable && d.primary_action && d.code
        ? '<div class="item-actions"><button class="btn small" type="button" data-fix-code="' + esc(d.code) + '">Corrigir</button></div>'
        : "";
    return (
      '<div class="item"><div class="item-top"><span class="dot ' +
      (d.status === "ERROR" ? "" : "warn") +
      '"></span><div class="item-main"><p class="item-title">' +
      esc(d.target || d.system || "check") +
      " " +
      sev +
      '</p><p class="item-desc">' +
      esc(d.details || "") +
      "</p>" +
      cmdHTML +
      fixBtn +
      "</div></div></div>"
    );
  }

  function toggleSection(sel, count, countSel) {
    $(sel).classList.toggle("hidden", count === 0);
    if (count > 0) $(countSel).textContent = count + (count === 1 ? " item" : " itens");
  }

  function render() {
    const c = counts();
    const title = $("#title");

    $("#bar").classList.toggle("indeterminate", auditing);
    if (auditing) {
      title.textContent = "Verificando seu ambiente…";
      title.className = "";
      $("#eyebrow").textContent = "Auditoria em andamento";
      $("#recommend").classList.add("hidden");
      $("#progress").style.width = "";
    } else if (!diagnostics.length) {
      title.textContent = "Aguardando o envctl…";
      title.className = "";
    } else if (c.errors.length) {
      title.textContent = c.errors.length + (c.errors.length === 1 ? " erro para corrigir primeiro" : " erros para corrigir primeiro");
      title.className = "bad";
      $("#recommend").classList.remove("hidden");
      $("#recommend").classList.add("urgent");
      $("#recommend-kicker").textContent = "Prioridade 1 · erros";
      $("#recommend-text").textContent =
        "Aplicar " + c.errors.length + " correção(ões) de erro agora. Avisos e itens manuais ficam para depois.";
      $("#btn-fix-priority").textContent = "Corrigir erros";
      $("#btn-fix-priority").dataset.group = "ERROR";
      $("#eyebrow").textContent = "Auditoria concluída";
    } else if (c.warns.length) {
      title.textContent = c.warns.length + (c.warns.length === 1 ? " aviso para revisar" : " avisos para revisar");
      title.className = "";
      $("#recommend").classList.remove("hidden");
      $("#recommend").classList.remove("urgent");
      $("#recommend-kicker").textContent = "Prioridade 2 · avisos";
      $("#recommend-text").textContent = "Aplicar " + c.warns.length + " correção(ões) de aviso. Nenhum item manual é tocado.";
      $("#btn-fix-priority").textContent = "Corrigir avisos";
      $("#btn-fix-priority").dataset.group = "WARNING";
      $("#eyebrow").textContent = "Auditoria concluída";
    } else {
      title.textContent = "Ambiente em ordem";
      title.className = "good";
      $("#recommend").classList.add("hidden");
      $("#eyebrow").textContent = "Auditoria concluída";
      setArmed(false);
    }

    $("#progress-meta").textContent = metaText();
    if (!auditing && diagnostics.length) {
      const done = c.ok.length + c.errors.length + c.warns.length + c.manual.length;
      $("#progress").style.width = Math.round((done / diagnostics.length) * 100) + "%";
    }

    const actionable = !auditing;
    $("#errors").innerHTML = c.errors.map((d) => itemHTML(d, actionable)).join("");
    $("#warns").innerHTML = c.warns.map((d) => itemHTML(d, actionable)).join("");
    $("#manual").innerHTML = c.manual.map((d) => itemHTML(d, false)).join("");
    toggleSection("#errors-section", c.errors.length, "#errors-count");
    toggleSection("#warns-section", c.warns.length, "#warns-count");
    toggleSection("#manual-section", c.manual.length, "#manual-count");

    renderBackups();
  }

  function renderBackups() {
    const list = $("#backups-list");
    if (!backups.length) {
      list.innerHTML = '<div class="backup-row">Nenhum backup criado ainda.</div>';
      return;
    }
    list.innerHTML = backups
      .map((p) => '<div class="backup-row"><code>' + esc(p) + '</code><button type="button" data-restore="' + esc(p) + '">Restaurar</button></div>')
      .join("");
  }

  function applyState(data) {
    if (Array.isArray(data.diagnostics)) diagnostics = data.diagnostics;
    if (Array.isArray(data.backups)) backups = data.backups;
    if (typeof data.auditing === "boolean") {
      auditing = data.auditing;
      if (auditing) {
        if (!auditStartedAt) auditStartedAt = Date.now();
        startAuditTicker();
      } else {
        stopAuditTicker();
      }
    }
    render();
  }

  async function loadConsole() {
    try {
      applyState(await api("GET", "/api/console"));
    } catch (err) {
      appendLog("falha ao carregar estado: " + err.message);
    }
  }

  function handleEvent(ev) {
    switch (ev.type) {
      case "audit.start":
        diagnostics = [];
        auditing = true;
        auditStartedAt = Date.now();
        startAuditTicker();
        appendLog("audit.start " + (ev.command || ""));
        render();
        break;
      case "audit.diagnostic":
        if (ev.diagnostic) {
          diagnostics.push(ev.diagnostic);
          appendLog("[" + ev.diagnostic.status + "] " + ev.diagnostic.system + " · " + ev.diagnostic.target);
          render();
        }
        break;
      case "audit.done":
        auditing = false;
        stopAuditTicker();
        appendLog("auditoria concluída (" + (ev.total || diagnostics.length) + " verificações)");
        render();
        loadConsole();
        break;
      case "run.step":
        appendLog("step " + (ev.step || "") + " " + (ev.current || 0) + "/" + (ev.total || 0), "#run-log");
        break;
      case "run.outcome":
        appendLog("outcome " + (ev.outcome || "") + " " + (ev.step || ""), "#run-log");
        break;
      case "run.backup":
        if (ev.backup_path && !backups.includes(ev.backup_path)) {
          backups.push(ev.backup_path);
          renderBackups();
        }
        appendLog("backup " + (ev.backup_path || ""), "#run-log");
        break;
      case "session.done":
        appendLog("done " + (ev.message || ""), "#run-log");
        break;
      default:
        appendLog(ev.type || "event");
    }
  }

  function connectEvents() {
    const source = new EventSource("/events");
    source.onmessage = (msg) => {
      try {
        handleEvent(JSON.parse(msg.data));
      } catch (err) {
        appendLog("evento inválido: " + err.message);
      }
    };
    source.onerror = () => {
      if (!diagnostics.length) $("#eyebrow").textContent = "Reconexão com o envctl…";
    };
  }

  function actionableCodes(group) {
    return diagnostics
      .filter((d) => d.status === group && d.code && d.primary_action)
      .map((d) => d.code);
  }

  async function askConfirm(codes) {
    if (!codes.length) {
      toast("Nada aplicável neste grupo");
      return;
    }
    try {
      const preview = await api("POST", "/api/preview", { codes });
      const commands = preview.commands || [];
      if (!commands.length) {
        toast("Nenhum comando aplicável");
        return;
      }
      pendingCodes = codes;
      $("#confirm-desc").textContent =
        codes.length + (codes.length === 1 ? " correção será executada" : " correções serão executadas") +
        " via os comandos idempotentes do envctl. Nada é escrito antes da sua autorização.";
      $("#confirm-cmds").textContent = commands.join("\n");
      $("#confirm-sheet").classList.add("open");
      $("#btn-authorize").focus();
    } catch (err) {
      toast("Falha ao preparar: " + err.message);
    }
  }

  function closeConfirm() {
    $("#confirm-sheet").classList.remove("open");
  }

  function startUndoCountdown(seconds) {
    const bar = $("#undo-bar");
    const text = $("#undo-text");
    bar.classList.add("open");
    let left = seconds;
    text.textContent = "Aplicando " + pendingCodes.length + " correção(ões) em " + left + "s…";
    const timer = setInterval(() => {
      left -= 1;
      if (left > 0) {
        text.textContent = "Aplicando " + pendingCodes.length + " correção(ões) em " + left + "s…";
      } else {
        text.textContent = "Aplicando…";
        clearInterval(timer);
      }
    }, 1000);
    return timer;
  }

  async function authorize() {
    const codes = pendingCodes.slice();
    if (!codes.length) return;
    closeConfirm();
    setArmed(true);
    const seconds = 3;
    const ticker = startUndoCountdown(seconds);
    $("#btn-undo").disabled = false;
    try {
      applying = api("POST", "/api/apply", { codes, undo_seconds: seconds });
      const data = await applying;
      clearInterval(ticker);
      $("#undo-bar").classList.remove("open");
      if (data.status === "undone") {
        setArmed(false);
        toast("Aplicação cancelada · nenhuma alteração feita");
      } else {
        applyState(data);
        toast(codes.length + " correção(ões) aplicada(s) · backups disponíveis");
      }
    } catch (err) {
      clearInterval(ticker);
      $("#undo-bar").classList.remove("open");
      setArmed(false);
      toast("Falha ao aplicar: " + err.message);
    } finally {
      applying = null;
      pendingCodes = [];
    }
  }

  async function undoApply() {
    $("#btn-undo").disabled = true;
    try {
      let data = await api("POST", "/api/undo", {});
      if (!data.undone) {
        await new Promise((resolve) => setTimeout(resolve, 60));
        data = await api("POST", "/api/undo", {});
      }
      if (data.undone) {
        $("#undo-text").textContent = "Cancelado";
      }
    } catch (err) {
      toast("Falha ao desfazer: " + err.message);
    } finally {
      $("#btn-undo").disabled = false;
    }
  }

  async function restoreBackup(path) {
    try {
      const data = await api("POST", "/api/backups/restore", { path });
      applyState(data);
      toast("Backup restaurado");
    } catch (err) {
      toast("Falha ao restaurar: " + err.message);
    }
  }

  $("#btn-fix-priority").addEventListener("click", (e) => {
    const group = e.currentTarget.dataset.group || "ERROR";
    askConfirm(actionableCodes(group));
  });
  $("#btn-authorize").addEventListener("click", authorize);
  $("#btn-cancel-confirm").addEventListener("click", () => {
    closeConfirm();
    pendingCodes = [];
    toast("Nenhuma alteração feita (read-only)");
  });
  $("#btn-undo").addEventListener("click", undoApply);

  ["#errors", "#warns"].forEach((sel) => {
    $(sel).addEventListener("click", (e) => {
      const btn = e.target.closest("[data-fix-code]");
      if (btn) askConfirm([btn.dataset.fixCode]);
    });
  });
  $("#backups-list").addEventListener("click", (e) => {
    const btn = e.target.closest("[data-restore]");
    if (btn) restoreBackup(btn.dataset.restore);
  });

  $("#btn-backups").addEventListener("click", () => {
    const open = $("#backups-list").classList.toggle("open");
    $("#btn-backups").textContent = open ? "Ocultar backups" : "Ver backups";
  });
  $("#btn-log").addEventListener("click", () => {
    const open = $("#log").classList.toggle("open");
    $("#btn-log").textContent = open ? "Ocultar log" : "Abrir log";
  });
  $("#btn-theme").addEventListener("click", () => {
    const light = document.body.classList.toggle("light");
    $("#btn-theme").textContent = light ? "tema escuro" : "tema claro";
  });

  function showView(view) {
    ["doctor", "parts", "run"].forEach((name) => {
      $("#tab-" + name).classList.toggle("active", name === view);
      $("#view-" + name).classList.toggle("hidden", name !== view);
    });
  }
  $("#tab-doctor").addEventListener("click", () => showView("doctor"));
  $("#tab-parts").addEventListener("click", () => showView("parts"));
  $("#tab-run").addEventListener("click", () => showView("run"));

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      closeConfirm();
    }
  });

  loadConsole();
  connectEvents();
})();
