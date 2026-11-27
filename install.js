// SPDX-License-Identifier: GPL-3.0-only
import { Updater, NEW_LAYOUT } from "./pxota.js";
import { verifyPackage } from "./pxpkg.js";

const connect = document.querySelector("#connect");
const install = document.querySelector("#install");
const device = document.querySelector("#device");
const status = document.querySelector("#status");
let updater;
let busy = false;

const stages = {
  start: "Педаль найдена.",
  verify: "Педаль проверяет пакет…",
  loader: "Ожидание загрузчика…",
  write: "Загрузчик проверяет разметку и записывает образ…",
  reboot: "Ожидание перезапуска…",
};

async function fetchFile(path) {
  const response = await fetch(path, {cache: "no-store"});
  if (!response.ok) throw new Error("Не удалось загрузить " + path);
  return response;
}

connect.onclick = async () => {
  if (busy) return;
  busy = true;
  connect.disabled = true;
  install.disabled = true;
  status.textContent = "";
  device.textContent = "Поиск педали…";
  try {
    const access = await navigator.requestMIDIAccess({sysex: true});
    updater = new Updater(access);
    const found = await updater.identify();
    if (!found) throw new Error("BlackBox не найдена. Проверь кабель и закрой другие MIDI-программы.");
    device.textContent = found.id.text;
    if (found.id.model !== "BlackBox") throw new Error("Установщик ожидает M-VAVE BlackBox в обычном режиме.");
    if (NEW_LAYOUT(found.id)) throw new Error("Эта штатная версия использует неподдерживаемую разметку. Установка заблокирована.");
    install.disabled = false;
  } catch (error) {
    device.textContent = "Подключение не готово. " + error.message;
  } finally {
    busy = false;
    connect.disabled = false;
  }
};

install.onclick = async () => {
  if (busy || install.disabled) return;
  connect.disabled = install.disabled = busy = true;
  try {
    status.textContent = "Проверка размера, SHA-256 и контрольных сумм…";
    const manifest = await (await fetchFile("firmware/manifest.json")).json();
    const entry = manifest.packages.find(p => p.model === "BlackBox");
    const bytes = new Uint8Array(await (await fetchFile("firmware/" + entry.file)).arrayBuffer());
    const pkg = await verifyPackage(bytes, entry);
    const result = await updater.install(pkg.image, pkg.product, stage => {
      if (stages[stage]) status.textContent = stages[stage];
    });
    device.textContent = result;
    status.textContent = "Установка завершена. Педаль перезапустилась и подтвердила версию " + result + ".";
  } catch (error) {
    status.textContent = error.code === "layout"
      ? "Разметка несовместима. Запись приложения заблокирована."
      : "Установка прервана. " + error.message;
  } finally {
    busy = false;
    connect.disabled = false;
  }
};

if (!navigator.requestMIDIAccess) {
  connect.disabled = true;
  device.textContent = "Web MIDI недоступен. Открой страницу напрямую в Chrome или Edge на компьютере.";
}
