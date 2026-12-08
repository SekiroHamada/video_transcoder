#pragma once

// Transcoder: reads information from video files and (later) creates
// HLS segments from them. Uses FFmpeg's libraries (libavformat/libavcodec).
//
// Header-only: just #include "transcoder.hpp" wherever you need it.
// Link the program with libavformat, libavcodec and libavutil.
//
//   Transcoder t;
//   int seconds = t.get_duration("input.mp4");

#include <algorithm>
#include <cmath>
#include <filesystem>
#include <fstream>
#include <memory>
#include <string>
#include <system_error>
#include <utility>
#include <vector>

#include <fcntl.h>
#include <spawn.h>
#include <sys/wait.h>

extern "C" {
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/display.h>
}

extern char** environ;

// Internal helpers. "inline" lets this header be included from many .cpp
// files in one program without "multiple definition" link errors.
namespace transcoder_detail {

// Closes an AVFormatContext automatically when it goes out of scope,
// so every early "return" below still frees FFmpeg's memory.
struct FormatContextCloser {
    void operator()(AVFormatContext* ctx) const {
        if (ctx) {
            avformat_close_input(&ctx);
        }
    }
};
using FormatContextPtr = std::unique_ptr<AVFormatContext, FormatContextCloser>;

// Opens a media file and reads its stream information.
// Returns nullptr if the file can't be opened or isn't a media file.
inline FormatContextPtr open_media(const std::string& path) {
    AVFormatContext* raw = nullptr;
    if (avformat_open_input(&raw, path.c_str(), nullptr, nullptr) < 0) {
        return nullptr;  // FFmpeg frees raw itself on failure
    }
    FormatContextPtr ctx(raw);
    if (avformat_find_stream_info(ctx.get(), nullptr) < 0) {
        return nullptr;
    }
    return ctx;
}

// Rotation of a video stream in degrees (0, 90, 180 or 270), read from its
// display matrix. Phones store portrait video as landscape + this rotation.
inline int stream_rotation(const AVStream* stream) {
    const int32_t* matrix = nullptr;

#if LIBAVCODEC_VERSION_INT >= AV_VERSION_INT(60, 29, 100)  // FFmpeg 6.1+
    const AVPacketSideData* side = av_packet_side_data_get(
        stream->codecpar->coded_side_data,
        stream->codecpar->nb_coded_side_data,
        AV_PKT_DATA_DISPLAYMATRIX);
    if (side) {
        matrix = reinterpret_cast<const int32_t*>(side->data);
    }
#else
    matrix = reinterpret_cast<const int32_t*>(
        av_stream_get_side_data(stream, AV_PKT_DATA_DISPLAYMATRIX, nullptr));
#endif

    if (!matrix) {
        return 0;
    }
    double angle = av_display_rotation_get(matrix);  // NaN if matrix is invalid
    if (std::isnan(angle)) {
        return 0;
    }
    int degrees = static_cast<int>(std::lround(angle)) % 360;
    return degrees < 0 ? degrees + 360 : degrees;
}

// True if the file has at least one audio stream.
inline bool has_audio(const std::string& path) {
    FormatContextPtr ctx = open_media(path);
    if (!ctx) {
        return false;
    }
    return av_find_best_stream(ctx.get(), AVMEDIA_TYPE_AUDIO, -1, -1, nullptr, 0) >= 0;
}

// One output quality: its height ("720"), target video and audio bitrates.
struct Rung {
    int height;
    int video_kbps;
    int audio_kbps;
};

// The quality ladder, highest first.
inline const std::vector<Rung>& ladder() {
    static const std::vector<Rung> rungs = {
        {1080, 5000, 128},
        {720, 2800, 128},
        {480, 1400, 96},
        {360, 800, 96},
        {240, 400, 64},
    };
    return rungs;
}

// Runs a program directly (no shell, so file names can never be
// interpreted as commands). stdout/stderr go to log_path.
// Returns the program's exit code, or -1 if it couldn't be started.
inline int run_process(const std::vector<std::string>& args, const std::string& log_path) {
    std::vector<char*> argv;
    for (const std::string& a : args) {
        argv.push_back(const_cast<char*>(a.c_str()));
    }
    argv.push_back(nullptr);

    posix_spawn_file_actions_t actions;
    posix_spawn_file_actions_init(&actions);
    posix_spawn_file_actions_addopen(&actions, STDOUT_FILENO, log_path.c_str(),
                                     O_WRONLY | O_CREAT | O_TRUNC, 0644);
    posix_spawn_file_actions_adddup2(&actions, STDOUT_FILENO, STDERR_FILENO);

    pid_t pid;
    int rc = posix_spawnp(&pid, argv[0], &actions, nullptr, argv.data(), environ);
    posix_spawn_file_actions_destroy(&actions);
    if (rc != 0) {
        return -1;
    }

    int status = 0;
    if (waitpid(pid, &status, 0) < 0 || !WIFEXITED(status)) {
        return -1;
    }
    return WEXITSTATUS(status);
}

}  // namespace transcoder_detail

