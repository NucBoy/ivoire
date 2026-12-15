/* dr_flac 0.13.4, commit 806ee9ada8ca9827b22f76827f739c290f37ba48.
 * The upstream license is in src/assets/dr_flac-LICENSE.txt.
 */
#ifndef _WIN32
#define _POSIX_C_SOURCE 200809L
#endif

#include <stdatomic.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <process.h>
#else
#include <errno.h>
#include <pthread.h>
#include <time.h>
#include <unistd.h>
#endif

#define DR_FLAC_NO_STDIO
#define DR_FLAC_NO_OGG
#define DR_FLAC_IMPLEMENTATION
#include "dr_flac.h"

enum {
    PAGE_FRAMES = 8192,
    OVERLAP_FRAMES = 3,
    WINDOW_FRAMES = PAGE_FRAMES + OVERLAP_FRAMES,
    SLOT_COUNT = 512,
    MAX_RECORDINGS = 4 * 88 * 20,
    MAX_PAGES = 131072,
    ATTACK_LIMIT = 48 * 1024 * 1024
};

#define SLOT_WRITING UINT32_C(0x80000000)
#define PAGE_FAILED UINT32_MAX

_Static_assert(ATOMIC_INT_LOCK_FREE == 2 && ATOMIC_LLONG_LOCK_FREE == 2,
               "The mixer requires lock-free cache operations.");

typedef struct {
    uintptr_t file;
    uint64_t offset;
    uint32_t bytes;
    uint32_t frames;
    uint32_t first_page;
    int16_t *attack;
} Recording;

typedef struct {
    const Recording *recording;
    uint32_t position, buffer_start, buffer_bytes;
    uint8_t buffer[16384];
} Stream;

typedef struct {
    atomic_uint state;
    uint32_t page;
    int16_t pcm[2 * WINDOW_FRAMES];
} Slot;

static Recording recordings[MAX_RECORDINGS + 1];
static uint32_t recording_count, page_count;
static size_t attack_bytes;
static uint16_t page_recording[MAX_PAGES];
static atomic_uint page_slots[MAX_PAGES];
static _Atomic(uint64_t) epoch;
static _Atomic(uint64_t) page_use[MAX_PAGES];
static _Atomic(uint64_t) requests[MAX_PAGES / 64];
static Slot slots[SLOT_COUNT];

static uint32_t window_size(const Recording *recording, uint32_t start)
{
    uint32_t remaining = recording->frames - start;
    return remaining < WINDOW_FRAMES ? remaining : WINDOW_FRAMES;
}

static size_t read_at(uintptr_t file, void *target, size_t count, uint64_t offset)
{
#ifdef _WIN32
    LARGE_INTEGER position;
    position.QuadPart = (LONGLONG)offset;
    DWORD bytes = 0;
    if (!SetFilePointerEx((HANDLE)file, position, NULL, FILE_BEGIN) ||
        !ReadFile((HANDLE)file, target, (DWORD)count, &bytes, NULL)) return 0;
    return bytes;
#else
    ssize_t bytes;
    do {
        bytes = pread((int)file, target, count, (off_t)offset);
    } while (bytes < 0 && errno == EINTR);
    return bytes > 0 ? (size_t)bytes : 0;
#endif
}

static size_t stream_read(void *data, void *target, size_t count)
{
    Stream *stream = data;
    size_t copied = 0;
    while (copied < count && stream->position < stream->recording->bytes) {
        if (stream->position < stream->buffer_start ||
            stream->position - stream->buffer_start >= stream->buffer_bytes) {
            uint32_t remaining = stream->recording->bytes - stream->position;
            size_t read = remaining < sizeof(stream->buffer) ? remaining : sizeof(stream->buffer);
            stream->buffer_start = stream->position;
            stream->buffer_bytes = (uint32_t)read_at(stream->recording->file, stream->buffer, read,
                                                    stream->recording->offset + stream->position);
            if (!stream->buffer_bytes) break;
        }
        size_t local = stream->position - stream->buffer_start;
        size_t bytes = stream->buffer_bytes - local;
        if (bytes > count - copied) bytes = count - copied;
        memcpy((uint8_t *)target + copied, stream->buffer + local, bytes);
        copied += bytes;
        stream->position += (uint32_t)bytes;
    }
    return copied;
}

