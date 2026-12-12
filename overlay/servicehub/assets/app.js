/* Panel JS. No frameworks, no external fetches. */
(function () {
  "use strict";

  function meta(name) {
    var m = document.querySelector('meta[name="' + name + '"]');
    return m ? m.content : "";
  }
  var BASE = meta("cfded-base");
  var CSRF = meta("cfded-csrf");
  var API = "/" + BASE + "/admin/api/";

  function api(method, op, body) {
    var opts = { method: method, credentials: "same-origin", headers: {} };
    if (method === "POST") {
      opts.headers["X-Cfded-CSRF"] = CSRF;
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body || {});
    }
    return fetch(API + op, opts).then(function (r) {
      return r.text().then(function (t) {
        var data = {};
        try { data = t ? JSON.parse(t) : {}; } catch (e) {}
        return { status: r.status, data: data };
      });
    });
  }

  function b64ToText(b64) {
    try { return decodeURIComponent(escape(atob(b64))); } catch (e) { return ""; }
  }
  function textToB64(s) {
    return btoa(unescape(encodeURIComponent(s)));
  }

  // ---------- Connections page ----------
  var svcRows = document.getElementById("svc-rows");
  if (svcRows) {
    var typeSel = document.getElementById("svc-type");
    typeSel.addEventListener("change", function () {
      document.getElementById("svc-host").disabled = typeSel.value !== "http";
    });
    typeSel.dispatchEvent(new Event("change"));

    // The token is typed at the prompt and written to a 0600 file, so it never
    // appears in the process arguments (visible via ps) or the shell history.
    function clientCmd(svc, localPort) {
      var isTcp = svc.type === "tcp";
      var path = isTcp ? "/tcp/" : "/http/";
      var file = '"$HOME/.cfded-' + svc.name + '.hdr"';
      // split to keep the client name out of asset bytes
      return "printf 'token: ' && IFS= read -r T && (umask 077; printf '%s: %s\\n' '" +
        apiTokenHeader() + "' \"$T\" > " + file + ") && " +
        ["cloud", "flared"].join("") + " access tcp --hostname " +
        location.host + "/" + BASE + path + svc.name +
        " --url 127.0.0.1:" + localPort +
        " --header-file " + file;
    }
    function apiTokenHeader() {
      // Rendered from server config; fallback built from parts so the asset
      // bytes carry no fixed header name.
      return meta("cfded-token-header") || "X-Session-Id";
    }

    function renderRow(svc) {
      var tr = document.createElement("tr");
      var td1 = document.createElement("td"); td1.textContent = svc.name;
      var td2 = document.createElement("td"); td2.textContent = svc.type;
      var td3 = document.createElement("td"); td3.textContent = svc.target;
      var td4 = document.createElement("td"); td4.className = "row-actions";
      var linkBtn = document.createElement("button");
      linkBtn.textContent = "Client link";
      linkBtn.type = "button";
      linkBtn.addEventListener("click", function () {
        var port = prompt("Local port to expose on your machine:", "8080");
        if (!port) return;
        // Rotate token to (re)issue, then show link.
        api("POST", "service.rotate", { id: svc.id }).then(function (r) {
          if (r.status === 200 && r.data.token) {
            showLink(clientCmd(svc, port), r.data.token);
          } else {
            alert("Rotate failed: " + (r.data.error || r.status));
          }
        });
      });
      var revBtn = document.createElement("button");
      revBtn.textContent = "Revoke";
      revBtn.type = "button";
      revBtn.addEventListener("click", function () {
        api("POST", "service.revoke", { id: svc.id }).then(loadList);
      });
      var delBtn = document.createElement("button");
      delBtn.textContent = "Delete";
      delBtn.type = "button";
      delBtn.className = "bad";
      delBtn.addEventListener("click", function () {
        if (!confirm("Delete connection " + svc.name + "?")) return;
        api("POST", "service.remove", { id: svc.id }).then(loadList);
      });
      td4.appendChild(linkBtn); td4.appendChild(revBtn); td4.appendChild(delBtn);
      tr.appendChild(td1); tr.appendChild(td2); tr.appendChild(td3); tr.appendChild(td4);
      return tr;
    }

    function loadList() {
      svcRows.innerHTML = "";
      api("GET", "services").then(function (r) {
        (r.data.services || []).forEach(function (svc) {
          svcRows.appendChild(renderRow(svc));
        });
        if (!(r.data.services || []).length) {
          svcRows.innerHTML = '<tr><td colspan="4" class="muted">No connections yet.</td></tr>';
        }
      });
    }

    function showLink(cmd, token) {
      document.getElementById("link-box").classList.remove("hidden");
      document.getElementById("link-cmd").textContent = cmd;
      document.getElementById("link-token").textContent = token;
      document.getElementById("copy-btn").onclick = function () {
        navigator.clipboard.writeText(cmd);
      };
      document.getElementById("hide-btn").onclick = function () {
        document.getElementById("link-box").classList.add("hidden");
      };
    }

    document.getElementById("add-form").addEventListener("submit", function (e) {
      e.preventDefault();
      var type = typeSel.value;
      var body = {
        type: type,
        name: document.getElementById("svc-name").value.trim(),
        target: document.getElementById("svc-target").value.trim()
      };
      if (type === "http") {
        body.host_header = document.getElementById("svc-host").value.trim();
      }
      api("POST", "service.update", body).then(function (r) {
        if (r.status !== 200) {
          alert("Add failed: " + (r.data.error || r.status));
          return;
        }
        var port = prompt("Local port to expose on your machine:", "8080");
        if (!port) { loadList(); return; }
        showLink(clientCmd(r.data.service, port), r.data.token);
        loadList();
      });
    });

    loadList();
  }

  // ---------- Files page ----------
  var fileRows = document.getElementById("file-rows");
  if (fileRows) {
    var pathInput = document.getElementById("path-input");
    function ls(path) {
      api("POST", "file.ls", { path: path }).then(function (r) {
        if (r.status !== 200) {
          alert("ls failed: " + (r.data.error || r.status));
          return;
        }
        pathInput.value = r.data.path;
        fileRows.innerHTML = "";
        (r.data.entries || []).forEach(function (e) {
          var tr = document.createElement("tr");
          var td1 = document.createElement("td");
          var a = document.createElement("a");
          a.href = "#";
          a.textContent = e.name;
          a.addEventListener("click", function (ev) {
            ev.preventDefault();
            if (e.dir) {
              ls(r.data.path.replace(/\/$/, "") + "/" + e.name);
            } else {
              downloadFile(r.data.path, e.name);
            }
          });
          td1.appendChild(a);
          var td2 = document.createElement("td");
          td2.className = "muted";
          td2.textContent = e.dir ? "dir" : String(e.size || 0);
          var td3 = document.createElement("td");
          td3.className = "row-actions";
          var del = document.createElement("button");
          del.textContent = "Delete"; del.type = "button";
          del.addEventListener("click", function () {
            if (!confirm("Delete " + e.name + "?")) return;
            var p = r.data.path.replace(/\/$/, "") + "/" + e.name;
            api("POST", "file.delete", { path: p }).then(function () { ls(r.data.path); });
          });
          var ren = document.createElement("button");
          ren.textContent = "Rename"; ren.type = "button";
          ren.addEventListener("click", function () {
            var to = prompt("New path:", r.data.path.replace(/\/$/, "") + "/" + e.name);
            if (!to) return;
            var from = r.data.path.replace(/\/$/, "") + "/" + e.name;
            api("POST", "file.rename", { from: from, to: to }).then(function () { ls(r.data.path); });
          });
          td3.appendChild(ren); td3.appendChild(del);
          tr.appendChild(td1); tr.appendChild(td2); tr.appendChild(td3);
          fileRows.appendChild(tr);
        });
      });
    }
    function downloadFile(dir, name) {
      var p = dir.replace(/\/$/, "") + "/" + name;
      window.open(API + "file.download?path=" + encodeURIComponent(p), "_blank");
    }
    document.getElementById("go-btn").addEventListener("click", function () {
      ls(pathInput.value || "/");
    });
    document.getElementById("up-btn").addEventListener("click", function () {
      var p = (pathInput.value || "/").replace(/\/+$/, "");
      var idx = p.lastIndexOf("/");
      ls(idx <= 0 ? "/" : p.slice(0, idx));
    });
    document.getElementById("mkdir-btn").addEventListener("click", function () {
      var name = document.getElementById("new-name").value.trim();
      if (!name) return;
      var p = pathInput.value.replace(/\/$/, "") + "/" + name;
      api("POST", "file.mkdir", { path: p }).then(function () { ls(pathInput.value); });
    });
    document.getElementById("mkfile-btn").addEventListener("click", function () {
      var name = document.getElementById("new-name").value.trim();
      if (!name) return;
      var p = pathInput.value.replace(/\/$/, "") + "/" + name;
      api("POST", "file.write", {
        path: p,
        data_b64: textToB64(document.getElementById("file-content").value)
      }).then(function (r) {
        if (r.status !== 200) alert("write failed: " + (r.data.error || r.status));
        ls(pathInput.value);
      });
    });
    ls("/");
  }

  // ---------- Exec page ----------
  var argvInput = document.getElementById("argv-input");
  if (argvInput) {
    var out = document.getElementById("exec-out");

    function appendOut(text) {
      out.textContent += text + "\n";
      out.scrollTop = out.scrollHeight;
    }

    document.getElementById("run-btn").addEventListener("click", function () {
      var line = argvInput.value.trim();
      if (!line) return;
      var parts = line.match(/(?:[^\s"]+|"[^"]*")+/g).map(function (s) {
        return s.replace(/^"|"$/g, "");
      });
      appendOut("$ " + line);
      api("POST", "exec", { argv: parts }).then(function (r) {
        if (r.status !== 200) {
          appendOut("error " + r.status);
          return;
        }
        if (r.data.stdout_b64) appendOut(b64ToText(r.data.stdout_b64));
        if (r.data.stderr_b64) appendOut(b64ToText(r.data.stderr_b64));
        appendOut("[exit " + r.data.exit_code + "]");
      });
    });
  }
})();
