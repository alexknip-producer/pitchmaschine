// SPDX-License-Identifier: GPL-3.0-only
#include <stdio.h>
#include <math.h>
#include <string.h>
#include <stdlib.h>
#include <conio.h>
#include <windows.h>
#include "portaudio.h"
#include "px_dsp.h"

#ifdef PM_RELEASE_PLAYER
static void (*process_block)(const float *, float *, int);
static void (*initialize_engine)(void);
#else
#include "module.c"
#endif
static int inputs, outputs, channel;
static volatile LONG bypass, glitches;
static int callback(const void *input, void *output, unsigned long frames,
                    const PaStreamCallbackTimeInfo *time, PaStreamCallbackFlags flags, void *context)
{
    (void)time; (void)context;
    const float *src = input;
    float *dst = output;
    float dry[PX_MAX_BLOCK], wet[PX_MAX_BLOCK];
    if (flags & (paInputOverflow | paOutputUnderflow)) InterlockedIncrement(&glitches);
    int direct = InterlockedCompareExchange(&bypass, 0, 0);
    while (frames) {
        int n = frames > PX_MAX_BLOCK ? PX_MAX_BLOCK : (int)frames;
        for (int i = 0; i < n; ++i) dry[i] = src ? src[i * inputs + channel] : 0;
#ifdef PM_RELEASE_PLAYER
        process_block(dry, wet, n);
#else
        pm_process(dry, wet, n);
#endif
        for (int i = 0; i < n; ++i) {
            float x = direct ? dry[i] : wet[i];
            x = isfinite(x) ? fmaxf(-1, fminf(1, x)) : 0;
            for (int c = 0; c < outputs; ++c) *dst++ = x;
        }
        if (src) src += n * inputs;
        frames -= n;
    }
    return paContinue;
}

static int number(const char *prompt, int fallback, int lo, int hi)
{
    char line[80], extra;
    int v;
    for (;;) {
        printf("%s [%d]: ", prompt, fallback); fflush(stdout);
        if (!fgets(line, sizeof line, stdin)) exit(1);
        if (line[0] == '\n') return fallback;
        if (sscanf(line, "%d %c", &v, &extra) == 1 && v >= lo && v <= hi) return v;
        printf("Choose %d..%d.\n", lo, hi);
    }
}

static int duplex(int i)
{
    const PaDeviceInfo *d = Pa_GetDeviceInfo(i);
    return d && d->maxInputChannels && d->maxOutputChannels;
}