class Transcoder {
public:
    Transcoder() {
        // Only print real errors from FFmpeg, not its informational messages.
        av_log_set_level(AV_LOG_ERROR);
    }

    // Length of the video in seconds (rounded to the nearest second).
    // Returns -1 if the file can't be opened or has no duration.
    int get_duration(const std::string& video_path) const {
        transcoder_detail::FormatContextPtr ctx = transcoder_detail::open_media(video_path);
        if (!ctx) {
            return -1;
        }

        // 1st choice: duration of the whole container, in microseconds.
        if (ctx->duration != AV_NOPTS_VALUE && ctx->duration > 0) {
            return static_cast<int>(std::lround(
                static_cast<double>(ctx->duration) / AV_TIME_BASE));
        }

        // Fallback: duration of the video stream, in that stream's time base.
        int index = av_find_best_stream(ctx.get(), AVMEDIA_TYPE_VIDEO, -1, -1, nullptr, 0);
        if (index < 0) {
            return -1;
        }
        const AVStream* stream = ctx->streams[index];
        if (stream->duration == AV_NOPTS_VALUE || stream->duration <= 0) {
            return -1;
        }
        return static_cast<int>(std::lround(stream->duration * av_q2d(stream->time_base)));
    }

    // Resolution of the best video stream as {width, height}, e.g. {1920, 1080}.
    // Accounts for rotation metadata, so a portrait phone video returns {1080, 1920}.
    // Returns {-1, -1} on any error or if the file has no video stream.
    std::vector<int> check_max_resolution(const std::string& video_path) const {
        const std::vector<int> error = {-1, -1};

        transcoder_detail::FormatContextPtr ctx = transcoder_detail::open_media(video_path);
        if (!ctx) {
            return error;
        }

        // The "best" video stream (skips cover-art images and secondary tracks).
        int index = av_find_best_stream(ctx.get(), AVMEDIA_TYPE_VIDEO, -1, -1, nullptr, 0);
        if (index < 0) {
            return error;
        }

        const AVStream* stream = ctx->streams[index];
        int width = stream->codecpar->width;
        int height = stream->codecpar->height;
        if (width <= 0 || height <= 0) {
            return error;
        }

        // A 90° or 270° rotation means the video is displayed sideways.
        int rotation = transcoder_detail::stream_rotation(stream);
        if (rotation == 90 || rotation == 270) {
            std::swap(width, height);
        }

        return {width, height};
    }

