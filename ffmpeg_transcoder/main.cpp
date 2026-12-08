#include <algorithm>
#include <iostream>

#include "transcoder.hpp"

int main(int argc, char* argv[]) {
    if (argc < 2) {
        std::cerr << "Usage: " << argv[0] << " <video file>\n";
        return 1;
    }

    Transcoder t;
    std::string path = argv[1];

    int duration = t.get_duration(path);
    std::vector<int> res = t.check_max_resolution(path);

    std::cout << "Duration:   " << duration << " s\n";
    std::cout << "Resolution: [" << res[0] << "," << res[1] << "]\n";

    if (duration <= 0 || res[0] <= 0) {
        std::cerr << "Could not read the video.\n";
        return 1;
    }

    // Quality = the shorter side (1920x1080 -> 1080, portrait 1080x1920 -> 1080).
    int quality = std::min(res[0], res[1]);
    std::cout << "Quality:    " << quality << "p\n";
    std::cout << "Creating segments...\n";

    std::vector<std::string> files = t.create_segments(path, quality, duration);
    if (files.empty()) {
        std::cerr << "Segmenting failed. See transcode.log next to the video.\n";
        return 1;
    }

    std::cout << "Created " << files.size() << " files:\n";
    for (const std::string& f : files) {
        std::cout << "  " << f << "\n";
    }
    return 0;
}