static int run(int setup)
{
    int count = Pa_GetDeviceCount(), id = -1, preferred = -1, buffer = 128, api = -1;
    char stored[512] = "";
    FILE *f = setup ? NULL : fopen("live-settings.txt", "r");
    if (f) {
        if (fscanf(f, "%d %d %d\n", &api, &channel, &buffer) != 3 ||
            !fgets(stored, sizeof stored, f)) stored[0] = 0;
        stored[strcspn(stored, "\r\n")] = 0;
        fclose(f);
    }
    for (int i = 0; i < count; ++i) if (duplex(i)) {
        const PaDeviceInfo *d = Pa_GetDeviceInfo(i);
        const PaHostApiInfo *a = Pa_GetHostApiInfo(d->hostApi);
        if (preferred < 0 || a->type == paASIO) preferred = i;
        printf("%d  %s / %s\n", i, a->name, d->name);
        if (api == a->type && !strcmp(d->name, stored) && channel >= 0 &&
            channel < d->maxInputChannels && buffer >= 32 && buffer <= 2048) id = i;
    }
    if (preferred < 0) { puts("No duplex device. Connect your interface and install its x64 ASIO driver."); return 1; }
    if (id < 0) {
        do { id = number("Audio device", preferred, 0, count - 1); } while (!duplex(id));
        channel = number("Guitar input", 1, 1, Pa_GetDeviceInfo(id)->maxInputChannels) - 1;
        buffer = number("Buffer frames (64, 128, 256...)", 128, 32, 2048);
    }
    const PaDeviceInfo *d = Pa_GetDeviceInfo(id);
    inputs = channel + 1;
    outputs = d->maxOutputChannels >= 2 ? 2 : 1;
    PaStreamParameters in = {id, inputs, paFloat32, buffer / 44100.0, NULL};
    PaStreamParameters out = {id, outputs, paFloat32, buffer / 44100.0, NULL};
#ifdef PM_RELEASE_PLAYER
    initialize_engine();
#else
    pm_init();
#endif
    PaStream *stream;
    PaError err = Pa_OpenStream(&stream, &in, &out, 44100, buffer, paNoFlag, callback, NULL);
    if (!err) {
        err = Pa_StartStream(stream);
        if (!err) {
            f = fopen("live-settings.txt", "w");
            if (f) {
                fprintf(f,"%d %d %d\n%s\n",Pa_GetHostApiInfo(d->hostApi)->type,channel,buffer,d->name);
                fclose(f);
            }
            const PaStreamInfo *info = Pa_GetStreamInfo(stream);
            printf("POLY OCTAVE | %s | input %d | %.1f + %.1f ms driver estimate\n"
                   "B: bypass   Q: quit\n", d->name, channel+1,
                   1000*info->inputLatency, 1000*info->outputLatency);
            char eventName[64];
            snprintf(eventName, sizeof eventName, "PitchmaschineStop-%lu", GetCurrentProcessId());
            HANDLE stop = CreateEventA(NULL, TRUE, FALSE, eventName);
            while ((err = Pa_IsStreamActive(stream)) == 1) {
                if (stop && WaitForSingleObject(stop, 0) == WAIT_OBJECT_0) break;
                if (_kbhit()) {
                    int key = _getch();
                    if (key == 'q' || key == 'Q') break;
                    if (key == 'b' || key == 'B') {
                        InterlockedExchange(&bypass, !bypass);
                        printf("%s | stream glitches: %ld\n", bypass ? "Dry" : "Effect", glitches);
                    }
                }
                Sleep(40);
            }
            if (stop) CloseHandle(stop);
            if (err >= 0) err = paNoError;
            Pa_StopStream(stream);
        }
        Pa_CloseStream(stream);
    }
    if (err) printf("Audio: %s. Set the interface to 44100 Hz, close other audio apps and run Setup.cmd.\n", Pa_GetErrorText(err));
    return err != paNoError;
}

#ifdef PM_RELEASE_PLAYER
int wmain(int argc, wchar_t **argv)
#else
int main(int argc, char **argv)
#endif
{
    wchar_t path[32768];
    DWORD length = GetModuleFileNameW(NULL, path, 32768);
    if (length && length < 32768 && wcsrchr(path, L'\\')) {
        *wcsrchr(path, L'\\') = 0; SetCurrentDirectoryW(path);
    }
#ifdef PM_RELEASE_PLAYER
    if (argc < 2) { puts("Open Pitchmaschine.exe to select an engine."); return 2; }
    HMODULE module = LoadLibraryExW(argv[1], NULL, LOAD_LIBRARY_SEARCH_SYSTEM32);
    int (*abi)(void) = module ? (int (*)(void))GetProcAddress(module, "pm_abi") : NULL;
    if (!abi || abi() != 1) { puts("Incompatible engine ABI."); return 2; }
    process_block = (void (*)(const float *, float *, int))GetProcAddress(module,"pm_process");
    initialize_engine = (void (*)(void))GetProcAddress(module,"pm_init");
    if (!process_block || !initialize_engine) return 2;
    if (argc == 3 && !wcscmp(argv[2], L"--probe")) {
        float input[64] = {0.1f}, output[64];
        initialize_engine(); process_block(input, output, 64);
        for (int i=0;i<64;i++) if (!isfinite(output[i])) return 2;
        return 0;
    }
    freopen("CONIN$", "r", stdin);
    freopen("CONOUT$", "w", stdout);
    int setup = argc == 3 && !wcscmp(argv[2], L"--setup");
#else
    int setup = argc > 1 && !strcmp(argv[1], "--setup");
#endif
    PaError err = Pa_Initialize();
    int failed = 1;
    if (!err) { failed = run(setup); Pa_Terminate(); }
    else puts(Pa_GetErrorText(err));
    if (failed) { puts("Press a key to close."); _getch(); }
    return failed;
}
