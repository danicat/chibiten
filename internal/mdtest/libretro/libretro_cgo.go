// Copyright 2026 Daniela Petruzalek
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build cgo && (darwin || linux)

package libretro

/*
#cgo linux LDFLAGS: -ldl

#include <dlfcn.h>
#include <limits.h>
#include <stdarg.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define RETRO_DEVICE_NONE   0
#define RETRO_DEVICE_JOYPAD 1
#define RETRO_DEVICE_MASK   0xff

#define RETRO_DEVICE_ID_JOYPAD_B      0
#define RETRO_DEVICE_ID_JOYPAD_Y      1
#define RETRO_DEVICE_ID_JOYPAD_SELECT 2
#define RETRO_DEVICE_ID_JOYPAD_START  3
#define RETRO_DEVICE_ID_JOYPAD_UP     4
#define RETRO_DEVICE_ID_JOYPAD_DOWN   5
#define RETRO_DEVICE_ID_JOYPAD_LEFT   6
#define RETRO_DEVICE_ID_JOYPAD_RIGHT  7
#define RETRO_DEVICE_ID_JOYPAD_A      8
#define RETRO_DEVICE_ID_JOYPAD_X      9
#define RETRO_DEVICE_ID_JOYPAD_L      10
#define RETRO_DEVICE_ID_JOYPAD_R      11
#define RETRO_DEVICE_ID_JOYPAD_MASK   256

#define RETRO_ENVIRONMENT_SET_ROTATION          1
#define RETRO_ENVIRONMENT_GET_OVERSCAN          2
#define RETRO_ENVIRONMENT_GET_CAN_DUPE          3
#define RETRO_ENVIRONMENT_GET_SYSTEM_DIRECTORY  9
#define RETRO_ENVIRONMENT_SET_PIXEL_FORMAT      10
#define RETRO_ENVIRONMENT_SET_INPUT_DESCRIPTORS 11
#define RETRO_ENVIRONMENT_GET_VARIABLE          15
#define RETRO_ENVIRONMENT_SET_VARIABLES         16
#define RETRO_ENVIRONMENT_GET_VARIABLE_UPDATE   17
#define RETRO_ENVIRONMENT_SET_SUPPORT_NO_GAME   18
#define RETRO_ENVIRONMENT_GET_LOG_INTERFACE     27
#define RETRO_ENVIRONMENT_GET_SAVE_DIRECTORY    31
#define RETRO_ENVIRONMENT_SET_SYSTEM_AV_INFO    32
#define RETRO_ENVIRONMENT_SET_GEOMETRY          37
#define RETRO_ENVIRONMENT_GET_INPUT_BITMASKS    51

enum retro_pixel_format {
	RETRO_PIXEL_FORMAT_0RGB1555 = 0,
	RETRO_PIXEL_FORMAT_XRGB8888 = 1,
	RETRO_PIXEL_FORMAT_RGB565   = 2,
	RETRO_PIXEL_FORMAT_UNKNOWN  = INT_MAX
};

enum retro_log_level {
	RETRO_LOG_DEBUG = 0,
	RETRO_LOG_INFO,
	RETRO_LOG_WARN,
	RETRO_LOG_ERROR,
	RETRO_LOG_DUMMY = INT_MAX
};

struct retro_game_info {
	const char *path;
	const void *data;
	size_t      size;
	const char *meta;
};

struct retro_system_info {
	const char *library_name;
	const char *library_version;
	const char *valid_extensions;
	bool        need_fullpath;
	bool        block_extract;
};

struct retro_game_geometry {
	unsigned base_width;
	unsigned base_height;
	unsigned max_width;
	unsigned max_height;
	float    aspect_ratio;
};

struct retro_system_timing {
	double fps;
	double sample_rate;
};

struct retro_system_av_info {
	struct retro_game_geometry geometry;
	struct retro_system_timing timing;
};

struct retro_variable {
	const char *key;
	const char *value;
};

typedef void (*retro_log_printf_t)(enum retro_log_level level, const char *fmt, ...);
struct retro_log_callback {
	retro_log_printf_t log;
};

typedef bool    (*retro_environment_t)(unsigned cmd, void *data);
typedef void    (*retro_video_refresh_t)(const void *data, unsigned width, unsigned height, size_t pitch);
typedef void    (*retro_audio_sample_t)(int16_t left, int16_t right);
typedef size_t  (*retro_audio_sample_batch_t)(const int16_t *data, size_t frames);
typedef void    (*retro_input_poll_t)(void);
typedef int16_t (*retro_input_state_t)(unsigned port, unsigned device, unsigned index, unsigned id);

typedef unsigned (*fn_retro_api_version_t)(void);
typedef void     (*fn_retro_init_t)(void);
typedef void     (*fn_retro_deinit_t)(void);
typedef void     (*fn_retro_set_environment_t)(retro_environment_t);
typedef void     (*fn_retro_set_video_refresh_t)(retro_video_refresh_t);
typedef void     (*fn_retro_set_audio_sample_t)(retro_audio_sample_t);
typedef void     (*fn_retro_set_audio_sample_batch_t)(retro_audio_sample_batch_t);
typedef void     (*fn_retro_set_input_poll_t)(retro_input_poll_t);
typedef void     (*fn_retro_set_input_state_t)(retro_input_state_t);
typedef void     (*fn_retro_get_system_info_t)(struct retro_system_info *);
typedef void     (*fn_retro_get_system_av_info_t)(struct retro_system_av_info *);
typedef void     (*fn_retro_set_controller_port_device_t)(unsigned, unsigned);
typedef bool     (*fn_retro_load_game_t)(const struct retro_game_info *);
typedef void     (*fn_retro_unload_game_t)(void);
typedef void     (*fn_retro_run_t)(void);

#define COLOR_HASH_SIZE 8192
#define COLOR_HASH_MASK (COLOR_HASH_SIZE - 1)

typedef struct {
	const char *system_dir;
	const char *save_dir;

	char **opt_keys;
	char **opt_vals;
	int    opt_count;

	enum retro_pixel_format pixel_format;
	struct retro_system_av_info av_info;

	uint8_t *rgba_buf;
	size_t   rgba_cap;
	char     last_log[512];
	unsigned width;
	unsigned height;

	int      last_frame_non_black;
	int      last_frame_unique_colors;
	uint32_t last_frame_hash;
	int      non_black_frames;
	int      unique_colors_peak;

	double   audio_sum_sq;
	uint64_t audio_samples;
	int32_t  audio_peak;

	double   frame_audio_sum_sq;
	uint64_t frame_audio_samples;
	int32_t  frame_audio_peak;

	int16_t *frame_pcm_buf;
	size_t   frame_pcm_len;
	size_t   frame_pcm_cap;
	int      capture_pcm;

	uint16_t joypad_mask;

	uint32_t color_table[COLOR_HASH_SIZE];
} chibiten_core_state;

static chibiten_core_state g_state;

static void chibiten_log_cb(enum retro_log_level level, const char *fmt, ...) {
	if (level < RETRO_LOG_WARN || fmt == NULL) {
		return;
	}
	va_list ap;
	va_start(ap, fmt);
	vsnprintf(g_state.last_log, sizeof(g_state.last_log), fmt, ap);
	va_end(ap);
}

static bool chibiten_env_cb(unsigned cmd, void *data) {
	switch (cmd) {
	case RETRO_ENVIRONMENT_SET_ROTATION:
		return true;
	case RETRO_ENVIRONMENT_GET_OVERSCAN:
		if (data != NULL) {
			*(bool *)data = false;
		}
		return true;
	case RETRO_ENVIRONMENT_GET_CAN_DUPE:
		if (data != NULL) {
			*(bool *)data = true;
		}
		return true;
	case RETRO_ENVIRONMENT_GET_SYSTEM_DIRECTORY:
		if (data != NULL) {
			*(const char **)data = g_state.system_dir;
		}
		return true;
	case RETRO_ENVIRONMENT_GET_SAVE_DIRECTORY:
		if (data != NULL) {
			*(const char **)data = g_state.save_dir;
		}
		return true;
	case RETRO_ENVIRONMENT_SET_PIXEL_FORMAT: {
		if (data == NULL) {
			return false;
		}
		enum retro_pixel_format fmt = *(const enum retro_pixel_format *)data;
		if (fmt == RETRO_PIXEL_FORMAT_RGB565 ||
			fmt == RETRO_PIXEL_FORMAT_XRGB8888 ||
			fmt == RETRO_PIXEL_FORMAT_0RGB1555) {
			g_state.pixel_format = fmt;
			return true;
		}
		return false;
	}
	case RETRO_ENVIRONMENT_SET_INPUT_DESCRIPTORS:
		return true;
	case RETRO_ENVIRONMENT_SET_VARIABLES:
		return true;
	case RETRO_ENVIRONMENT_GET_VARIABLE: {
		if (data == NULL) {
			return false;
		}
		struct retro_variable *var = (struct retro_variable *)data;
		var->value = NULL;
		if (var->key == NULL) {
			return false;
		}
		for (int i = 0; i < g_state.opt_count; i++) {
			if (strcmp(g_state.opt_keys[i], var->key) == 0) {
				var->value = g_state.opt_vals[i];
				return true;
			}
		}
		return false;
	}
	case RETRO_ENVIRONMENT_GET_VARIABLE_UPDATE:
		if (data != NULL) {
			*(bool *)data = false;
		}
		return true;
	case RETRO_ENVIRONMENT_SET_SUPPORT_NO_GAME:
		return true;
	case RETRO_ENVIRONMENT_GET_LOG_INTERFACE:
		if (data != NULL) {
			((struct retro_log_callback *)data)->log = chibiten_log_cb;
			return true;
		}
		return false;
	case RETRO_ENVIRONMENT_SET_SYSTEM_AV_INFO:
		if (data != NULL) {
			g_state.av_info = *(const struct retro_system_av_info *)data;
			return true;
		}
		return false;
	case RETRO_ENVIRONMENT_SET_GEOMETRY:
		if (data != NULL) {
			g_state.av_info.geometry = *(const struct retro_game_geometry *)data;
			return true;
		}
		return false;
	case RETRO_ENVIRONMENT_GET_INPUT_BITMASKS:
		return true;
	default:
		return false;
	}
}

static inline int chibiten_insert_color(uint32_t rgb, int unique_count) {
	if (unique_count >= COLOR_HASH_SIZE - 128) {
		return unique_count;
	}
	uint32_t slot = (rgb * 2654435761u) & COLOR_HASH_MASK;
	for (;;) {
		uint32_t cur = g_state.color_table[slot];
		if (cur == rgb) {
			return unique_count;
		}
		if (cur == 0xFFFFFFFFu) {
			g_state.color_table[slot] = rgb;
			return unique_count + 1;
		}
		slot = (slot + 1) & COLOR_HASH_MASK;
	}
}

static void chibiten_video_cb(const void *data, unsigned width, unsigned height, size_t pitch) {
	if (data == NULL) {
		// Duplicate frame: carry forward metrics from the previous frame.
		if (g_state.last_frame_non_black > 0) {
			g_state.non_black_frames++;
		}
		return;
	}
	if (width == 0 || height == 0) {
		return;
	}

	size_t needed = (size_t)width * (size_t)height * 4;
	if (needed > g_state.rgba_cap) {
		uint8_t *nbuf = (uint8_t *)realloc(g_state.rgba_buf, needed);
		if (nbuf == NULL) {
			return;
		}
		g_state.rgba_buf = nbuf;
		g_state.rgba_cap = needed;
	}
	g_state.width = width;
	g_state.height = height;

	memset(g_state.color_table, 0xFF, sizeof(g_state.color_table));
	int non_black = 0;
	int unique_colors = 0;
	uint32_t frame_hash = 2166136261u;

	const uint8_t *src_bytes = (const uint8_t *)data;
	uint8_t *dst = g_state.rgba_buf;

	for (unsigned y = 0; y < height; y++) {
		const uint8_t *row = src_bytes + (size_t)y * pitch;
		if (g_state.pixel_format == RETRO_PIXEL_FORMAT_XRGB8888) {
			const uint32_t *px = (const uint32_t *)row;
			for (unsigned x = 0; x < width; x++) {
				uint32_t p = px[x];
				uint8_t r = (uint8_t)((p >> 16) & 0xFF);
				uint8_t g = (uint8_t)((p >> 8) & 0xFF);
				uint8_t b = (uint8_t)(p & 0xFF);
				*dst++ = r;
				*dst++ = g;
				*dst++ = b;
				*dst++ = 0xFF;
				frame_hash ^= r; frame_hash *= 16777619u;
				frame_hash ^= g; frame_hash *= 16777619u;
				frame_hash ^= b; frame_hash *= 16777619u;
				uint32_t rgb = ((uint32_t)r << 16) | ((uint32_t)g << 8) | (uint32_t)b;
				if (rgb != 0) {
					non_black++;
				}
				unique_colors = chibiten_insert_color(rgb, unique_colors);
			}
		} else if (g_state.pixel_format == RETRO_PIXEL_FORMAT_RGB565) {
			const uint16_t *px = (const uint16_t *)row;
			for (unsigned x = 0; x < width; x++) {
				uint16_t p = px[x];
				uint8_t r5 = (uint8_t)((p >> 11) & 0x1F);
				uint8_t g6 = (uint8_t)((p >> 5) & 0x3F);
				uint8_t b5 = (uint8_t)(p & 0x1F);
				uint8_t r = (uint8_t)((r5 << 3) | (r5 >> 2));
				uint8_t g = (uint8_t)((g6 << 2) | (g6 >> 4));
				uint8_t b = (uint8_t)((b5 << 3) | (b5 >> 2));
				*dst++ = r;
				*dst++ = g;
				*dst++ = b;
				*dst++ = 0xFF;
				frame_hash ^= r; frame_hash *= 16777619u;
				frame_hash ^= g; frame_hash *= 16777619u;
				frame_hash ^= b; frame_hash *= 16777619u;
				uint32_t rgb = ((uint32_t)r << 16) | ((uint32_t)g << 8) | (uint32_t)b;
				if (rgb != 0) {
					non_black++;
				}
				unique_colors = chibiten_insert_color(rgb, unique_colors);
			}
		} else {
			// RETRO_PIXEL_FORMAT_0RGB1555
			const uint16_t *px = (const uint16_t *)row;
			for (unsigned x = 0; x < width; x++) {
				uint16_t p = px[x];
				uint8_t r5 = (uint8_t)((p >> 10) & 0x1F);
				uint8_t g5 = (uint8_t)((p >> 5) & 0x1F);
				uint8_t b5 = (uint8_t)(p & 0x1F);
				uint8_t r = (uint8_t)((r5 << 3) | (r5 >> 2));
				uint8_t g = (uint8_t)((g5 << 3) | (g5 >> 2));
				uint8_t b = (uint8_t)((b5 << 3) | (b5 >> 2));
				*dst++ = r;
				*dst++ = g;
				*dst++ = b;
				*dst++ = 0xFF;
				frame_hash ^= r; frame_hash *= 16777619u;
				frame_hash ^= g; frame_hash *= 16777619u;
				frame_hash ^= b; frame_hash *= 16777619u;
				uint32_t rgb = ((uint32_t)r << 16) | ((uint32_t)g << 8) | (uint32_t)b;
				if (rgb != 0) {
					non_black++;
				}
				unique_colors = chibiten_insert_color(rgb, unique_colors);
			}
		}
	}

	g_state.last_frame_non_black = non_black;
	g_state.last_frame_unique_colors = unique_colors;
	g_state.last_frame_hash = frame_hash;
	if (non_black > 0) {
		g_state.non_black_frames++;
	}
	if (unique_colors > g_state.unique_colors_peak) {
		g_state.unique_colors_peak = unique_colors;
	}
}

static inline void chibiten_record_audio_sample(int16_t sample) {
	int32_t s = (int32_t)sample;
	int32_t a = s < 0 ? -s : s;
	if (a > g_state.audio_peak) {
		g_state.audio_peak = a;
	}
	if (a > g_state.frame_audio_peak) {
		g_state.frame_audio_peak = a;
	}
	double d = (double)s;
	double sq = d * d;
	g_state.audio_sum_sq += sq;
	g_state.frame_audio_sum_sq += sq;
}

static void chibiten_append_pcm(const int16_t *samples, size_t count) {
	if (!g_state.capture_pcm || count == 0) {
		return;
	}
	size_t needed = g_state.frame_pcm_len + count;
	if (needed > g_state.frame_pcm_cap) {
		size_t new_cap = g_state.frame_pcm_cap ? g_state.frame_pcm_cap * 2 : 4096;
		while (new_cap < needed) {
			new_cap *= 2;
		}
		int16_t *nbuf = (int16_t *)realloc(g_state.frame_pcm_buf, new_cap * sizeof(int16_t));
		if (nbuf == NULL) {
			return;
		}
		g_state.frame_pcm_buf = nbuf;
		g_state.frame_pcm_cap = new_cap;
	}
	memcpy(g_state.frame_pcm_buf + g_state.frame_pcm_len, samples, count * sizeof(int16_t));
	g_state.frame_pcm_len += count;
}

static void chibiten_audio_sample_cb(int16_t left, int16_t right) {
	chibiten_record_audio_sample(left);
	chibiten_record_audio_sample(right);
	g_state.audio_samples += 2;
	g_state.frame_audio_samples += 2;
	int16_t pair[2] = {left, right};
	chibiten_append_pcm(pair, 2);
}

static size_t chibiten_audio_batch_cb(const int16_t *data, size_t frames) {
	if (data == NULL || frames == 0) {
		return 0;
	}
	size_t count = frames * 2;
	for (size_t i = 0; i < count; i++) {
		chibiten_record_audio_sample(data[i]);
	}
	g_state.audio_samples += count;
	g_state.frame_audio_samples += count;
	chibiten_append_pcm(data, count);
	return frames;
}

static void chibiten_input_poll_cb(void) {
}

static int16_t chibiten_input_state_cb(unsigned port, unsigned device, unsigned index, unsigned id) {
	if (port != 0 || index != 0) {
		return 0;
	}
	if ((device & RETRO_DEVICE_MASK) != RETRO_DEVICE_JOYPAD) {
		return 0;
	}
	if (id == RETRO_DEVICE_ID_JOYPAD_MASK) {
		return (int16_t)g_state.joypad_mask;
	}
	if (id < 16) {
		return (g_state.joypad_mask & (1u << id)) ? 1 : 0;
	}
	return 0;
}

typedef struct {
	void *handle;
	fn_retro_api_version_t                api_version;
	fn_retro_init_t                       init;
	fn_retro_deinit_t                     deinit;
	fn_retro_set_environment_t            set_environment;
	fn_retro_set_video_refresh_t          set_video_refresh;
	fn_retro_set_audio_sample_t           set_audio_sample;
	fn_retro_set_audio_sample_batch_t     set_audio_sample_batch;
	fn_retro_set_input_poll_t             set_input_poll;
	fn_retro_set_input_state_t            set_input_state;
	fn_retro_get_system_info_t            get_system_info;
	fn_retro_get_system_av_info_t         get_system_av_info;
	fn_retro_set_controller_port_device_t set_controller_port_device;
	fn_retro_load_game_t                  load_game;
	fn_retro_unload_game_t                unload_game;
	fn_retro_run_t                        run;
} chibiten_core;

static const char *chibiten_core_open(chibiten_core *c, const char *path) {
	memset(c, 0, sizeof(*c));
	c->handle = dlopen(path, RTLD_LAZY | RTLD_LOCAL);
	if (c->handle == NULL) {
		const char *err = dlerror();
		return err ? err : "dlopen failed";
	}
	#define LOAD_SYM(field, name) do { \
		c->field = dlsym(c->handle, name); \
		if (c->field == NULL) { \
			dlclose(c->handle); \
			c->handle = NULL; \
			return "missing required libretro symbol: " name; \
		} \
	} while (0)

	LOAD_SYM(api_version,            "retro_api_version");
	LOAD_SYM(init,                   "retro_init");
	LOAD_SYM(deinit,                 "retro_deinit");
	LOAD_SYM(set_environment,        "retro_set_environment");
	LOAD_SYM(set_video_refresh,      "retro_set_video_refresh");
	LOAD_SYM(set_audio_sample,       "retro_set_audio_sample");
	LOAD_SYM(set_audio_sample_batch, "retro_set_audio_sample_batch");
	LOAD_SYM(set_input_poll,         "retro_set_input_poll");
	LOAD_SYM(set_input_state,        "retro_set_input_state");
	LOAD_SYM(get_system_info,        "retro_get_system_info");
	LOAD_SYM(get_system_av_info,     "retro_get_system_av_info");
	LOAD_SYM(load_game,              "retro_load_game");
	LOAD_SYM(unload_game,            "retro_unload_game");
	LOAD_SYM(run,                    "retro_run");
	#undef LOAD_SYM

	c->set_controller_port_device = dlsym(c->handle, "retro_set_controller_port_device");
	return NULL;
}

static void chibiten_core_close(chibiten_core *c) {
	if (c->handle != NULL) {
		dlclose(c->handle);
		c->handle = NULL;
	}
}

static void chibiten_state_reset(const char *system_dir, const char *save_dir) {
	free(g_state.rgba_buf);
	free(g_state.frame_pcm_buf);
	memset(&g_state, 0, sizeof(g_state));
	g_state.system_dir = system_dir;
	g_state.save_dir = save_dir;
	g_state.pixel_format = RETRO_PIXEL_FORMAT_0RGB1555;
}

static void chibiten_state_free(void) {
	free(g_state.rgba_buf);
	g_state.rgba_buf = NULL;
	g_state.rgba_cap = 0;
	free(g_state.frame_pcm_buf);
	g_state.frame_pcm_buf = NULL;
	g_state.frame_pcm_len = 0;
	g_state.frame_pcm_cap = 0;
	for (int i = 0; i < g_state.opt_count; i++) {
		free(g_state.opt_keys[i]);
		free(g_state.opt_vals[i]);
	}
	free(g_state.opt_keys);
	free(g_state.opt_vals);
	g_state.opt_keys = NULL;
	g_state.opt_vals = NULL;
	g_state.opt_count = 0;
}

static void chibiten_state_set_options(int count, char **keys, char **vals) {
	g_state.opt_count = count;
	g_state.opt_keys = keys;
	g_state.opt_vals = vals;
}

static unsigned chibiten_core_api_version(chibiten_core *c) {
	return c->api_version();
}

static void chibiten_core_wire_and_init(chibiten_core *c, struct retro_system_info *sys_info) {
	c->set_environment(chibiten_env_cb);
	c->set_video_refresh(chibiten_video_cb);
	c->set_audio_sample(chibiten_audio_sample_cb);
	c->set_audio_sample_batch(chibiten_audio_batch_cb);
	c->set_input_poll(chibiten_input_poll_cb);
	c->set_input_state(chibiten_input_state_cb);
	memset(sys_info, 0, sizeof(*sys_info));
	c->get_system_info(sys_info);
	c->init();
}

static bool chibiten_core_load_game(chibiten_core *c, const char *path, const void *data, size_t size) {
	struct retro_game_info info;
	memset(&info, 0, sizeof(info));
	info.path = path;
	info.data = data;
	info.size = size;
	if (!c->load_game(&info)) {
		return false;
	}
	c->get_system_av_info(&g_state.av_info);
	if (c->set_controller_port_device != NULL) {
		c->set_controller_port_device(0, RETRO_DEVICE_JOYPAD);
	}
	return true;
}

static void chibiten_core_run_frame(chibiten_core *c, uint16_t joypad_mask) {
	g_state.joypad_mask = joypad_mask;
	g_state.frame_audio_sum_sq = 0;
	g_state.frame_audio_samples = 0;
	g_state.frame_audio_peak = 0;
	g_state.frame_pcm_len = 0;
	c->run();
}

static void chibiten_core_unload_and_deinit(chibiten_core *c) {
	c->unload_game();
	c->deinit();
}

static void chibiten_core_deinit_only(chibiten_core *c) {
	c->deinit();
}

static chibiten_core_state *chibiten_state_ptr(void) {
	return &g_state;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

var coreMu sync.Mutex

func buttonToRetroMask(b Button) C.uint16_t {
	var m uint16
	if b&ButtonUp != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_UP
	}
	if b&ButtonDown != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_DOWN
	}
	if b&ButtonLeft != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_LEFT
	}
	if b&ButtonRight != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_RIGHT
	}
	if b&ButtonA != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_Y
	}
	if b&ButtonB != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_B
	}
	if b&ButtonC != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_A
	}
	if b&ButtonX != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_L
	}
	if b&ButtonY != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_X
	}
	if b&ButtonZ != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_R
	}
	if b&ButtonStart != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_START
	}
	if b&ButtonMode != 0 {
		m |= 1 << C.RETRO_DEVICE_ID_JOYPAD_SELECT
	}
	return C.uint16_t(m)
}

// Supported reports whether the headless libretro runner is compiled into this
// binary (requires cgo on darwin or linux).
func Supported() bool { return true }

func runCore(cfg Config, shotSet, captureSet map[int]struct{}) (*Report, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	coreMu.Lock()
	defer coreMu.Unlock()

	start := time.Now()

	cCorePath := C.CString(cfg.CorePath)
	defer C.free(unsafe.Pointer(cCorePath))

	var core C.chibiten_core
	if errMsg := C.chibiten_core_open(&core, cCorePath); errMsg != nil {
		return nil, fmt.Errorf("libretro: open core %q: %s", cfg.CorePath, C.GoString(errMsg))
	}
	defer C.chibiten_core_close(&core)

	if apiVer := C.chibiten_core_api_version(&core); apiVer != 1 {
		return nil, fmt.Errorf("libretro: core %q reports unsupported API version %d (expected 1)", cfg.CorePath, uint(apiVer))
	}

	var cSysDir *C.char
	if cfg.SystemDir != "" {
		cSysDir = C.CString(cfg.SystemDir)
		defer C.free(unsafe.Pointer(cSysDir))
	}
	cSaveDir := C.CString(cfg.SaveDir)
	defer C.free(unsafe.Pointer(cSaveDir))

	C.chibiten_state_reset(cSysDir, cSaveDir)
	defer C.chibiten_state_free()

	if len(cfg.CoreOptions) > 0 {
		n := len(cfg.CoreOptions)
		keys := (**C.char)(C.malloc(C.size_t(n) * C.size_t(unsafe.Sizeof((*C.char)(nil)))))
		vals := (**C.char)(C.malloc(C.size_t(n) * C.size_t(unsafe.Sizeof((*C.char)(nil)))))
		if keys == nil || vals == nil {
			C.free(unsafe.Pointer(keys))
			C.free(unsafe.Pointer(vals))
			return nil, fmt.Errorf("libretro: out of memory allocating %d core options", n)
		}
		keySlice := unsafe.Slice(keys, n)
		valSlice := unsafe.Slice(vals, n)
		i := 0
		for k, v := range cfg.CoreOptions {
			keySlice[i] = C.CString(k)
			valSlice[i] = C.CString(v)
			i++
		}
		C.chibiten_state_set_options(C.int(n), keys, vals)
	}

	var sysInfo C.struct_retro_system_info
	C.chibiten_core_wire_and_init(&core, &sysInfo)

	cContentPath := C.CString(cfg.ContentPath)
	defer C.free(unsafe.Pointer(cContentPath))

	var gameData []byte
	var dataPtr unsafe.Pointer
	var dataSize C.size_t
	if !bool(sysInfo.need_fullpath) {
		var err error
		gameData, err = os.ReadFile(cfg.ContentPath)
		if err != nil {
			C.chibiten_core_deinit_only(&core)
			return nil, fmt.Errorf("libretro: read content %q: %w", cfg.ContentPath, err)
		}
		if len(gameData) > 0 {
			dataPtr = C.CBytes(gameData)
			defer C.free(dataPtr)
			dataSize = C.size_t(len(gameData))
		}
	}

	if !bool(C.chibiten_core_load_game(&core, cContentPath, dataPtr, dataSize)) {
		st := C.chibiten_state_ptr()
		logMsg := C.GoString(&st.last_log[0])
		C.chibiten_core_deinit_only(&core)
		if logMsg != "" {
			return nil, fmt.Errorf("libretro: core %q failed to load %q: %s", cfg.CorePath, cfg.ContentPath, logMsg)
		}
		return nil, fmt.Errorf("libretro: core %q failed to load %q (verify BIOS files in %q if booting Sega CD)", cfg.CorePath, cfg.ContentPath, cfg.SystemDir)
	}
	defer C.chibiten_core_unload_and_deinit(&core)

	st := C.chibiten_state_ptr()
	var recorder *videoRecorder
	if cfg.VideoPath != "" || cfg.SlowmoPath != "" {
		if cfg.VideoPath != "" {
			st.capture_pcm = 1
		}
		recorder = newVideoRecorder(
			cfg.VideoPath,
			cfg.SlowmoPath,
			cfg.VideoScale,
			float64(st.av_info.timing.fps),
			float64(st.av_info.timing.sample_rate),
		)
		defer func() {
			if recorder != nil {
				_ = recorder.Close()
			}
		}()
	}

	var screenshots []string
	var captured map[int]*image.RGBA
	if len(captureSet) > 0 {
		captured = make(map[int]*image.RGBA, len(captureSet))
	}
	frameHashes := make(map[int]uint32, cfg.Frames)
	uniqueHashes := make(map[uint32]struct{}, 32)
	audioActiveFrames := 0
	frameAudioPeaks := make([]int, 0, cfg.Frames)
	telemetry := make([]FrameTelemetry, 0, cfg.Frames)

	for frame := 1; frame <= cfg.Frames; frame++ {
		mask := buttonToRetroMask(buttonsAtFrame(cfg.Inputs, frame))
		C.chibiten_core_run_frame(&core, mask)

		hasVideo := st.width > 0 && st.height > 0 && st.rgba_buf != nil
		var frameHash uint32
		if hasVideo {
			frameHash = uint32(st.last_frame_hash)
			frameHashes[frame] = frameHash
			uniqueHashes[frameHash] = struct{}{}
		}

		frameAudioPeaks = append(frameAudioPeaks, int(st.frame_audio_peak))
		audioActive := st.frame_audio_samples > 0 && int(st.frame_audio_peak) >= AudioActivePeakThreshold
		if audioActive {
			audioActiveFrames++
		}

		telemetry = append(telemetry, FrameTelemetry{
			Frame:       frame,
			HasVideo:    hasVideo,
			NonBlack:    int(st.last_frame_non_black) > 0,
			Hash:        frameHash,
			AudioActive: audioActive,
		})

		if recorder != nil && cfg.VideoRange.Contains(frame) && hasVideo {
			w := int(st.width)
			h := int(st.height)
			src := unsafe.Slice((*byte)(unsafe.Pointer(st.rgba_buf)), w*h*4)
			var pcm []int16
			if st.frame_pcm_len > 0 && st.frame_pcm_buf != nil {
				pcm = unsafe.Slice((*int16)(unsafe.Pointer(st.frame_pcm_buf)), int(st.frame_pcm_len))
			}
			if err := recorder.WriteFrame(src, w, h, pcm); err != nil {
				rec := recorder
				recorder = nil
				return nil, errors.Join(err, rec.closeStreams())
			}
		}

		_, wantShot := shotSet[frame]
		_, wantCapture := captureSet[frame]
		if wantShot || wantCapture {
			w := int(st.width)
			h := int(st.height)
			if w <= 0 || h <= 0 || st.rgba_buf == nil {
				return nil, fmt.Errorf("libretro: frame %d produced no video output", frame)
			}
			img := image.NewRGBA(image.Rect(0, 0, w, h))
			src := unsafe.Slice((*byte)(unsafe.Pointer(st.rgba_buf)), w*h*4)
			copy(img.Pix, src)
			if wantShot {
				shotPath := filepath.Join(cfg.OutDir, fmt.Sprintf("frame_%04d.png", frame))
				if err := savePNG(shotPath, img); err != nil {
					return nil, fmt.Errorf("libretro: %w", err)
				}
				screenshots = append(screenshots, shotPath)
			}
			if wantCapture {
				captured[frame] = img
			}
		}
	}

	var videoFrames, videoWidth, videoHeight int
	if recorder != nil {
		rec := recorder
		recorder = nil
		if err := rec.Close(); err != nil {
			return nil, err
		}
		videoFrames = rec.framesWritten
		videoWidth = rec.outW
		videoHeight = rec.outH
	}

	elapsed := time.Since(start)
	var audioRMS float64
	if st.audio_samples > 0 {
		audioRMS = math.Sqrt(float64(st.audio_sum_sq)/float64(st.audio_samples)) / 32768.0
	}
	audioPeak := float64(st.audio_peak) / 32768.0

	continuity := ComputeContinuity(telemetry)
	audioDropoutFrames := 0
	for _, span := range continuity.AudioDropoutSpans {
		audioDropoutFrames += span.Length
	}

	return &Report{
		CorePath:           cfg.CorePath,
		ContentPath:        cfg.ContentPath,
		FramesRun:          cfg.Frames,
		Width:              int(st.width),
		Height:             int(st.height),
		FPS:                float64(st.av_info.timing.fps),
		SampleRate:         float64(st.av_info.timing.sample_rate),
		NonBlackFrames:     int(st.non_black_frames),
		UniqueColorsPeak:   int(st.unique_colors_peak),
		UniqueFrames:       len(uniqueHashes),
		FrameHashes:        frameHashes,
		AudioRMS:           audioRMS,
		AudioPeak:          audioPeak,
		AudioActiveFrames:  audioActiveFrames,
		AudioDropoutFrames: audioDropoutFrames,
		Continuity:         continuity,
		FrameAudioPeaks:    frameAudioPeaks,
		Elapsed:            elapsed,
		ElapsedMS:          elapsed.Milliseconds(),
		Screenshots:        screenshots,
		VideoPath:          cfg.VideoPath,
		SlowmoPath:         cfg.SlowmoPath,
		VideoFrames:        videoFrames,
		VideoWidth:         videoWidth,
		VideoHeight:        videoHeight,
		CapturedFrames:     captured,
	}, nil
}
