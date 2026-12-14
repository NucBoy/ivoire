const el = (id) => document.getElementById(id);
let french = navigator.language.startsWith("fr");
let message = ["", ""];
const text = (en, fr) => (french ? fr : en);
const code = new URLSearchParams(location.search).get("code");
let pairing =
  location.pathname === "/activate" && /^[A-Z0-9]{8}$/.test(code ?? "");
if (pairing) el("code").textContent = code;
if (location.pathname === "/activate" && !pairing)
  message = ["Invalid device code.", "Code d’appareil incorrect."];

function translate() {
  document.documentElement.lang = text("en", "fr");
  el("language").textContent = text("FR", "EN");
  for (const node of document.querySelectorAll("[data-fr]")) {
    node.dataset.en ??= node.textContent;
    node.textContent = text(node.dataset.en, node.dataset.fr);
  }
  el("status").textContent = text(...message);
}
el("language").onclick = () => {
  french = !french;
  translate();
};
translate();

async function post(path, data = {}) {
  const res = await fetch("/" + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
  if (!res.ok) throw res.status;
  return res.json();
}

function show({ kind, email, keys }) {
  for (const name of ["web", "mfa", "otp", "guest"])
    el(name).hidden = name !== kind;
  el("identity").textContent = kind === "web" ? email : "";
  el("count").textContent = keys ?? 0;
  el("register").hidden = keys >= 5;
  el("logout").hidden = kind === "guest";
  el("pairing").hidden = !pairing;
  el("approve").hidden = kind !== "web";
  el("digits").value = "";
}

function closePairing() {
  pairing = false;
  el("pairing").hidden = true;
  history.replaceState(null, "", "/");
}

async function run(action) {
  const buttons = document.querySelectorAll("button");
  buttons.forEach((b) => (b.disabled = true));
  message = ["", ""];
  try {
    await action();
  } catch (error) {
    message = {
      401: [
        "Verification failed or session expired.",
        "Échec de la vérification ou session expirée.",
      ],
      410: [
        "Device code expired or already used.",
        "Code d’appareil expiré ou déjà utilisé.",
      ],
      429: [
        "Too many requests. Try again later.",
        "Trop de demandes. Réessayez plus tard.",
      ],
      400: ["Check the address or code.", "Vérifiez l’adresse ou le code."],
      409: ["This key cannot be added.", "Impossible d’ajouter cette clé."],
      passkey: [
        "Passkey unavailable or cancelled. Use a recent browser.",
        "Clé indisponible ou opération annulée. Utilisez un navigateur récent.",
      ],
    }[error] ?? [
      "Service unavailable. Try again.",
      "Service indisponible. Réessayez.",
    ];
    if (error === 401)
      await post("account")
        .then(show)
        .catch(() => {});
  } finally {
    buttons.forEach((b) => (b.disabled = false));
    translate();
  }
}

async function passkey(register) {
  const options = await post("options");
  let response;
  try {
    const credential = register
      ? await navigator.credentials.create({
          publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(options),
        })
      : await navigator.credentials.get({
          publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options),
        });
    response = credential.toJSON();
  } catch {
    throw "passkey";
  }
  show(await post("passkey", { response }));
}

el("send").onsubmit = (e) => {
  e.preventDefault();
  run(async () => show(await post("email", { email: el("email").value })));
};
el("verify").onsubmit = (e) => {
  e.preventDefault();
  run(async () => show(await post("verify", { code: el("digits").value })));
};
el("approve").onclick = () =>
  run(async () => {
    await post("approve", { code });
    closePairing();
    message = [
      "Device linked. Return to Ivoire.",
      "Appareil associé. Revenez dans Ivoire.",
    ];
  });
el("cancel").onclick = closePairing;
el("register").onclick = () => run(() => passkey(true));
el("authenticate").onclick = () => run(() => passkey(false));
for (const action of ["logout", "revoke"])
  el(action).onclick = () => run(async () => show(await post(action)));
run(async () => show(await post("account")));
