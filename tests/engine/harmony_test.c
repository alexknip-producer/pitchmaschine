/* SPDX-License-Identifier: GPL-3.0-only */
#include <math.h>
#include <stdio.h>
#include <string.h>
#include "px_dsp.h"

enum { RATE = 44100, FRAMES = 16384 };
static px_engine engine;
static float out[FRAMES];
static int failures;

static void check(int ok, const char *name)
{
    if (!ok) { printf("FAIL: %s\n", name); failures++; }
}

static double hz(int note) { return 440.0 * pow(2.0, (note - 69) / 12.0); }

static double amplitude(double frequency)
{
    const double step = frequency * 6.283185307179586 / RATE;
    double re = 0, im = 0;
    for (int i = FRAMES / 2; i < FRAMES; i++) {
        double sample = out[i] * (0.5 - 0.5 * cos(i * 12.566370614359172 / FRAMES));
        re += sample * cos(i * step);
        im += sample * sin(i * step);
    }
    return 8.0 * hypot(re, im) / FRAMES;
}

static void render(px_preset_t p, int note, int reset)
{
    const double step = hz(note) * 6.283185307179586 / RATE;
    if (reset) {
        px_engine_init(&engine, RATE);
        px_engine_set(&engine, &p);
    } else px_engine_knobs(&engine, &p);
    for (int i = 0; i < FRAMES; i += PX_MAX_BLOCK) {
        float in[PX_MAX_BLOCK];
        for (int k = 0; k < PX_MAX_BLOCK; k++) {
            const double phase = (i + k) * step;
            in[k] = (float)(0.13 * sin(phase) + 0.05 * sin(2 * phase) + 0.025 * sin(3 * phase));
        }
        px_engine_process(&engine, in, out + i, PX_MAX_BLOCK);
    }
}

int main(void)
{
    px_preset_t p;
    px_preset_factory(&p, 0);
    memset(p.on, 0, sizeof p.on);
    p.p[PX_B_GATE][PX_PATCH_LEVEL] = 50;
    p.on[PX_B_PITCH] = 1;
    px_preset_set_type(&p, PX_B_PITCH, PX_PIT_HARMONY);
    uint8_t *q = p.p[PX_B_PITCH];
    check(!q[2] && !q[3] && !q[4], "default fixed with a single voice");
    q[0] = (uint8_t)px_harm_value_v43(0, 65);                         /* +3rd (four semitones in fixed mode) */
    q[1] = 85;

    render(p, 52, 1);                   /* E3 */
    check(amplitude(hz(56)) > 0.05 && amplitude(hz(55)) < 0.015, "fixed major third on E");
    check(engine.harm.filled == 0, "fixed mode does not run the detector");

    q[2] = 16;                         /* C major */
    render(p, 52, 0);
    check(amplitude(hz(55)) > 0.05 && amplitude(hz(56)) < 0.015, "C major harmonises E to G");
    render(p, 48, 0);
    check(amplitude(hz(52)) > 0.05 && amplitude(hz(51)) < 0.015, "C major follows a note change and harmonises C to E");
    check(amplitude(hz(48)) > 0.10 && amplitude(hz(55)) < 0.015, "dry C with voice two off");

    q[2] = 28;                         /* C natural minor */
    q[4] = (uint8_t)px_harm_value_v43(1, 85);                         /* +5th */
    render(p, 48, 0);
    check(amplitude(hz(51)) > 0.03 && amplitude(hz(55)) > 0.03, "C minor adds Eb and G");
    q[4] = 0;
    render(p, 48, 0);
    check(amplitude(hz(51)) > 0.05 && amplitude(hz(55)) < 0.015, "voice two turns off while playing");

    q[3] = 20;                         /* D natural minor */
    render(p, 50, 0);
    check(amplitude(hz(53)) > 0.05, "key change to D minor");

    render(p, 40, 0);                   /* low E on a standard guitar */
    check(engine.harm.note == 40, "low guitar E locks");
    render(p, 88, 0);                   /* E at the 24th fret on the high string */
    check(engine.harm.note == 88, "high guitar E locks");
    float silence[PX_MAX_BLOCK] = {0};
    for (int i = 0; i < FRAMES; i += PX_MAX_BLOCK) px_engine_process(&engine, silence, out + i, PX_MAX_BLOCK);
    check(!engine.harm.note && !engine.harm.gain, "silence releases both tracked voices");

    q[2] = 0; q[0] = 100;
    render(p, 48, 1);
    check(amplitude(hz(72)) > 0.05, "fixed shift up two octaves");
    q[2] = 16; q[3] = 0; q[0] = (uint8_t)px_harm_value_v43(0, 65); q[4] = 100;
    render(p, 48, 1);
    check(amplitude(hz(52)) > 0.03 && amplitude(hz(72)) > 0.03, "tracked voice two shifts up two octaves");

    *px_param_slot(&p, PX_B_PITCH, PX_HARM_GLIDE) = 100;
    render(p, 48, 1);
    check(!engine.harm_glide.remaining[0] && !engine.harm_glide.remaining[1], "first detected note starts in tune");
    render(p, 60, 0);   /* Same intervals, new octave; 372 ms into a 500 ms slide. */
    for (int v = 0; v < 2; v++) {
        check(engine.harm_glide.remaining[v] > 0 && engine.ps_inc[v] > engine.harm_glide.target_inc[v],
              "both harmony voices approach the higher note from below");
    }
    render(p, 60, 0);
    check(!engine.harm_glide.remaining[0] && !engine.harm_glide.remaining[1], "both glides finish on a held note");
    if (!failures) puts("harmonizer tests passed");
    return failures != 0;
}
