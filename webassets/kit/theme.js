/* Applies a stored theme choice before the first paint. Storage key "theme", values "light" or "dark";
   without a choice the operating system decides. Load it in <head> before the stylesheets. */
(function () {
  try {
    var t = localStorage.getItem("theme");
    if (t === "light" || t === "dark") document.documentElement.setAttribute("data-theme", t);
  } catch (e) { /* storage unavailable: follow the system */ }
})();