static drflac_bool32 stream_seek(void *data, int offset, drflac_seek_origin origin)
{
    Stream *stream = data;
    int64_t position = offset;
    if (origin == DRFLAC_SEEK_CUR) position += stream->position;
    if (origin == DRFLAC_SEEK_END) position += stream->recording->bytes;
    if (position < 0 || position > stream->recording->bytes) return DRFLAC_FALSE;
    stream->position = (uint32_t)position;
    return DRFLAC_TRUE;
}

static drflac_bool32 stream_tell(void *data, drflac_int64 *position)
{
    Stream *stream = data;
    *position = stream->position;
    return DRFLAC_TRUE;
}

static int decode(const Recording *recording, uint32_t start, int16_t *output)
{
    Stream stream;
    stream.recording = recording;
    stream.position = stream.buffer_start = stream.buffer_bytes = 0;
    drflac *decoder = drflac_open(stream_read, stream_seek, stream_tell, &stream, NULL);
    if (!decoder) return 0;
    uint32_t frames = window_size(recording, start);
    int ok = decoder->channels == 2 && decoder->bitsPerSample == 16 &&
             decoder->totalPCMFrameCount == recording->frames &&
             (!start || drflac_seek_to_pcm_frame(decoder, start)) &&
             drflac_read_pcm_frames_s16(decoder, frames, output) == frames;
    drflac_close(decoder);
    return ok;
}

uint32_t ivoire_bank_register(uintptr_t file, uint64_t file_size, uint64_t offset, uint32_t frames)
{
    for (uint32_t id = 1; id <= recording_count; ++id) {
        const Recording *recording = &recordings[id];
        if (recording->file == file && recording->offset == offset + 4)
            return recording->frames == frames ? id : 0;
    }

    uint8_t prefix[4];
    if (offset > file_size || file_size - offset < 4 ||
        read_at(file, prefix, sizeof(prefix), offset) != sizeof(prefix)) return 0;
    uint32_t bytes = (uint32_t)prefix[0] | (uint32_t)prefix[1] << 8 |
                     (uint32_t)prefix[2] << 16 | (uint32_t)prefix[3] << 24;
    if (!bytes || bytes > file_size - offset - 4) return 0;
    uint32_t pages = (frames - 1) / PAGE_FRAMES + 1;
    Recording recording = {file, offset + 4, bytes, frames, page_count, NULL};
    size_t size = 2 * sizeof(int16_t) * window_size(&recording, 0);
    if (recording_count == MAX_RECORDINGS || pages > MAX_PAGES - page_count ||
        size > ATTACK_LIMIT - attack_bytes) return 0;

    recording.attack = malloc(size);
    if (!recording.attack) return 0;
    if (!decode(&recording, 0, recording.attack)) {
        free(recording.attack);
        return 0;
    }

    uint32_t id = ++recording_count;
    recordings[id] = recording;
    attack_bytes += size;
    for (uint32_t page = 1; page < pages; ++page)
        page_recording[page_count + page] = (uint16_t)id;
    page_count += pages;
    return id;
}

uint32_t ivoire_bank_mark(void)
{
    return recording_count;
}

void ivoire_bank_discard(uint32_t mark)
{
    /* Registration can fail after priming part of a bank. Earlier banks stay open. */
    while (recording_count > mark) {
        Recording *recording = &recordings[recording_count--];
        attack_bytes -= 2 * sizeof(int16_t) * window_size(recording, 0);
        page_count = recording->first_page;
        free(recording->attack);
    }
}

static void request_page(uint32_t page, uint64_t stamp)
{
    atomic_store_explicit(&page_use[page], stamp, memory_order_relaxed);
    if (atomic_load_explicit(&page_slots[page], memory_order_relaxed) == 0)
        atomic_fetch_or_explicit(&requests[page / 64], UINT64_C(1) << (page % 64), memory_order_release);
}

static void rest(void)
{
#ifdef _WIN32
    Sleep(1);
#else
    const struct timespec interval = {0, 1000000};
    nanosleep(&interval, NULL);
#endif
}

static const int16_t *acquire_slot(uint32_t page, uint32_t *loan)
{
    uint32_t index = atomic_load_explicit(&page_slots[page], memory_order_acquire);
    if (index == 0 || index == PAGE_FAILED) return NULL;
    Slot *slot = &slots[index - 1];
    unsigned state = atomic_load_explicit(&slot->state, memory_order_relaxed);
    if (state & SLOT_WRITING ||
        !atomic_compare_exchange_strong_explicit(&slot->state, &state, state + 1,
                                                  memory_order_acquire, memory_order_relaxed))
        return NULL;
    if (slot->page != page) {
        atomic_fetch_sub_explicit(&slot->state, 1, memory_order_release);
        return NULL;
    }
    *loan = index;
    return slot->pcm;
}

