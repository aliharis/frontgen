(function () {
  var status = document.getElementById("status");
  var tree = document.getElementById("tree");
  var form = document.getElementById("meta");
  var frame = document.getElementById("frame");
  var current = null;
  var hash = "";
  var dirty = false;
  var editor = window.FrontgenEditor.create(document.getElementById("editor"), "", function () {
    dirty = true;
  });

  function say(text) { status.textContent = text; }

  function headers(json) {
    var h = { "X-Frontgen": "1" };
    if (json) h["Content-Type"] = "application/json";
    return h;
  }

  function metaFromForm() {
    var data = new FormData(form);
    var weight = String(data.get("weight") || "").trim();
    var tags = String(data.get("tags") || "").split(",").map(function (t) { return t.trim(); }).filter(Boolean);
    return {
      title: String(data.get("title") || ""),
      description: String(data.get("description") || ""),
      date: String(data.get("date") || ""),
      draft: form.elements.draft.checked,
      tags: tags,
      slug: String(data.get("slug") || ""),
      layout: String(data.get("layout") || ""),
      cover: String(data.get("cover") || ""),
      weight: weight === "" ? null : Number(weight)
    };
  }

  function fillForm(meta) {
    form.elements.title.value = meta.title || "";
    form.elements.description.value = meta.description || "";
    form.elements.date.value = meta.date || "";
    form.elements.draft.checked = !!meta.draft;
    form.elements.tags.value = (meta.tags || []).join(", ");
    form.elements.slug.value = meta.slug || "";
    form.elements.layout.value = meta.layout || "";
    form.elements.cover.value = meta.cover || "";
    form.elements.weight.value = meta.weight == null ? "" : meta.weight;
  }

  function loadTree(select) {
    return fetch("/api/tree").then(function (res) { return res.json(); }).then(function (body) {
      tree.replaceChildren();
      (body.files || []).forEach(function (file) {
        var li = document.createElement("li");
        var btn = document.createElement("button");
        btn.type = "button";
        btn.textContent = file.title || file.path;
        btn.title = file.path;
        if (file.draft) btn.className = "draft";
        if (file.path === (select || (current && current.path))) btn.setAttribute("aria-current", "true");
        btn.addEventListener("click", function () { openFile(file.path); });
        li.appendChild(btn);
        tree.appendChild(li);
      });
    });
  }

  function openFile(path) {
    if (dirty && !confirm("Discard unsaved changes?")) return;
    fetch("/api/file?path=" + encodeURIComponent(path)).then(function (res) {
      if (!res.ok) throw new Error("Could not open " + path);
      return res.json();
    }).then(function (file) {
      current = file;
      hash = file.hash;
      dirty = false;
      editor.set(file.raw);
      dirty = false;
      fillForm(file.meta || {});
      say(file.path);
      frame.src = "/preview?path=" + encodeURIComponent(file.path);
      return loadTree(file.path);
    }).catch(function (err) { say(err.message); });
  }

  document.getElementById("apply").addEventListener("click", function () {
    if (!current) return;
    fetch("/api/rewrite", {
      method: "POST",
      headers: headers(true),
      body: JSON.stringify({ raw: editor.get(), meta: metaFromForm() })
    }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t); });
      return res.json();
    }).then(function (body) {
      editor.set(body.raw);
      dirty = true;
      say("Metadata applied in the editor. Save to write it.");
    }).catch(function (err) { say(err.message); });
  });

  document.getElementById("save").addEventListener("click", function () {
    if (!current) return;
    fetch("/api/file", {
      method: "PUT",
      headers: headers(true),
      body: JSON.stringify({ path: current.path, hash: hash, raw: editor.get() })
    }).then(function (res) {
      if (res.status === 409) {
        say("This file changed on disk. Reload it before saving.");
        return null;
      }
      if (!res.ok) return res.text().then(function (t) { throw new Error(t); });
      return res.json();
    }).then(function (body) {
      if (!body) return;
      hash = body.hash;
      dirty = false;
      say("Saved " + body.path);
      return loadTree(current.path);
    }).catch(function (err) { say(err.message); });
  });

  document.getElementById("preview").addEventListener("click", function () {
    if (!current) return;
    if (!dirty) {
      frame.src = "/preview?path=" + encodeURIComponent(current.path);
      return;
    }
    fetch("/api/preview", {
      method: "POST",
      headers: headers(true),
      body: JSON.stringify({ path: current.path, raw: editor.get() })
    }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t); });
      return res.text();
    }).then(function (html) {
      frame.srcdoc = html;
      say("Previewing unsaved text");
    }).catch(function (err) { say(err.message); });
  });

  document.querySelectorAll("[data-before]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      editor.wrap(btn.getAttribute("data-before"), btn.getAttribute("data-after"));
      dirty = true;
    });
  });

  document.getElementById("new").addEventListener("click", function () {
    var path = prompt("New page, relative to content/", "journal/new-note.md");
    if (!path) return;
    if (path.indexOf("content/") !== 0) path = "content/" + path.replace(/^\//, "");
    var title = path.split("/").pop().replace(/\.md$/, "");
    fetch("/api/file", {
      method: "POST",
      headers: headers(true),
      body: JSON.stringify({ path: path, title: title })
    }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t); });
      return res.json();
    }).then(function (body) {
      dirty = false;
      openFile(body.path);
    }).catch(function (err) { say(err.message); });
  });

  document.getElementById("rename").addEventListener("click", function () {
    if (!current) return;
    var next = prompt("New path", current.path);
    if (!next || next === current.path) return;
    fetch("/api/rename", {
      method: "POST",
      headers: headers(true),
      body: JSON.stringify({ from: current.path, to: next })
    }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t); });
      return res.json();
    }).then(function (body) {
      dirty = false;
      openFile(body.path);
    }).catch(function (err) { say(err.message); });
  });

  document.getElementById("delete").addEventListener("click", function () {
    if (!current) return;
    if (!confirm("Delete " + current.path + "?")) return;
    fetch("/api/file?path=" + encodeURIComponent(current.path) + "&confirm=1", {
      method: "DELETE",
      headers: headers(false)
    }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t); });
      current = null;
      dirty = false;
      editor.set("");
      frame.src = "about:blank";
      say("Deleted");
      return loadTree();
    }).catch(function (err) { say(err.message); });
  });

  document.getElementById("image").addEventListener("change", function (ev) {
    var file = ev.target.files && ev.target.files[0];
    ev.target.value = "";
    if (!file) return;
    var body = new FormData();
    body.append("file", file);
    fetch("/api/upload", { method: "POST", headers: { "X-Frontgen": "1" }, body: body }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t); });
      return res.json();
    }).then(function (payload) {
      editor.wrap("![", "](" + payload.url + ")");
      dirty = true;
      say("Uploaded " + payload.url);
    }).catch(function (err) { say(err.message); });
  });

  document.getElementById("build").addEventListener("click", function () {
    say("Building…");
    fetch("/api/build", { method: "POST", headers: headers(true), body: "{}" }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t); });
      return res.json();
    }).then(function (body) {
      say("Built " + body.pages + " pages");
    }).catch(function (err) { say(err.message); });
  });

  loadTree().then(function () {
    var first = tree.querySelector("button");
    if (first) openFile(first.title);
  }).catch(function (err) { say(err.message); });
})();
