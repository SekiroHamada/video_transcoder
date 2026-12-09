# File Transcoder Setup

first install ubuntu (wsl) in powershell
```bash
wsl --install
```

now in ubuntu do this
```bash
sudo apt update
sudo apt install build-essential cmake pkg-config ffmpeg libavformat-dev libavcodec-dev libavutil-dev
```

now go inside your directory
```bash
cd "/mnt/c/Users/SYED SAAD ALI/Downloads/CS/Video Streaming System/video_transcoder/ffmpeg_transcoder"
```

now build the transcoder

```bash
cmake -S . -B build
cmake --build build
```

now run on a test video
```bash
./build/transcoder_demo tmp/vid_1/optimization_and_checkpoint_demo.mp4
```

you cant open the segments for that use this to create a text video of a particular segment then you can play it
```bash
cd tmp/vid_1/out/240p
cat init.mp4 seg_240_0005.m4s > test.mp4
ls -lh test.mp4
cd ../../../..
```
now open the folder 240p and run the text.mp4 (delete this file afterwards)

