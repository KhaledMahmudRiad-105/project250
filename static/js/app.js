// Small helpers used by every page. No libraries.

// Theme: remembered in localStorage ("dark" by default).
function applyTheme(theme) {
  document.documentElement.setAttribute("data-theme", theme);
  document.querySelectorAll("[data-theme-toggle]").forEach(function (btn) {
    btn.textContent = theme === "dark" ? "☀" : "☾";
    btn.title = theme === "dark" ? "Switch to light theme" : "Switch to dark theme";
  });
}

function currentTheme() {
  try { return localStorage.getItem("theme") || "dark"; } catch (e) { return "dark"; }
}

document.addEventListener("DOMContentLoaded", function () {
  applyTheme(currentTheme());

  document.querySelectorAll("[data-theme-toggle]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var next = currentTheme() === "dark" ? "light" : "dark";
      try { localStorage.setItem("theme", next); } catch (e) {}
      applyTheme(next);
    });
  });

  // Password "Show" / "Hide" toggle.
  document.querySelectorAll("[data-show-password]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var input = document.getElementById(btn.getAttribute("data-show-password"));
      var hidden = input.type === "password";
      input.type = hidden ? "text" : "password";
      btn.textContent = hidden ? btn.dataset.hide : btn.dataset.show;
    });
  });

  // Ask before destructive actions: <form data-confirm="Delete this student?">
  document.querySelectorAll("form[data-confirm]").forEach(function (form) {
    form.addEventListener("submit", function (e) {
      if (!window.confirm(form.getAttribute("data-confirm"))) e.preventDefault();
    });
  });

  // Show only matching options in a second dropdown (teachers for a subject,
  // sections for a class):
  // <select data-filter-target="otherSelect">; both selects' options carry data-group.
  document.querySelectorAll("[data-filter-target]").forEach(function (select) {
    var target = document.getElementById(select.getAttribute("data-filter-target"));
    function filter() {
      var chosen = select.options[select.selectedIndex];
      var group = chosen ? chosen.getAttribute("data-group") : "";
      Array.prototype.forEach.call(target.options, function (opt) {
        var match = !opt.value || !group || opt.getAttribute("data-group") === group;
        opt.hidden = !match;
        if (!match && opt.selected) target.value = "";
      });
    }
    select.addEventListener("change", filter);
    filter();
  });

  // Attendance: "Mark all present / absent" buttons.
  document.querySelectorAll("[data-mark-all]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var status = btn.getAttribute("data-mark-all");
      document.querySelectorAll('input[type=radio][value="' + status + '"]').forEach(function (r) {
        r.checked = true;
      });
    });
  });

  // Auto-submit filter dropdowns: <select data-autosubmit>
  document.querySelectorAll("select[data-autosubmit]").forEach(function (s) {
    s.addEventListener("change", function () { s.form.submit(); });
  });
});

// Sidebar on small screens: the menu button opens it, the backdrop closes it.
document.addEventListener("DOMContentLoaded", function () {
  document.querySelectorAll("[data-open-sidebar]").forEach(function (b) {
    b.addEventListener("click", function () { document.body.classList.add("nav-open"); });
  });
  document.querySelectorAll("[data-close-sidebar]").forEach(function (b) {
    b.addEventListener("click", function () { document.body.classList.remove("nav-open"); });
  });
});
