# Waymark Remote on a tech desk: a 3D still made with Blender's Python module (bpy 5.x), rendered locally with Cycles.
#
#   python -m venv v && v/bin/pip install bpy
#   v/bin/python tools/site_3d/desk.py --lang en --shot wide --out out/desk-en-wide.png [--samples 160]
#
# The screens are the real Remote screenshots in assets/remote/ (made by tools/site_mockups.mjs).
# Everything else is built from simple shapes here: no downloaded models or textures.
import argparse, math, os, sys
import bpy

ap = argparse.ArgumentParser()
ap.add_argument("--lang", default="en", choices=["en", "el"])
ap.add_argument("--shot", default="wide", choices=["wide", "close", "og"])
ap.add_argument("--out", default="out/desk.png")
ap.add_argument("--samples", type=int, default=160)
ap.add_argument("--assets", default="assets/remote")
a = ap.parse_args(sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else sys.argv[1:])

bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene
PINE = (0.36, 0.66, 0.62)  # #5ca89e, the palette's accent on dark


def mat(name, color, rough=0.5, metal=0.0, emit=None, strength=1.0, image=None):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    nt = m.node_tree
    b = nt.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value = (*color, 1)
    b.inputs["Roughness"].default_value = rough
    b.inputs["Metallic"].default_value = metal
    if image:
        tex = nt.nodes.new("ShaderNodeTexImage")
        tex.image = bpy.data.images.load(os.path.abspath(image))
        tex.interpolation = "Cubic"
        nt.links.new(tex.outputs["Color"], b.inputs["Emission Color"])
        b.inputs["Base Color"].default_value = (0, 0, 0, 1)  # a screen only gives light
        b.inputs["Emission Strength"].default_value = strength
        b.inputs["Roughness"].default_value = 0.12
    elif emit:
        b.inputs["Emission Color"].default_value = (*emit, 1)
        b.inputs["Emission Strength"].default_value = strength
    return m


def box(name, size, loc, m, bevel=0.0, rot=(0, 0, 0)):
    bpy.ops.mesh.primitive_cube_add(size=1, location=loc, rotation=rot)
    o = bpy.context.object
    o.name = name
    o.scale = size
    bpy.ops.object.transform_apply(scale=True)
    if bevel:
        bv = o.modifiers.new("bevel", "BEVEL")
        bv.width, bv.segments = bevel, 4
    o.data.materials.append(m)
    bpy.ops.object.shade_smooth()
    return o


def screen(name, w, h, loc, rot, img, strength):
    bpy.ops.mesh.primitive_plane_add(size=1, location=loc, rotation=rot)
    o = bpy.context.object
    o.name = name
    o.scale = (w, h, 1)
    o.data.materials.append(mat(name + "-m", (0, 0, 0), image=img, strength=strength))
    return o


# ---- materials ----
desk_m = mat("desk", (0.018, 0.021, 0.021), rough=0.38)
alu = mat("alu", (0.11, 0.125, 0.125), rough=0.32, metal=0.85)
black = mat("black", (0.012, 0.014, 0.014), rough=0.35)
keys = mat("keys", (0.05, 0.055, 0.055), rough=0.55)
knob = mat("knob", (0.03, 0.03, 0.03), rough=0.4)
cap = mat("cap", (0.6, 0.62, 0.6), rough=0.4)
led = mat("led", (0, 0, 0), emit=PINE, strength=6)
amber = mat("amber", (0, 0, 0), emit=(0.85, 0.55, 0.12), strength=4)

# ---- desk and back wall ----
box("desk", (10, 3.2, 0.06), (0, 0.4, -0.03), desk_m, bevel=0.01)
bpy.ops.mesh.primitive_plane_add(size=1, location=(0, 2.0, 1.2), rotation=(math.radians(90), 0, 0))
wall = bpy.context.object
wall.scale = (8, 3, 1)
wall.data.materials.append(mat("wall", (0.006, 0.009, 0.009), rough=0.95))

# ---- laptop ----
LW, LD = 1.0, 0.68
lap = bpy.data.objects.new("laptop", None)
sc.collection.objects.link(lap)
base = box("base", (LW, LD, 0.025), (0, 0, 0.0125), alu, bevel=0.012)
box("keyboard", (LW * 0.86, LD * 0.42, 0.003), (0, 0.1, 0.026), keys, bevel=0.002)
box("pad", (LW * 0.32, LD * 0.24, 0.002), (0, -0.2, 0.0255), mat("pad", (0.09, 0.1, 0.1), rough=0.25, metal=0.6), bevel=0.003)
hinge = bpy.data.objects.new("hinge", None)
sc.collection.objects.link(hinge)
hinge.location = (0, LD / 2, 0.025)
hinge.rotation_euler = (math.radians(-14), 0, 0)  # lid opened a little past upright
lid = box("lid", (LW, 0.012, LD), (0, 0, LD / 2), alu, bevel=0.01)
bez = box("bezel", (LW * 0.985, 0.002, LD * 0.975), (0, -0.0065, LD / 2), black, bevel=0.004)
ratio = 837 / 1200
sw = LW * 0.94
scr = screen("lapscreen", sw, sw * ratio, (0, -0.0078, LD / 2 + 0.004), (math.radians(90), 0, 0), f"{a.assets}/controller-{a.lang}.webp", 2.2)
for o in (lid, bez, scr):
    o.parent = hinge
