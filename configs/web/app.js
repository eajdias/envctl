"use strict";

(function () {
  const $ = (sel) => document.querySelector(sel);
  const esc = (s) =>
    String(s == null ? "" : s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  const now = () => new Date().toTimeString().slice(0, 8);

  let diagnostics = [];
  let logLines = 0;

  function appendLog(text) {
    const box = $("#log");
    const line = document.createElement("div");
    line.textContent = "[" + now() + "] " + text;
    box.appendChild(line);
    box.scrollTop = box.scrollHeight;
    logLines += 1;
  }

  function itemHTML(d) {
    const sev =
      d.status === "ERROR"
        ? '<span class="sev err">ERRO</span>'
        : d.status === "WARNING"
        ? '<span class="sev warn">AVISO</span>'
        : "";
    const cmd = d.primary_action || d.fix_hint || "";
    const cmdHTML = cmd
      ? '<div class="item-cmd"><b>$</b> ' + esc(cmd) + ' <span class="ok">· seguro · com backup</span></div>'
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
      "</div></div></div>"
    );
  }

  function renderDiagnostics() {
    const errors = diagnostics.filter((d) => d.status === "ERROR");
    const warns = diagnostics.filter((d) => d.status === "WARNING");
    const manual = diagnostics.filter((d) => d.status === "INFO" || d.status === "WARN_MANUAL");
    const ok = diagnostics.filter((d) => d.status === "OK");

    $("#progress-meta").textContent =
      diagnostics.length +
      " verificações · " +
      ok.length +
      " OK · " +
      errors.length +
      " erros · " +
      warns.length +
      " avisos · " +
      manual.length +
      " manuais";

    $("#eyebrow").textContent = "Auditoria em andamento";

    const title = $("#title");
    if (errors.length) {
      title.textContent = errors.length + (errors.length === 1 ? " erro para corrigir primeiro" : " erros para corrigir primeiro");
      title.className = "bad";
      $("#recommend").classList.remove("hidden");
      $("#recommend").classList.add("urgent");
      $("#recommend-kicker").textContent = "Prioridade 1 · erros";
      $("#recommend-text").textContent =
        "Aplicar " + errors.length + " correção(ões) de erro agora. Avisos e itens manuais ficam para depois.";
      $("#btn-fix-priority").textContent = "Corrigir erros";
      $("#btn-fix-priority").dataset.group = "ERROR";
    } else if (warns.length) {
      title.textContent = warns.length + (warns.length === 1 ? " aviso restante" : " avisos restantes");
      title.className = "";
      $("#recommend").classList.remove("hidden", "urgent");
      $("#recommend-kicker").textContent = "Prioridade 2 · avisos";
      $("#recommend-text").textContent = "Aplicar " + warns.length + " correção(ões) de aviso.";
      $("#btn-fix-priority").textContent = "Corrigir avisos";
      $("#btn-fix-priority").dataset.group = "WARNING";
    } else if (diagnostics.length) {
      title.textContent = "Ambiente em ordem";
      title.className = "good";
      $("#recommend").classList.add("hidden");
      $("#eyebrow").textContent = "Auditoria concluída";
    }

    $("#errors").innerHTML = errors.map(itemHTML).join("");
    $("#warns").innerHTML = warns.map(itemHTML).join("");
    $("#manual").innerHTML = manual.map(itemHTML).join("");
    toggleSection("#errors-section", errors.length, "#errors-count");
    toggleSection("#warns-section", warns.length, "#warns-count");
    toggleSection("#manual-section", manual.length, "#manual-count");

    if (diagnostics.length) {
      const total = Math.max(diagnostics.length, 1);
      const done = Math.min(total, errors.length + warns.length + ok.length + manual.length);
      $("#progress").style.width = Math.round((done / total) * 100) + "%";
    }
  }

  function toggleSection(sel, count, countSel) {
    const section = $(sel);
    section.classList.toggle("hidden", count === 0);
    if (count > 0) $(countSel).textContent = count + " itens";
  }

  function handleEvent(ev) {
    switch (ev.type) {
      case "audit.start":
        diagnostics = [];
        appendLog("audit.start " + (ev.command || ""));
        renderDiagnostics();
        break;
      case "audit.diagnostic":
        if (ev.diagnostic) {
          diagnostics.push(ev.diagnostic);
          appendLog("[" + ev.diagnostic.status + "] " + ev.diagnostic.system + " · " + ev.diagnostic.target);
          renderDiagnostics();
        }
        break;
      case "run.step":
        appendLog("step " + (ev.step || "") + " " + (ev.current || 0) + "/" + (ev.total || 0));
        break;
      case "run.outcome":
        appendLog("outcome " + (ev.outcome || "") + " " + (ev.step || ""));
        break;
      case "run.backup":
        appendLog("backup " + (ev.backup_path || ""));
        break;
      case "session.done":
        appendLog("done " + (ev.message || ""));
        break;
      default:
        appendLog(ev.type || "event");
    }
  }

  async function loadState() {
    try {
      const res = await fetch("/api/state", { credentials: "same-origin" });
      if (!res.ok) return;
      const body = await res.json();
      const events = body.events || [];
      events.filter((e) => e.type === "audit.diagnostic" && e.diagnostic).forEach((e) => diagnostics.push(e.diagnostic));
      renderDiagnostics();
    } catch (err) {
      appendLog("falha ao carregar estado: " + err.message);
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
      $("#eyebrow").textContent = "Reconexão com o envctl…";
    };
    source.onopen = () => {
      if (diagnostics.length === 0) $("#eyebrow").textContent = "Conectado ao envctl";
    };
  }

  function showView(view) {
    ["doctor", "parts", "run"].forEach((name) => {
      $("#tab-" + name).classList.toggle("active", name === view);
      $("#view-" + name).classList.toggle("hidden", name !== view);
    });
  }

  $("#tab-doctor").addEventListener("click", () => showView("doctor"));
  $("#tab-parts").addEventListener("click", () => showView("parts"));
  $("#tab-run").addEventListener("click", () => showView("run"));

  $("#btn-theme").addEventListener("click", () => {
    const light = document.body.classList.toggle("light");
    $("#btn-theme").textContent = light ? "tema escuro" : "tema claro";
  });

  $("#btn-log").addEventListener("click", () => {
    const open = $("#log").classList.toggle("open");
    $("#btn-log").textContent = open ? "Ocultar log" : "Abrir log";
  });

  loadState();
  connectEvents();
})();
