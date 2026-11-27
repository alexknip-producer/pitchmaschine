// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"golang.org/x/sys/windows"
)

func main() {
	if err := window(); err != nil {
		walk.MsgBox(nil, "Pitchmaschine", err.Error(), walk.MsgBoxIconError)
	}
}

func window() error {
	mutexName, _ := windows.UTF16PtrFromString("Local\\PitchmaschineLiveLauncher")
	lock, e := windows.CreateMutex(nil, false, mutexName)
	if lock != 0 {
		defer windows.CloseHandle(lock)
	}
	if e != nil {
		return fmt.Errorf("второе окно открыть не удалось: %w", e)
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	dir := filepath.Dir(exe)
	player := filepath.Join(dir, "player.exe")
	cache, e := os.UserCacheDir()
	if e != nil {
		return e
	}
	cache = filepath.Join(cache, "Pitchmaschine", "engines")
	if e = os.MkdirAll(cache, 0700); e != nil {
		return e
	}
	u := updater{cache: cache, api: "https://api.github.com", raw: "https://raw.githubusercontent.com", client: &http.Client{Timeout: 20 * time.Second}, probe: func(p string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, player, p, "--probe")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		return cmd.Run()
	}}
	h := u.saved()
	if h.Current.Tag == "" {
		var v engineVersion
		data, e := os.ReadFile(filepath.Join(dir, "release", "manifest.json"))
		if e != nil {
			return e
		}
		if e = json.Unmarshal(data, &v); e != nil {
			return e
		}
		data, e = os.ReadFile(filepath.Join(dir, "release", moduleName))
		if e != nil {
			return e
		}
		h, e = u.install(h, v, data)
		if e != nil {
			return e
		}
	}
	var mw *walk.MainWindow
	var status, version, playing *walk.Label
	var check, start, older, stopButton *walk.PushButton
	var audio *exec.Cmd
	var active engineVersion
	checking := false
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	refresh := func() {
		version.SetText("Доступна версия  " + h.Current.Tag)
		if audio == nil {
			playing.SetText("Аудиопоток остановлен")
		} else {
			playing.SetText("Запущен плеер  " + active.Tag)
		}
		start.SetText("Играть · " + h.Current.Tag)
		start.SetEnabled(audio == nil || active != h.Current)
		older.SetText("Предыдущая версия  " + h.Previous.Tag)
		older.SetEnabled(h.Previous.Tag != "" && (audio == nil || active != h.Previous))
		stopButton.SetEnabled(audio != nil)
		check.SetEnabled(!checking)
	}
	stop := func() {
		if audio == nil {
			return
		}
		p := audio.Process
		name, _ := windows.UTF16PtrFromString(fmt.Sprintf("PitchmaschineStop-%d", p.Pid))
		ev, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
		if err == nil {
			windows.SetEvent(ev)
			windows.CloseHandle(ev)
		}
		handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(p.Pid))
		if err == nil {
			r, _ := windows.WaitForSingleObject(handle, 1200)
			windows.CloseHandle(handle)
			if r != windows.WAIT_OBJECT_0 {
				p.Kill()
			}
		} else {
			p.Kill()
		}
		audio = nil
	}
	launch := func(v engineVersion, setup bool) {
		if !u.valid(v) {
			status.SetText("Проверка кеша не прошла. Нажми «Проверить GitHub».")
			return
		}
		stop()
		args := []string{u.path(v)}
		if setup {
			args = append(args, "--setup")
		}
		cmd := exec.Command(player, args...)
		cmd.Dir = dir
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
		if e := cmd.Start(); e != nil {
			status.SetText(e.Error())
			refresh()
			return
		}
		audio = cmd
		active = v
		refresh()
		go func() {
			err := cmd.Wait()
			if ctx.Err() != nil {
				return
			}
			mw.Synchronize(func() {
				if audio == cmd {
					audio = nil
					if err != nil {
						status.SetText("Плеер завершился с ошибкой. Проверь устройство и частоту 44,1 кГц.")
					}
					refresh()
				}
			})
		}()
	}
	update := func() {
		if checking {
			return
		}
		checking = true
		refresh()
		status.SetText("Проверяю последний релиз на GitHub…")
		snapshot := h
		go func() {
			next, err := u.latest(ctx, snapshot)
			if ctx.Err() != nil {
				return
			}
			mw.Synchronize(func() {
				checking = false
				if err != nil {
					status.SetText("Доступна локальная версия. Проверка GitHub: " + err.Error())
				} else {
					h = next
					status.SetText("Проверено. Релиз GitHub: " + h.Current.Tag)
				}
				refresh()
			})
		}()
	}
	err := (MainWindow{AssignTo: &mw, Title: "Pitchmaschine Live", Size: Size{Width: 580, Height: 350}, MinSize: Size{Width: 520, Height: 330}, Layout: VBox{Margins: Margins{Left: 20, Top: 16, Right: 20, Bottom: 16}, Spacing: 9}, Children: []Widget{
		Label{Text: "Pitchmaschine Live", Font: Font{PointSize: 19, Bold: true}},
		Label{AssignTo: &version}, Label{AssignTo: &playing},
		Composite{Layout: HBox{}, Children: []Widget{PushButton{AssignTo: &start, OnClicked: func() { launch(h.Current, false) }}, PushButton{AssignTo: &stopButton, Text: "Остановить", OnClicked: func() { stop(); refresh() }}}},
		Composite{Layout: HBox{}, Children: []Widget{PushButton{AssignTo: &older, OnClicked: func() { launch(h.Previous, false) }}, PushButton{Text: "Аудиоустройство…", OnClicked: func() { launch(h.Current, true) }}}},
		PushButton{Text: "Локальная разработка · Dev", OnClicked: func() {
			stop()
			refresh()
			script, _ := windows.UTF16PtrFromString(filepath.Join(dir, "Dev.cmd"))
			working, _ := windows.UTF16PtrFromString(dir)
			if err := windows.ShellExecute(0, nil, script, nil, working, windows.SW_SHOWNORMAL); err != nil {
				status.SetText(err.Error())
			} else {
				status.SetText("Режим разработки открыт в отдельном окне. Закрой его перед запуском релизного плеера.")
			}
		}},
		Label{Text: "44,1 кГц · B в окне плеера — сухой сигнал / эффект"},
		HSeparator{}, PushButton{AssignTo: &check, Text: "Проверить GitHub", OnClicked: update},
		Label{AssignTo: &status}, VSpacer{},
	}}).Create()
	if err != nil {
		return err
	}
	defer mw.Dispose()
	mw.Closing().Attach(func(_ *bool, _ walk.CloseReason) { cancel(); stop() })
	refresh()
	mw.Show()
	if len(os.Args) > 1 && os.Args[1] == "--setup" {
		launch(h.Current, true)
	}
	update()
	mw.Run()
	return nil
}