for o in (base, hinge):
    o.parent = lap
for o in bpy.data.objects:
    if o.name in ("keyboard", "pad"):
        o.parent = lap
lap.location = (-0.25, 0.35, 0)
lap.rotation_euler = (0, 0, math.radians(8))

# ---- phone, lying on the desk, turned toward the camera ----
PW, PH = 0.36, 0.72
ph = box("phone", (PW, PH, 0.018), (0, 0, 0.009), black, bevel=0.03)
pscr = screen("phonescreen", PW * 0.92, PW * 0.92 * 2, (0, 0, 0.0185), (0, 0, 0), f"{a.assets}/phone-{a.lang}.webp", 2.0)
pscr.parent = ph
ph.location = (0.78, -0.05, 0)
ph.rotation_euler = (0, 0, math.radians(-16))

# ---- a small mixer strip behind, out of focus ----
mx = box("mixer", (1.7, 0.6, 0.08), (0.2, 1.35, 0.04), mat("mixer", (0.03, 0.035, 0.035), rough=0.5), bevel=0.01)
for i in range(12):
    x = -0.55 + i * 0.13
    for j in range(3):
        bpy.ops.mesh.primitive_cylinder_add(radius=0.022, depth=0.03, location=(x, 1.48 - j * 0.09, 0.095))
        bpy.context.object.data.materials.append(knob)
    box(f"fader{i}", (0.03, 0.05, 0.02), (x, 1.15 + (i % 4) * 0.012, 0.09), cap, bevel=0.004)
    if i % 3 != 2:
        box(f"led{i}", (0.012, 0.012, 0.004), (x, 1.62, 0.082), led if i % 5 else amber)

# ---- light ----
def area(name, loc, rot, size, color, energy):
    bpy.ops.object.light_add(type="AREA", location=loc, rotation=[math.radians(r) for r in rot])
    l = bpy.context.object
    l.name = name
    l.data.size = size
    l.data.color = color
    l.data.energy = energy
    return l

area("key", (-1.6, -1.4, 2.2), (55, 0, -40), 1.4, (1.0, 0.95, 0.9), 120)
area("rim", (1.8, 1.6, 1.0), (70, 0, 140), 1.0, PINE, 140)
area("fill", (0.5, -2.5, 0.6), (85, 0, 10), 2.5, (0.75, 0.85, 0.85), 8)
world = bpy.data.worlds.new("w")
sc.world = world
world.use_nodes = True
world.node_tree.nodes["Background"].inputs["Color"].default_value = (0.004, 0.006, 0.006, 1)

# ---- camera ----
shots = {
    "wide": ((0.95, -2.75, 1.15), (0.15, 0.25, 0.32), 52, (1600, 1000), 1.6),
    "close": ((1.8, -1.6, 1.0), (0.72, -0.02, 0.04), 55, (1600, 1000), 2.0),
    "og": ((0.55, -3.1, 1.3), (-0.55, 0.3, 0.22), 36, (1200, 630), 2.4),
}
cl, tg, lens, (rx, ry), fstop = shots[a.shot]
bpy.ops.object.camera_add(location=cl)
cam = bpy.context.object
sc.camera = cam
cam.data.lens = lens
tgt = bpy.data.objects.new("target", None)
sc.collection.objects.link(tgt)
tgt.location = tg
c = cam.constraints.new("TRACK_TO")
c.target = tgt
c.track_axis, c.up_axis = "TRACK_NEGATIVE_Z", "UP_Y"
cam.data.dof.use_dof = True
cam.data.dof.focus_object = tgt
cam.data.dof.aperture_fstop = fstop

# ---- render ----
sc.render.engine = "CYCLES"
sc.cycles.device = "CPU"
sc.cycles.samples = a.samples
sc.cycles.use_denoising = True
sc.render.resolution_x, sc.render.resolution_y = rx, ry
sc.render.resolution_percentage = 100
sc.view_settings.view_transform = "Standard"
sc.view_settings.look = "Medium Contrast"
sc.render.filepath = os.path.abspath(a.out)
sc.render.image_settings.file_format = "PNG"
bpy.ops.render.render(write_still=True)
print("wrote", a.out)
