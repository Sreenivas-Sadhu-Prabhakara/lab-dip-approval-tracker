/* Lab-Dip Approval Tracker — the local interface.
 *
 * Every rule lives in the Go package behind /api: the colour-difference
 * formulas, the round numbering, the approve/reject transitions, the board.
 * This file reads the answers and draws them.
 *
 * Everything is built with createElement and textContent: a buyer comment is
 * whatever was typed, and it goes into the page as text, never as markup. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function td(row, text, className) { var c = el("td", className, text); row.appendChild(c); return c; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function option(select, value, label) {
    var o = el("option", null, label);
    o.value = value;
    select.appendChild(o);
    return o;
  }

  function num(v, places) { return Number(v).toFixed(places === undefined ? 2 : places); }
  function signed(v) { return (v > 0 ? "+" : "") + num(v); }

  /* ---------- state ---------- */

  var state = null;

  function standardById(id) {
    for (var i = 0; i < state.standards.length; i++) if (state.standards[i].id === id) return state.standards[i];
    return null;
  }
  function recipeById(id) {
    for (var i = 0; i < state.recipes.length; i++) if (state.recipes[i].id === id) return state.recipes[i];
    return null;
  }
  function stdLabel(s) { return s ? s.id + " · " + s.buyer + " · " + s.reference : ""; }

  function load() {
    var asOf = byId("asof").value;
    return api("GET", "api/state" + (asOf ? "?asOf=" + encodeURIComponent(asOf) : "")).then(function (s) {
      state = s;
      if (!byId("asof").value) byId("asof").value = s.asOf;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      byId("company").value = s.settings.company || "";
      byId("resp-days").textContent = s.settings.responseDays;
      byId("board-csv").href = "api/board.csv?asOf=" + encodeURIComponent(s.asOf);
      drawAll();
    }).catch(fail);
  }

  function drawAll() {
    drawBoard();
    drawStandards();
    drawRecipes();
    drawDips();
    drawApproved();
    drawSettings();
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });
  byId("asof").addEventListener("change", load);

  /* ---------- board ---------- */

  var stageTone = { "approved": "green", "awaiting buyer": "amber", "correction due": "red", "in lab": "", "not started": "" };

  function drawBoard() {
    var c = state.counts;
    var host = byId("counts");
    clear(host);
    [["Standards", c.total, ""], ["Late", c.late, c.late ? "red" : ""], ["Correction due", c.correction, c.correction ? "red" : ""],
     ["With buyer", c.awaiting, c.awaiting ? "amber" : ""], ["To chase", c.chase, c.chase ? "amber" : ""],
     ["Approved", c.approved, "green"],
     ["Avg rounds", c.approved ? num(c.avgRoundsX100 / 100, 1) : "–", ""],
     ["Avg days to approve", c.avgDaysX100 ? num(c.avgDaysX100 / 100, 1) : "–", ""]].forEach(function (k) {
      var box = el("div", "c " + k[2]);
      box.appendChild(el("div", "n", k[1]));
      box.appendChild(el("div", "l", k[0]));
      host.appendChild(box);
    });

    var body = byId("board-table").querySelector("tbody");
    clear(body);
    byId("board-empty").hidden = state.board.length > 0;
    state.board.forEach(function (row) {
      var s = row.standard;
      var tr = el("tr", row.late ? "late" : "");
      var st = td(tr, "");
      st.appendChild(el("span", "chip " + (row.late ? "red" : stageTone[row.stage] || ""), row.late ? row.stage + " · late" : row.stage));
      var who = td(tr, s.buyer + " · " + s.reference);
      who.appendChild(el("span", "sub2", [s.id, s.colourName, s.article].filter(Boolean).join(" · ")));
      var due = td(tr, s.requiredBy || "—");
      if (row.hasDeadline) due.appendChild(el("span", "sub2", row.daysLeft < 0 ? (-row.daysLeft) + " days late" : row.daysLeft + " days left"));
      td(tr, row.rounds + " / " + row.dips + " dips", "num");
      var wait = td(tr, row.pending.length ? row.daysWaiting + " days" : "—");
      if (row.pending.length) wait.appendChild(el("span", "sub2", row.pending.join(", ") + (row.chase ? " · chase" : "")));
      td(tr, row.lastComment || "—");
      var ap = td(tr, row.approvedCode ? row.approvedCode + " (" + row.approvedDip + ")" : "—");
      if (row.approvedOn) ap.appendChild(el("span", "sub2", "approved " + row.approvedOn + (row.hasDaysToApproval ? " · " + row.daysToApproval + " days" : "")));
      if (s.requireChemDecl && row.chemGaps) ap.appendChild(el("span", "sub2", row.chemGaps + " line(s) without a compliance reference"));
      body.appendChild(tr);
    });
  }

  /* ---------- standards ---------- */

  var illuminantDefaults = ["D65/10", "TL84/10", "A/10"];

  function readingRows(host, prefix, readings) {
    clear(host);
    for (var i = 0; i < 3; i++) {
      var r = readings && readings[i];
      var line = el("div", "row4");
      [["ill", "Illuminant", r ? r.illuminant : (readings ? "" : illuminantDefaults[i]), "text"],
       ["l", "L*", r ? r.l : "", "number"], ["a", "a*", r ? r.a : "", "number"], ["b", "b*", r ? r.b : "", "number"]].forEach(function (f) {
        var input = el("input");
        input.type = f[3];
        if (f[3] === "number") input.step = "0.01";
        input.placeholder = f[1];
        input.setAttribute("aria-label", f[1] + " row " + (i + 1));
        input.value = f[2];
        input.setAttribute("data-k", f[0]);
        line.appendChild(input);
      });
      host.appendChild(line);
    }
  }

  function collectReadings(host) {
    var out = [];
    var rows = host.querySelectorAll(".row4");
    for (var i = 0; i < rows.length; i++) {
      var get = function (k) { return rows[i].querySelector("[data-k=" + k + "]").value.trim(); };
      if (get("l") === "" && get("a") === "" && get("b") === "") continue;
      out.push({ illuminant: get("ill"), l: Number(get("l")), a: Number(get("a")), b: Number(get("b")) });
    }
    return out;
  }

  function fillFormulaSelect(select, value) {
    clear(select);
    state.formulas.forEach(function (f) { option(select, f.code, f.label); });
    select.value = value;
  }

  function resetStandardForm() {
    byId("s-id").value = "";
    ["s-buyer", "s-ref", "s-name", "s-article", "s-received", "s-required", "s-notes"].forEach(function (id) { byId(id).value = ""; });
    byId("s-chem").checked = false;
    fillFormulaSelect(byId("s-formula"), state.settings.defaultFormula);
    byId("s-tol").value = state.settings.defaultTolerance;
    readingRows(byId("s-targets"), "s", null);
  }

  function editStandard(s) {
    byId("s-id").value = s.id;
    byId("s-buyer").value = s.buyer;
    byId("s-ref").value = s.reference;
    byId("s-name").value = s.colourName;
    byId("s-article").value = s.article;
    byId("s-received").value = s.receivedOn;
    byId("s-required").value = s.requiredBy;
    byId("s-notes").value = s.notes;
    byId("s-chem").checked = s.requireChemDecl;
    fillFormulaSelect(byId("s-formula"), s.formula);
    byId("s-tol").value = s.tolerance;
    readingRows(byId("s-targets"), "s", s.targets);
    byId("s-buyer").focus();
  }

  function drawStandards() {
    if (!byId("s-id").value) resetStandardForm();
    var body = byId("std-table").querySelector("tbody");
    clear(body);
    state.standards.forEach(function (s) {
      var tr = el("tr");
      td(tr, s.id, "mono");
      var who = td(tr, s.buyer + " · " + s.reference);
      if (s.colourName) who.appendChild(el("span", "sub2", s.colourName));
      td(tr, s.article || "—");
      var f = td(tr, labelOf(s.formula));
      f.appendChild(el("span", "sub2", "≤ " + num(s.tolerance)));
      td(tr, s.targets.map(function (t) { return t.illuminant + " " + num(t.l) + "/" + num(t.a) + "/" + num(t.b); }).join("; ") || "—", "mono");
      var acts = td(tr, "", "acts");
      var e = el("button", "mini", "Edit"); e.type = "button";
      e.addEventListener("click", function () { editStandard(s); });
      var d = el("button", "mini danger", "Delete"); d.type = "button";
      d.addEventListener("click", function () {
        if (!window.confirm("Delete " + s.id + " and its recipes?")) return;
        api("DELETE", "api/standard?id=" + encodeURIComponent(s.id)).then(function () { flash("Deleted " + s.id, "ok"); load(); }).catch(fail);
      });
      acts.appendChild(e); acts.appendChild(d);
      body.appendChild(tr);
    });
  }

  function labelOf(code) {
    for (var i = 0; i < state.formulas.length; i++) if (state.formulas[i].code === code) return state.formulas[i].label;
    return code;
  }

  byId("std-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = {
      id: byId("s-id").value, buyer: byId("s-buyer").value, reference: byId("s-ref").value,
      colourName: byId("s-name").value, article: byId("s-article").value,
      receivedOn: byId("s-received").value, requiredBy: byId("s-required").value,
      formula: byId("s-formula").value, tolerance: Number(byId("s-tol").value) || 0,
      targets: collectReadings(byId("s-targets")), requireChemDecl: byId("s-chem").checked, notes: byId("s-notes").value
    };
    api("PUT", "api/standard", body).then(function (saved) {
      flash("Saved " + saved.id + " · " + saved.reference, "ok");
      byId("s-id").value = "";
      load();
    }).catch(fail);
  });
  byId("std-reset").addEventListener("click", function (e) { e.preventDefault(); resetStandardForm(); });

  /* ---------- recipes ---------- */

  function fillStandardSelect(select, keep) {
    var current = keep !== undefined ? keep : select.value;
    clear(select);
    option(select, "", "— choose —");
    state.standards.forEach(function (s) { option(select, s.id, stdLabel(s)); });
    select.value = current || "";
  }

  function fillParentSelect(stdId, keepParent, selfId) {
    var select = byId("r-parent");
    clear(select);
    option(select, "", "— first trial —");
    state.recipes.forEach(function (r) {
      if (r.standardId === stdId && r.id !== selfId) option(select, r.id, r.code + " (" + r.id + ")");
    });
    select.value = keepParent || "";
  }

  function lineRow(c) {
    var line = el("div", "compline");
    var dye = el("input"); dye.type = "text"; dye.placeholder = "Dye or chemical"; dye.value = c ? c.dye : ""; dye.setAttribute("data-k", "dye");
    dye.setAttribute("aria-label", "Product");
    var amt = el("input"); amt.type = "text"; amt.inputMode = "decimal"; amt.placeholder = "0.0000"; amt.value = c ? c.amount : ""; amt.setAttribute("data-k", "amount");
    amt.setAttribute("aria-label", "Amount");
    var unit = el("select"); option(unit, "%owf", "% owf"); option(unit, "g/L", "g/L"); unit.value = c ? c.unit : "%owf"; unit.setAttribute("data-k", "unit");
    unit.setAttribute("aria-label", "Unit");
    var ref = el("input"); ref.type = "text"; ref.placeholder = "Compliance ref (optional)"; ref.value = c ? c.complianceRef : ""; ref.setAttribute("data-k", "ref");
    ref.setAttribute("aria-label", "Compliance reference");
    [dye, amt, unit, ref].forEach(function (n) { line.appendChild(n); });
    byId("r-lines").appendChild(line);
  }

  function resetRecipeForm(stdId) {
    byId("r-id").value = "";
    ["r-code", "r-class", "r-lr", "r-made", "r-process", "r-notes"].forEach(function (id) { byId(id).value = ""; });
    fillStandardSelect(byId("r-std"), stdId || "");
    fillParentSelect(stdId || "", "", "");
    clear(byId("r-lines"));
    for (var i = 0; i < 4; i++) lineRow(null);
  }

  function loadRecipeIntoForm(r, asCorrection) {
    byId("r-id").value = asCorrection ? "" : r.id;
    fillStandardSelect(byId("r-std"), r.standardId);
    fillParentSelect(r.standardId, asCorrection ? r.id : r.parentId, asCorrection ? "" : r.id);
    byId("r-code").value = asCorrection ? "" : r.code;
    byId("r-class").value = r.dyeClass;
    byId("r-lr").value = r.liquorRatio;
    byId("r-made").value = asCorrection ? "" : r.madeOn;
    byId("r-process").value = r.process;
    byId("r-notes").value = asCorrection ? "" : r.notes;
    clear(byId("r-lines"));
    r.components.forEach(lineRow);
    lineRow(null);
    show("recipes");
    byId("r-code").focus();
  }

  function drawRecipes() {
    if (!byId("r-id").value) {
      var keepStd = byId("r-std").value;
      fillStandardSelect(byId("r-std"), keepStd);
      if (!byId("r-lines").firstChild) resetRecipeForm(keepStd);
      else fillParentSelect(keepStd, byId("r-parent").value, "");
    }
    var body = byId("rcp-table").querySelector("tbody");
    clear(body);
    state.recipes.forEach(function (r) {
      var s = standardById(r.standardId);
      var tr = el("tr");
      var name = td(tr, r.code);
      name.appendChild(el("span", "sub2", r.id + (r.locked ? " · sent, locked" : "") + (r.parentCode ? " · corrects " + r.parentCode : "")));
      var sc = td(tr, s ? s.buyer + " · " + s.reference : r.standardId);
      sc.appendChild(el("span", "sub2", [r.dyeClass, r.liquorRatio, r.madeOn].filter(Boolean).join(" · ")));
      var lines = td(tr, "");
      r.components.forEach(function (c) { lines.appendChild(el("span", "sub2", c.dye + " " + c.amount + " " + c.unit)); });
      if (s && s.requireChemDecl && r.gaps.length) lines.appendChild(el("span", "warnline", "No compliance ref: " + r.gaps.join(", ")));
      td(tr, r.totalDye, "num");
      var ch = td(tr, r.parentCode ? "" : "—");
      if (r.parentCode) {
        if (!r.changes.length) ch.textContent = "no line changed";
        var ul = el("ul", "changes");
        r.changes.forEach(function (c) {
          var text = c.kind === "added" ? "+ " + c.dye + " " + c.to + " " + c.unit
            : c.kind === "removed" ? "− " + c.dye + " (was " + c.from + " " + c.unit + ")"
            : c.dye + " " + c.from + " → " + c.to + " " + c.unit;
          ul.appendChild(el("li", null, text));
        });
        ch.appendChild(ul);
      }
      var acts = td(tr, "", "acts");
      var corr = el("button", "mini", "Correct"); corr.type = "button";
      corr.addEventListener("click", function () { loadRecipeIntoForm(r, true); flash("New correction of " + r.code + " — give it a code and change the lines.", "ok"); });
      acts.appendChild(corr);
      if (!r.locked) {
        var ed = el("button", "mini", "Edit"); ed.type = "button";
        ed.addEventListener("click", function () { loadRecipeIntoForm(r, false); });
        var del = el("button", "mini danger", "Delete"); del.type = "button";
        del.addEventListener("click", function () {
          if (!window.confirm("Delete recipe " + r.code + "?")) return;
          api("DELETE", "api/recipe?id=" + encodeURIComponent(r.id)).then(function () { flash("Deleted " + r.code, "ok"); load(); }).catch(fail);
        });
        acts.appendChild(ed); acts.appendChild(del);
      }
      body.appendChild(tr);
    });
  }

  byId("r-std").addEventListener("change", function () { fillParentSelect(byId("r-std").value, "", byId("r-id").value); });
  byId("r-addline").addEventListener("click", function () { lineRow(null); });
  byId("rcp-reset").addEventListener("click", function (e) { e.preventDefault(); resetRecipeForm(""); });
  byId("rcp-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var comps = [];
    var rows = byId("r-lines").querySelectorAll(".compline");
    for (var i = 0; i < rows.length; i++) {
      var dye = rows[i].querySelector("[data-k=dye]").value.trim();
      var amount = rows[i].querySelector("[data-k=amount]").value.trim();
      if (!dye && !amount) continue;
      comps.push({ dye: dye, amount: amount || "0", unit: rows[i].querySelector("[data-k=unit]").value,
        complianceRef: rows[i].querySelector("[data-k=ref]").value });
    }
    var body = {
      id: byId("r-id").value, standardId: byId("r-std").value, parentId: byId("r-parent").value, code: byId("r-code").value,
      dyeClass: byId("r-class").value, liquorRatio: byId("r-lr").value, process: byId("r-process").value,
      madeOn: byId("r-made").value, components: comps, notes: byId("r-notes").value
    };
    api("PUT", "api/recipe", body).then(function (saved) {
      flash("Saved recipe " + saved.code + " (" + saved.id + ")", "ok");
      resetRecipeForm(saved.standardId);
      load();
    }).catch(fail);
  });

  /* ---------- lab dips ---------- */

  function fillDipRecipes() {
    var select = byId("d-rcp");
    var keep = select.value;
    clear(select);
    option(select, "", "— choose —");
    state.recipes.forEach(function (r) { if (r.standardId === byId("d-std").value) option(select, r.id, r.code + " (" + r.id + ")"); });
    select.value = keep;
  }
  byId("d-std").addEventListener("change", fillDipRecipes);

  byId("dip-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = { standardId: byId("d-std").value, recipeId: byId("d-rcp").value, round: Number(byId("d-round").value) || 0,
      option: byId("d-option").value, sentOn: byId("d-sent").value, courier: byId("d-courier").value };
    api("POST", "api/submission", body).then(function (saved) {
      flash("Logged " + saved.id + " · round " + saved.round + " option " + saved.option + " · " + saved.status, "ok");
      ["d-round", "d-option", "d-sent", "d-courier"].forEach(function (id) { byId(id).value = ""; });
      load();
    }).catch(fail);
  });
  byId("d-filter").addEventListener("change", function () { drawDips(); });

  var statusTone = { approved: "green", rejected: "red", sent: "amber", draft: "", cancelled: "" };
  var actionsFor = {
    draft: [["send", "Mark sent"], ["cancel", "Cancel"]],
    sent: [["approve", "Approved"], ["reject", "Rejected"], ["cancel", "Withdraw"]],
    approved: [["reopen", "Reopen"]],
    rejected: [["reopen", "Reopen"]],
    cancelled: []
  };
  var notePlaceholder = {
    draft: "Courier and docket (for Mark sent)",
    sent: "Buyer comments — required to reject",
    approved: "Why reopen? (required)",
    rejected: "Why reopen? (required)"
  };

  function drawEvaluation(host, ev) {
    if (ev.verdict === "no data") {
      host.appendChild(el("p", "meta", "No readings compared yet — add sample readings under the same illuminant names as the standard's targets."));
      return;
    }
    var p = el("p", "meta");
    p.appendChild(document.createTextNode("Instrumental: "));
    p.appendChild(el("span", "verdict " + ev.verdict, ev.verdict === "pass" ? "within tolerance" : "outside tolerance"));
    p.appendChild(document.createTextNode(" · " + ev.label + " ≤ " + num(ev.tolerance)));
    host.appendChild(p);
    var table = el("table", "breakdown");
    var head = el("tr");
    ["Illuminant", "ΔE", "ΔL*", "Δa*", "Δb*", "ΔC*", "ΔH*", "Reads as"].forEach(function (h) { head.appendChild(el("th", h === "Illuminant" || h === "Reads as" ? null : "num", h)); });
    table.appendChild(head);
    ev.results.forEach(function (r) {
      var tr = el("tr");
      td(tr, r.illuminant);
      td(tr, num(r.deltaE), "num " + (r.pass ? "" : "neg"));
      [r.components.dL, r.components.da, r.components.db, r.components.dC, r.components.dH].forEach(function (v) { td(tr, signed(v), "num"); });
      td(tr, r.words.length ? r.words.join(", ") : "on shade");
      table.appendChild(tr);
    });
    var wrap = el("div", "tablewrap");
    wrap.appendChild(table);
    host.appendChild(wrap);
    if (ev.metamerism) host.appendChild(el("p", "warnline", "Passes under the primary illuminant but not under another — possible metamerism. Check in the light booth before sending."));
    if (ev.unmatched.length) host.appendChild(el("p", "meta", "No target to compare for: " + ev.unmatched.join(", ")));
  }

  function drawDips() {
    fillStandardSelect(byId("d-std"));
    fillDipRecipes();
    var host = byId("dip-list");
    clear(host);
    var filter = byId("d-filter").value;
    var list = state.submissions.filter(function (d) {
      if (filter === "open") return d.status === "draft" || d.status === "sent";
      if (filter === "decided") return d.status === "approved" || d.status === "rejected";
      return true;
    }).slice().reverse();
    if (!list.length) host.appendChild(el("p", "empty", "No lab dips to show."));
    list.forEach(function (d) {
      var s = standardById(d.standardId);
      var card = el("div", "card2 " + d.status);
      var head = el("div", "head");
      head.appendChild(el("span", "chip " + (statusTone[d.status] || ""), d.status));
      head.appendChild(el("span", "name", d.id + " · round " + d.round + " option " + d.option));
      head.appendChild(el("span", "mono", "recipe " + d.recipeCode));
      card.appendChild(head);
      card.appendChild(el("p", "meta", stdLabel(s) + (s && s.colourName ? " · " + s.colourName : "")));
      var dates = [];
      if (d.sentOn) dates.push("sent " + d.sentOn + (d.courier ? " by " + d.courier : ""));
      if (d.decidedOn) dates.push(d.status + " " + d.decidedOn);
      if (d.status === "sent" && d.sentOn) dates.push(Math.max(0, daysBetween(d.sentOn, state.asOf)) + " days with the buyer");
      if (dates.length) card.appendChild(el("p", "meta", dates.join(" · ")));
      if (d.comments) card.appendChild(el("p", "comment", "Buyer: " + d.comments));
      drawEvaluation(card, d.evaluation);

      var acts = actionsFor[d.status] || [];
      if (acts.length) {
        var line = el("div", "actline");
        var date = el("input"); date.type = "date"; date.value = state.asOf; date.setAttribute("aria-label", "Date for " + d.id);
        var note = el("input"); note.type = "text"; note.placeholder = notePlaceholder[d.status] || "Note"; note.setAttribute("aria-label", "Note for " + d.id);
        line.appendChild(date); line.appendChild(note);
        card.appendChild(line);
        var row = el("div", "btnrow");
        acts.forEach(function (a) {
          var b = el("button", "mini" + (a[0] === "reject" || a[0] === "cancel" ? " danger" : ""), a[1]); b.type = "button";
          b.addEventListener("click", function () {
            api("POST", "api/submission/action", { id: d.id, action: a[0], on: date.value, note: note.value }).then(function (saved) {
              flash(saved.id + " is now " + saved.status, "ok");
              load();
            }).catch(fail);
          });
          row.appendChild(b);
        });
        card.appendChild(row);
      }

      var det = el("details");
      det.appendChild(el("summary", null, "Sample readings and history"));
      var rhost = el("div");
      readingRows(rhost, d.id, d.readings.length ? d.readings : (s ? s.targets.map(function (t) { return { illuminant: t.illuminant, l: "", a: "", b: "" }; }) : null));
      det.appendChild(rhost);
      var save = el("button", "mini", "Save readings"); save.type = "button";
      save.addEventListener("click", function () {
        api("PUT", "api/submission/readings", { id: d.id, readings: collectReadings(rhost) }).then(function () {
          flash("Readings saved for " + d.id, "ok"); load();
        }).catch(fail);
      });
      det.appendChild(save);
      if (d.history.length) {
        var ul = el("ul", "hist");
        d.history.forEach(function (h) { ul.appendChild(el("li", null, h.on + " · " + h.action + (h.note ? " — " + h.note : ""))); });
        det.appendChild(ul);
      }
      card.appendChild(det);
      host.appendChild(card);
    });
  }

  function daysBetween(a, b) {
    return Math.round((Date.parse(b + "T00:00:00Z") - Date.parse(a + "T00:00:00Z")) / 86400000);
  }

  /* ---------- approved ---------- */

  function drawApproved() {
    var host = byId("approved-list");
    clear(host);
    if (!state.approved.length) { host.appendChild(el("p", "empty", "No approved shades yet.")); return; }
    state.approved.forEach(function (a) {
      var card = el("div", "card2 approved");
      var head = el("div", "head");
      head.appendChild(el("span", "chip green", "approved " + a.approvedOn));
      head.appendChild(el("span", "name", a.buyer + " · " + a.reference + (a.colourName ? " · " + a.colourName : "")));
      card.appendChild(head);
      card.appendChild(el("p", "meta", [a.article, "recipe " + a.recipeCode + " (" + a.recipeId + ")", a.dipId + " round " + a.round + " option " + a.option,
        a.dyeClass, a.liquorRatio && "L:R " + a.liquorRatio, a.process].filter(Boolean).join(" · ")));
      var table = el("table", "breakdown");
      var head2 = el("tr");
      ["Product", "Amount", "Unit", "Compliance ref"].forEach(function (h) { head2.appendChild(el("th", h === "Amount" ? "num" : null, h)); });
      table.appendChild(head2);
      a.components.forEach(function (c) {
        var tr = el("tr");
        td(tr, c.dye); td(tr, c.amount, "num"); td(tr, c.unit); td(tr, c.complianceRef || "—");
        table.appendChild(tr);
      });
      var tot = el("tr", "total");
      td(tot, "Total dye"); td(tot, a.totalDye, "num"); td(tot, "%owf"); td(tot, "");
      table.appendChild(tot);
      card.appendChild(table);
      if (a.comments) card.appendChild(el("p", "comment", "Buyer: " + a.comments));
      if (a.evaluation.results.length) {
        card.appendChild(el("p", "meta", a.evaluation.results.map(function (r) { return r.illuminant + " " + a.evaluation.label + " " + num(r.deltaE); }).join(" · ")));
      }
      host.appendChild(card);
    });
  }
  byId("approved-print").addEventListener("click", function () { window.print(); });

  /* ---------- delta e ---------- */

  byId("x-run").addEventListener("click", function () {
    function lab(n) { return { l: Number(byId("x-l" + n).value), a: Number(byId("x-a" + n).value), b: Number(byId("x-b" + n).value) }; }
    api("POST", "api/delta-e", { standard: lab(1), sample: lab(2) }).then(function (out) {
      var host = byId("x-out");
      clear(host);
      var table = el("table", "breakdown");
      out.values.forEach(function (v) {
        var tr = el("tr"); td(tr, v.label); td(tr, num(v.deltaE, 3), "num"); table.appendChild(tr);
      });
      var c = out.components;
      [["ΔL*", c.dL], ["Δa*", c.da], ["Δb*", c.db], ["ΔC*ab", c.dC], ["ΔH*ab", c.dH]].forEach(function (k) {
        var tr = el("tr", "sub"); td(tr, k[0]); td(tr, signed(k[1]), "num"); table.appendChild(tr);
      });
      host.appendChild(table);
      host.appendChild(el("p", "meta", out.words.length ? "The sample reads " + out.words.join(", ") + " than the standard." : "The sample is on shade in every direction."));
      flash("");
    }).catch(fail);
  });

  /* ---------- settings ---------- */

  function drawSettings() {
    byId("g-company").value = state.settings.company || "";
    fillFormulaSelect(byId("g-formula"), state.settings.defaultFormula);
    byId("g-tol").value = state.settings.defaultTolerance;
    byId("g-resp").value = state.settings.responseDays;
  }
  byId("g-save").addEventListener("click", function () {
    api("PUT", "api/settings", { company: byId("g-company").value, defaultFormula: byId("g-formula").value,
      defaultTolerance: Number(byId("g-tol").value) || 0, responseDays: Number(byId("g-resp").value) || 0 })
      .then(function () { flash("Settings saved", "ok"); load(); }).catch(fail);
  });

  load();
})();
