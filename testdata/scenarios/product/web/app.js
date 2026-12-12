// The fixture web app: it shows the API's version through the web server, and adds a note, saying what the API said.
const $ = (id) => document.getElementById(id);
fetch("/api/version").then(async (r) => { $("version").textContent = `Version ${(await r.json()).version}`; });
$("open").addEventListener("click", () => { $("form").hidden = false; $("open").hidden = true; });
$("form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const r = await fetch("/api/notes", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ text: $("text").value }) });
  const body = await r.json();
  $("said").textContent = r.status === 201 ? "Saved" : body.error.message;
});