/* A loan covers a mixer span. A stale directory lookup never grants access
 * unless the reader pins the slot and verifies its page after pinning.
 */
const int16_t *ivoire_bank_acquire(uint32_t id, uint32_t frame, int wait, uint32_t *loan)
{
    const Recording *recording = &recordings[id];
    uint32_t base = frame / PAGE_FRAMES;
    uint32_t last = (recording->frames - 1) / PAGE_FRAMES;
    uint64_t stamp = atomic_load_explicit(&epoch, memory_order_relaxed);
    for (uint32_t next = base + 1; next <= last && next <= base + 2; ++next)
        request_page(recording->first_page + next, stamp);
    *loan = 0;
    if (base == 0) return recording->attack;
    uint32_t page = recording->first_page + base;
    request_page(page, stamp);
    const int16_t *pcm = acquire_slot(page, loan);
    if (pcm) return pcm;
    if (!wait) return NULL;

    /* Offline tests advance faster than the device. Never wait in the mixer. */
    for (int attempt = 0; attempt < 1000; ++attempt) {
        if (atomic_load_explicit(&page_slots[page], memory_order_relaxed) == PAGE_FAILED) break;
        rest();
        pcm = acquire_slot(page, loan);
        if (pcm) return pcm;
        request_page(page, atomic_load_explicit(&epoch, memory_order_relaxed));
    }
    return NULL;
}

void ivoire_bank_release(uint32_t loan)
{
    atomic_fetch_sub_explicit(&slots[loan - 1].state, 1, memory_order_release);
}

static void fill_page(uint32_t page)
{
    if (atomic_load_explicit(&page_slots[page], memory_order_relaxed) != 0) return;
    const Recording *recording = &recordings[page_recording[page]];
    uint32_t victim = SLOT_COUNT;
    uint64_t oldest = UINT64_MAX;
    /* A requested future page is just as valuable as a page that is playing. */
    for (uint32_t index = 0; index < SLOT_COUNT; ++index) {
        Slot *slot = &slots[index];
        if (atomic_load_explicit(&slot->state, memory_order_relaxed)) continue;
        if (slot->page == 0) {
            victim = index;
            break;
        }
        uint64_t use = atomic_load_explicit(&page_use[slot->page], memory_order_relaxed);
        if (use < oldest) {
            oldest = use;
            victim = index;
        }
    }
    if (victim == SLOT_COUNT) return;
    Slot *slot = &slots[victim];
    unsigned idle = 0;
    if (!atomic_compare_exchange_strong_explicit(&slot->state, &idle, SLOT_WRITING,
                                                   memory_order_acquire, memory_order_relaxed)) return;
    if (slot->page != 0)
        atomic_store_explicit(&page_slots[slot->page], 0, memory_order_relaxed);

    uint32_t start = (page - recording->first_page) * PAGE_FRAMES;
    int ok = decode(recording, start, slot->pcm);
    slot->page = ok ? page : 0;
    atomic_store_explicit(&slot->state, 0, memory_order_release);
    atomic_store_explicit(&page_slots[page], ok ? victim + 1 : PAGE_FAILED, memory_order_release);
}

#ifdef _WIN32
static unsigned __stdcall decode_worker(void *arg)
#else
static void *decode_worker(void *arg)
#endif
{
    (void)arg;
    for (;;) {
        atomic_fetch_add_explicit(&epoch, 1, memory_order_relaxed);
        int work = 0;
        for (uint32_t index = 0; index < (page_count + 63) / 64; ++index) {
            if (!atomic_load_explicit(&requests[index], memory_order_relaxed)) continue;
            uint64_t pending = atomic_exchange_explicit(&requests[index], 0, memory_order_acquire);
            for (unsigned bit = 0; pending; ++bit, pending >>= 1) {
                if (!(pending & 1)) continue;
                fill_page(index * 64 + bit);
                work = 1;
            }
        }
        if (!work) rest();
    }
    return 0;
}

int ivoire_bank_start(void)
{
    /* The banks and decoder worker are shared by all audio device restarts. */
#ifdef _WIN32
    uintptr_t thread = _beginthreadex(NULL, 0, decode_worker, NULL, 0, NULL);
    if (!thread) return 0;
    CloseHandle((HANDLE)thread);
#else
    pthread_t thread;
    if (pthread_create(&thread, NULL, decode_worker, NULL) != 0) return 0;
    pthread_detach(thread);
#endif
    return 1;
}
