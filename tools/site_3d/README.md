# 3D desk render

`desk.py` builds a small tech desk (laptop, Android phone, a mixer strip) from simple shapes and renders it with Cycles on the CPU. The screens are the real Remote screenshots in `assets/remote/`. No models or textures are downloaded.

```
python3 -m venv v && v/bin/pip install bpy        # Blender as a Python module (bpy 5.3)
v/bin/python tools/site_3d/desk.py --shot og --out out/desk-og.png --samples 256
v/bin/python tools/site_3d/desk.py --lang el --shot wide --out out/desk-el-wide.png --samples 160
```

Shots: `wide` (1600×1000, media kit), `close` (1600×1000, the phone), `og` (1200×630, the background of `og-image.png`).
Save as WebP into `assets/3d/`; `tools/site_mockups.mjs` then puts the heading on `desk-og.webp` to make `og-image.png`.
About 3 minutes a shot on 4 cores at 160 samples.
