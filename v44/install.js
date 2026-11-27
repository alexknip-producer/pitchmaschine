// SPDX-License-Identifier: GPL-3.0-only
import { Updater, MODELS, IS_OTA, NEW_LAYOUT } from "./pxota.js?v=midi2";
import { verifyPackage } from "./pxpkg.js";

const connect = document.querySelector("#connect");
const install = document.querySelector("#install");
const device = document.querySelector("#device");
const status = document.querySelector("#status");
const diagnostics = document.querySelector("#midi");
const ports = document.querySelector("#ports");
const android = /Android/i.test(navigator.userAgent);
document.querySelector("#android").hidden = !android;
let access;
let updater;
let model;
let busy = false;
let probes = [];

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

const connected = (list) => [...list.values()].filter(port => port.state !== "disconnected");
const portName = (port) => port.name || "без имени";

function showPorts() {
  const inputs = connected(access.inputs);
  const outputs = connected(access.outputs);
  const outcome = { open: "порт не открылся", send: "SysEx не отправился", timeout: "ответа нет" };
  ports.textContent = [
    "Входы MIDI — " + (inputs.map(portName).join(", ") || "нет"),
    "Выходы MIDI — " + (outputs.map(portName).join(", ") || "нет"),
    ...probes.map(({ input, output, result, id }) => `${portName(input)} / ${portName(output)} — ${id?.text || outcome[result]}`),
  ].join("\n");
  diagnostics.hidden = false;
  return { inputs, outputs };
}

function connectionError() {
  const { inputs, outputs } = showPorts();
  diagnostics.open = true;
  if (!inputs.length && !outputs.length) return android
    ? "Chrome не видит MIDI-устройств. Переподключи педаль через USB‑OTG и повтори поиск."
    : "Chrome не видит MIDI-устройств. Переподключи педаль по USB и повтори поиск.";
  if (!inputs.length || !outputs.length) return "Для обмена с педалью нужны MIDI-вход и MIDI-выход. Сейчас виден только один из них.";
  if (!probes.length) return "В браузере есть MIDI-порты, но подходящая пара входа и выхода не найдена.";
  if (probes.some(p => p.id)) return "MIDI-устройство ответило, но его идентификатор не подходит для этого установщика.";
  if (probes.every(p => p.result === "open" || p.result === "send"))
    return "Браузер не смог открыть MIDI-порты или отправить SysEx. Проверь разрешение MIDI для сайта.";
  return "MIDI-порты видны, но педаль не ответила на запрос версии.";
}

connect.onclick = async () => {
  if (busy) return;
  busy = true;
  model = null;
  connect.disabled = true;
  install.disabled = true;
  status.textContent = "";
  device.textContent = "Поиск педали…";
  try {
    if (!access) {
      access = await navigator.requestMIDIAccess({sysex: true});
      access.onstatechange = showPorts;
    }
    if (access.sysexEnabled === false) throw new Error("Разреши сайту MIDI-доступ с SysEx.");
    probes = [];
    showPorts();
    updater = new Updater(access);
    const found = await updater.identify(probe => probes.push(probe));
    if (!found) throw new Error(connectionError());
    showPorts();
    device.textContent = found.id.text;
    if (IS_OTA(found.id) || !MODELS.includes(found.id.model))
      throw new Error("Подключи M-VAVE BlackBox или Donner Pocket X в обычном режиме.");
    if (NEW_LAYOUT(found.id)) throw new Error("Эта штатная версия использует неподдерживаемую разметку. Установка заблокирована.");
    model = found.id.model;
    install.disabled = false;
  } catch (error) {
    const denied = error.name === "NotAllowedError" || error.name === "SecurityError";
    device.textContent = denied
      ? "Chrome заблокировал MIDI-доступ. Разреши MIDI и SysEx для этого сайта в настройках браузера."
      : "Подключение не готово. " + error.message;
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
    const entry = manifest.packages.find(p => p.model === model);
    if (!entry) throw new Error("Для этой модели нет пакета v44.");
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