    // Transcodes the video into HLS segments of 4 seconds, in every quality
    // from `quality` down to 240 (e.g. 720 -> 720p, 480p, 360p, 240p).
    //
    //   video_path : e.g. tmp/vid_123/input.mp4
    //   quality    : shorter side of the source, e.g. 1080 or 720
    //                (min of the two numbers from check_max_resolution)
    //   duration   : length in seconds, from get_duration (used to check
    //                that every quality covers the whole video)
    //
    // Output goes next to the input file:
    //   tmp/vid_123/out/master.m3u8
    //   tmp/vid_123/out/720p/playlist.m3u8, init.mp4,
    //                        seg_720_0000.m4s, seg_720_0001.m4s, ...
    //   tmp/vid_123/transcode.log   (FFmpeg's output, for debugging)
    //
    // Returns the paths of all created files, or an empty list on any error
    // (in which case out/ is removed).
    std::vector<std::string> create_segments(const std::string& video_path,
                                             int quality, int duration) const {
        namespace fs = std::filesystem;
        using transcoder_detail::Rung;
        std::error_code ec;

        if (quality <= 0 || duration <= 0 || !fs::is_regular_file(video_path, ec)) {
            return {};
        }

        // Pick the qualities at or below the source (never upscale).
        std::vector<Rung> rungs;
        for (const Rung& r : transcoder_detail::ladder()) {
            if (r.height <= quality) {
                rungs.push_back(r);
            }
        }
        if (rungs.empty()) {
            // Tiny source (below 240): keep its own size as the only quality.
            rungs.push_back({quality, 300, 64});
        }

        // Fresh out/ folder (removing leftovers from a failed earlier run).
        const fs::path video_dir = fs::path(video_path).parent_path();
        const fs::path out_dir = video_dir / "out";
        fs::remove_all(out_dir, ec);
        for (const Rung& r : rungs) {
            fs::create_directories(out_dir / (std::to_string(r.height) + "p"), ec);
            if (ec) {
                return {};
            }
        }

        const bool audio = transcoder_detail::has_audio(video_path);
        const int n = static_cast<int>(rungs.size());
        const int segment_seconds = 4;

        // Decode once, split into n copies, scale each so its SHORTER side
        // equals the rung height (works for landscape and portrait videos).
        std::string filter = "[0:v]split=" + std::to_string(n);
        for (int i = 0; i < n; ++i) {
            filter += "[s" + std::to_string(i) + "]";
        }
        for (int i = 0; i < n; ++i) {
            const std::string h = std::to_string(rungs[i].height);
            filter += ";[s" + std::to_string(i) + "]scale=w='if(gt(iw,ih),-2," + h +
                      ")':h='if(gt(iw,ih)," + h + ",-2)'[v" + std::to_string(i) + "]";
        }

        std::vector<std::string> args = {
            "ffmpeg", "-hide_banner", "-nostdin", "-y",
            "-i", video_path,
            "-filter_complex", filter,
        };

        // One HLS output per quality, all fed from the same decode.
        for (int i = 0; i < n; ++i) {
            const Rung& r = rungs[i];
            const std::string name = std::to_string(r.height);
            const fs::path dir = out_dir / (name + "p");

            args.insert(args.end(), {"-map", "[v" + std::to_string(i) + "]"});
            if (audio) {
                args.insert(args.end(), {"-map", "0:a:0",
                                         "-c:a", "aac",
                                         "-b:a", std::to_string(r.audio_kbps) + "k",
                                         "-ac", "2"});
            }
            args.insert(args.end(), {
                "-c:v", "libx264",
                "-preset", "veryfast",
                "-pix_fmt", "yuv420p",
                "-b:v", std::to_string(r.video_kbps) + "k",
                "-maxrate", std::to_string(r.video_kbps * 107 / 100) + "k",
                "-bufsize", std::to_string(r.video_kbps * 3 / 2) + "k",
                // A keyframe exactly every 4 s, so every segment starts
                // cleanly and all qualities switch at the same points.
                "-force_key_frames",
                "expr:gte(t,n_forced*" + std::to_string(segment_seconds) + ")",
                "-sc_threshold", "0",
                "-f", "hls",
                "-hls_time", std::to_string(segment_seconds),
                "-hls_playlist_type", "vod",
                "-hls_flags", "independent_segments",
                "-hls_segment_type", "fmp4",
                "-hls_fmp4_init_filename", "init.mp4",
                "-hls_segment_filename", (dir / ("seg_" + name + "_%04d.m4s")).string(),
                (dir / "playlist.m3u8").string(),
            });
        }

        const std::string log_path = (video_dir / "transcode.log").string();
        if (transcoder_detail::run_process(args, log_path) != 0) {
            fs::remove_all(out_dir, ec);
            return {};
        }

        // master.m3u8 lists every quality so the player can switch between them.
        std::ofstream master(out_dir / "master.m3u8");
        master << "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n";
        for (const Rung& r : rungs) {
            const std::string folder = std::to_string(r.height) + "p";
            // Read the real output size (e.g. 1280x720, or 720x1280 for portrait).
            std::vector<int> size = check_max_resolution((out_dir / folder / "playlist.m3u8").string());
            if (size[0] <= 0) {
                fs::remove_all(out_dir, ec);
                return {};
            }
            const int bandwidth = (r.video_kbps * 107 / 100 + (audio ? r.audio_kbps : 0)) * 1000;
            master << "#EXT-X-STREAM-INF:BANDWIDTH=" << bandwidth
                   << ",RESOLUTION=" << size[0] << "x" << size[1] << "\n"
                   << folder << "/playlist.m3u8\n";
        }
        master.close();
        if (!master) {
            fs::remove_all(out_dir, ec);
            return {};
        }

        // Check every quality has enough segments to cover the duration.
        const int expected = (duration + segment_seconds - 1) / segment_seconds;
        std::vector<std::string> files;
        for (const Rung& r : rungs) {
            const fs::path dir = out_dir / (std::to_string(r.height) + "p");
            int segments = 0;
            for (const auto& entry : fs::directory_iterator(dir, ec)) {
                if (entry.path().extension() == ".m4s") {
                    ++segments;
                }
            }
            if (segments < expected - 1 || !fs::exists(dir / "playlist.m3u8", ec)) {
                fs::remove_all(out_dir, ec);
                return {};
            }
        }
        for (const auto& entry : fs::recursive_directory_iterator(out_dir, ec)) {
            if (entry.is_regular_file()) {
                files.push_back(entry.path().string());
            }
        }
        std::sort(files.begin(), files.end());
        return files;
    }
};
