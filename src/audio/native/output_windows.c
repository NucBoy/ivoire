#define WIN32_LEAN_AND_MEAN
#define COBJMACROS
#include <windows.h>
#include <mmdeviceapi.h>
#include <audioclient.h>
#include <avrt.h>
#include <stdlib.h>
#include <string.h>

static const CLSID enumerator_class = {0xbcde0395,0xe52f,0x467c,{0x8e,0x3d,0xc4,0x57,0x92,0x91,0x69,0x2e}};
static const IID enumerator_id = {0xa95664d2,0x9614,0x4f35,{0xa7,0x46,0xde,0x8d,0xb6,0x36,0x17,0xe6}};
static const IID client_id = {0x1cb9ad4c,0xdbfa,0x4c32,{0xb1,0x78,0xc2,0xf5,0x68,0xa7,0x03,0xb2}};
static const IID render_id = {0xf294acfc,0x3146,0x4483,{0xa7,0xbf,0xad,0xdc,0xa7,0xc2,0x60,0xe2}};

typedef struct {
    IAudioClient *client;
    IAudioRenderClient *render;
    HANDLE event, task;
    UINT32 capacity, block, primed;
    BOOL running;
} Output;

void ivoire_output_close(Output *s) {
    if (s->running) IAudioClient_Stop(s->client);
    if (s->task) AvRevertMmThreadCharacteristics(s->task);
    if (s->render) IAudioRenderClient_Release(s->render);
    if (s->client) IAudioClient_Release(s->client);
    if (s->event) CloseHandle(s->event);
    free(s);
    CoUninitialize();
}

Output *ivoire_output_open(UINT32 rate, UINT32 block) {
    Output *s = calloc(1, sizeof(*s));
    if (!s) return NULL;
    if (FAILED(CoInitializeEx(NULL, COINIT_MULTITHREADED))) {
        free(s);
        return NULL;
    }
    s->block = block;
    IMMDeviceEnumerator *devices = NULL;
    IMMDevice *device = NULL;
    if (FAILED(CoCreateInstance(&enumerator_class, NULL, CLSCTX_ALL, &enumerator_id, (void **)&devices))) goto fail;
    HRESULT hr = IMMDeviceEnumerator_GetDefaultAudioEndpoint(devices, eRender, eConsole, &device);
    IMMDeviceEnumerator_Release(devices);
    if (FAILED(hr)) goto fail;
    hr = IMMDevice_Activate(device, &client_id, CLSCTX_ALL, NULL, (void **)&s->client);
    IMMDevice_Release(device);
    if (FAILED(hr)) goto fail;

    REFERENCE_TIME period;
    if (FAILED(IAudioClient_GetDevicePeriod(s->client, &period, NULL))) goto fail;
    WAVEFORMATEX format = {WAVE_FORMAT_IEEE_FLOAT, 2, rate, rate * 8, 8, 32, 0};
    DWORD flags = AUDCLNT_STREAMFLAGS_EVENTCALLBACK | AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM |
                  AUDCLNT_STREAMFLAGS_SRC_DEFAULT_QUALITY;
    REFERENCE_TIME duration = max(3 * period, 4LL * block * 10000000 / rate);
    if (FAILED(IAudioClient_Initialize(s->client, AUDCLNT_SHAREMODE_SHARED, flags, duration, 0, &format, NULL))) goto fail;
    if (FAILED(IAudioClient_GetBufferSize(s->client, &s->capacity)) || s->capacity < block) goto fail;
    s->event = CreateEventW(NULL, FALSE, FALSE, NULL);
    if (!s->event || FAILED(IAudioClient_SetEventHandle(s->client, s->event))) goto fail;
    if (FAILED(IAudioClient_GetService(s->client, &render_id, (void **)&s->render))) goto fail;
    DWORD index = 0;
    s->task = AvSetMmThreadCharacteristicsW(L"Audio", &index);
    return s;
fail:
    ivoire_output_close(s);
    return NULL;
}

int ivoire_output_reset(Output *s) {
    if (s->running && FAILED(IAudioClient_Stop(s->client))) return 0;
    s->running = FALSE;
    s->primed = 0;
    return SUCCEEDED(IAudioClient_Reset(s->client));
}

int ivoire_output_wait(Output *s) {
    if (!s->running) return 1;
    ULONGLONG deadline = GetTickCount64() + 250;
    for (;;) {
        UINT32 queued;
        if (FAILED(IAudioClient_GetCurrentPadding(s->client, &queued))) return 0;
        if (queued <= s->capacity - s->block) return 1;
        ULONGLONG now = GetTickCount64();
        if (now >= deadline || WaitForSingleObject(s->event, (DWORD)(deadline - now)) != WAIT_OBJECT_0) return 0;
    }
}

int ivoire_output_write(Output *s, const float *samples) {
    BYTE *data;
    if (FAILED(IAudioRenderClient_GetBuffer(s->render, s->block, &data))) return 0;
    memcpy(data, samples, s->block * 2 * sizeof(float));
    if (FAILED(IAudioRenderClient_ReleaseBuffer(s->render, s->block, 0))) return 0;
    if (!s->running) {
        s->primed += s->block;
        // The device capacity need not be a multiple of the mixer block.
        if (s->primed > s->capacity - s->block) {
            if (FAILED(IAudioClient_Start(s->client))) return 0;
            s->running = TRUE;
        }
    }
    return 1;
}

UINT32 ivoire_output_padding(Output *s) {
    UINT32 queued = 0;
    return SUCCEEDED(IAudioClient_GetCurrentPadding(s->client, &queued)) ? queued : 0;
}
