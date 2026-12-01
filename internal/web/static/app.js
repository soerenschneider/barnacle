// Small enhancements on top of htmx. Kept in a file so the Content-Security-Policy can forbid inline scripts.
(function () {
  "use strict";

  // Remove toasts once they faded out.
  document.addEventListener("animationend", function (e) {
    if (e.animationName === "toast-out") e.target.remove();
  });

  // Highlight runs added by an action, so it is obvious where a correction was recorded.
  document.addEventListener("htmx:oobAfterSwap", function (e) {
    var run = e.detail.target && e.detail.target.querySelector(":scope > .run");
    if (run) run.classList.add("run-new");
  });

  document.addEventListener("keydown", function (e) {
    var tag = (e.target.tagName || "").toLowerCase();
    var typing = tag === "input" || tag === "textarea" || e.target.isContentEditable;

    // "/" focuses the search.
    if (e.key === "/" && !typing && !e.metaKey && !e.ctrlKey) {
      var search = document.querySelector(".search input");
      if (search) {
        e.preventDefault();
        search.focus();
        search.select();
      }
    }

    // Escape closes the correction form.
    if (e.key === "Escape") {
      var form = e.target.closest && e.target.closest(".fix");
      var cancel = form && form.querySelector(".btn-cancel");
      if (cancel) cancel.click();
    }
  });

  // Surface failed requests, htmx ignores them by default.
  document.addEventListener("htmx:responseError", function (e) {
    toast("Request failed: " + e.detail.xhr.status + " " + (e.detail.xhr.statusText || ""));
  });
  document.addEventListener("htmx:sendError", function () {
    toast("Could not reach barnacle, is it still running?");
  });

  function toast(msg) {
    var box = document.getElementById("toasts");
    if (!box) return;
    var el = document.createElement("div");
    el.className = "toast toast-err";
    el.setAttribute("role", "status");
    el.textContent = msg;
    box.appendChild(el);
  }
})();
