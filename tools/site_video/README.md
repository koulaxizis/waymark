# Presentation video

A 36-second video of Waymark Remote made from the real app screens, rendered locally.

- `stage.html` + `stage.js`: one frame of the video for any time t (`seek(t)`), in English or Greek (`?lang=el`) and 16:9 or 9:16 (`?fmt=tall`). The screens are the real `remote/` Controller and the Agent window (`app/cmd/waymark-remote/frontend/`) with sample texts.
- `render.mjs`: draws 30 frames a second with Playwright and encodes them with FFmpeg (H.264, about 1–1.5 MB).
- `qr-sample.png`: a QR code of a link that leads nowhere, for the pairing scene.

```
python3 -m http.server 8765 &          # from the repo root
node tools/site_video/render.mjs       # assets/video/remote-{en,el}.mp4 + .webp posters, out/*-9x16.mp4
node tools/site_video/render.mjs --guide   # the three pictures of the "Set up in 3 steps" dialog
node tools/site_video/render.mjs --stills  # a few PNG frames in out/ to review
```

Timing follows a 96 BPM grid (one bar = 2.5 s). The music bed comes from Audio Works (36 s, 96 BPM, -16 LUFS) and is not kept in the repo. After a render, mux it in:
`ffmpeg -i assets/video/remote-en.mp4 -i bed.wav -map 0:v -map 1:a -c:v copy -c:a aac -b:a 128k -shortest -movflags +faststart remote-en-music.mp4`.
The 9:16 versions are for social posts and are not committed.

The music is **not** under the repository's MIT licence: it is CC BY-NC-SA 4.0, credit "Music: Christos Koulaxizis, with Claude. Made in orOS Studio with NULL JSFX. CC BY-NC-SA 4.0". See `assets/video/README.md`.
