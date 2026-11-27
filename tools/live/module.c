// SPDX-License-Identifier: GPL-3.0-only
#include "px_dsp.h"
#include <string.h>

static px_engine engine;

__declspec(dllexport) int pm_abi(void) { return 1; }

__declspec(dllexport) void pm_init(void)
{
    px_preset_t preset;
    px_preset_factory(&preset, 0);
    memset(preset.on, 0, sizeof preset.on);
    preset.on[PX_B_PITCH] = 1;
    preset.type[PX_B_PITCH] = PX_PIT_POLYOCT;
    preset.p[PX_B_PITCH][0] = 70;
    preset.p[PX_B_PITCH][1] = 25;
    preset.p[PX_B_PITCH][2] = 80;
    px_engine_init(&engine, 44100);
    px_engine_set(&engine, &preset);
}

__declspec(dllexport) void pm_process(const float *input, float *output, int frames)
{
    px_engine_process(&engine, input, output, frames);
}
