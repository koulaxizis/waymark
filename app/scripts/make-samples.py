#!/usr/bin/env python3
"""Makes the two sample presentations in internal/samples/files (Proposal 16,
point 3). Needs ffmpeg, python-pptx and reportlab, and the DejaVu fonts.
Run from app/: python3 scripts/make-samples.py"""
import os
import subprocess
import tempfile

from pptx import Presentation
from pptx.dml.color import RGBColor
from pptx.util import Inches, Pt
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.pdfgen import canvas

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "internal", "samples", "files")
DEJAVU = "/usr/share/fonts/truetype/dejavu/"
GREEN = RGBColor(0x1F, 0x5C, 0x4A)


def video(tmp):
    mp4, png = os.path.join(tmp, "sample.mp4"), os.path.join(tmp, "poster.png")
    text = "drawtext=fontfile=" + DEJAVU + "DejaVuSans-Bold.ttf:text='Waymark video test %{eif\\:t+1\\:d}'" \
        ":fontcolor=white:fontsize=36:x=(w-tw)/2:y=(h-th)/2"
    subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=0x1f5c4a:s=640x360:d=4," + text,
                    "-c:v", "libx264", "-pix_fmt", "yuv420p", "-profile:v", "baseline", "-r", "15",
                    "-movflags", "+faststart", mp4], check=True)
    subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-i", mp4, "-frames:v", "1", png], check=True)
    return mp4, png


def pptx(tmp):
    prs = Presentation()
    prs.slide_width, prs.slide_height = Inches(13.333), Inches(7.5)
    blank = prs.slide_layouts[6]

    def slide(title, body, notes, font=None):
        s = prs.slides.add_slide(blank)
        s.background.fill.solid()
        s.background.fill.fore_color.rgb = RGBColor(0xF4, 0xF7, 0xF5)
        tf = s.shapes.add_textbox(Inches(0.8), Inches(0.6), Inches(11.7), Inches(1.4)).text_frame
        tf.text = title
        r = tf.paragraphs[0].runs[0]
        r.font.size, r.font.bold, r.font.color.rgb = Pt(44), True, GREEN
        if font:
            r.font.name = font
        bt = s.shapes.add_textbox(Inches(0.8), Inches(2.3), Inches(11.7), Inches(4)).text_frame
        bt.word_wrap = True
        for i, line in enumerate(body):
            p = bt.paragraphs[0] if i == 0 else bt.add_paragraph()
            p.text = line
            p.runs[0].font.size = Pt(28)
            if font:
                p.runs[0].font.name = font
        s.notes_slide.notes_text_frame.text = notes
        return s

    slide("Waymark sample, slide 1 of 6", ["Δείγμα παρουσίασης για τις δοκιμές του Waymark Remote.",
          "Next, Previous, Black screen, End: the slide number should follow."],
          "Speaker notes of slide 1. Σημειώσεις ομιλητή της διαφάνειας 1.")
    slide("Slide 2: Greek and English", ["Ελληνικό κείμενο με τόνους: άλφα, βήτα, γάμμα.",
          "The Controller shows this slide, the next one and these notes."],
          "Notes 2: the next slide has a font that this laptop does not have.")
    slide("Slide 3: a missing font", ["This text asks for the font “Waymark Test Sans”.",
          "The presentation check should say it is missing."],
          "Notes 3: PowerPoint shows another font here. That is expected.", font="Waymark Test Sans")
    hidden = slide("Slide 4: hidden", ["This slide is hidden and should not appear in the show."], "Notes 4: hidden slide.")
    hidden._element.set("show", "0")
    v = slide("Slide 5: a video", ["The video below is inside the file (MP4, H.264).",
              "It should play in PowerPoint on Windows."], "Notes 5: press play on the video.")
    mp4, png = video(tmp)
    v.shapes.add_movie(mp4, Inches(3.67), Inches(4.0), Inches(6), Inches(3.375), poster_frame_image=png, mime_type="video/mp4")
    slide("Slide 6: the end", ["End of the sample. Τέλος του δείγματος."], "Notes 6: press End or Black screen.")
    prs.save(os.path.join(OUT, "Waymark sample.pptx"))


def pdf():
    pdfmetrics.registerFont(TTFont("DV", DEJAVU + "DejaVuSans.ttf"))
    pdfmetrics.registerFont(TTFont("DVB", DEJAVU + "DejaVuSans-Bold.ttf"))
    w, h = 960, 540
    c = canvas.Canvas(os.path.join(OUT, "Waymark sample.pdf"), pagesize=(w, h))
    c.setTitle("Waymark sample")
    c.setAuthor("Waymark")
    pages = [("Waymark sample, page 1 of 5", "Δείγμα PDF για τον ενσωματωμένο viewer."),
             ("Page 2", "Next and Previous should move one page."),
             ("Page 3", "Black screen hides the page, press it again to show it."),
             ("Page 4", "Go to: type 2 and press Enter."),
             ("Page 5: the end", "Τέλος του δείγματος.")]
    for i, (title, body) in enumerate(pages):
        c.setFillColorRGB(0.957, 0.969, 0.961)
        c.rect(0, 0, w, h, fill=1, stroke=0)
        c.setFillColorRGB(0.122, 0.361, 0.290)
        c.rect(0, h - 14, w * (i + 1) / len(pages), 14, fill=1, stroke=0)
        c.setFont("DVB", 40)
        c.drawString(60, h - 120, title)
        c.setFillColorRGB(0.1, 0.12, 0.11)
        c.setFont("DV", 26)
        c.drawString(60, h - 200, body)
        c.setFont("DVB", 120)
        c.setFillColorRGB(0.122, 0.361, 0.290)
        c.drawRightString(w - 60, 60, str(i + 1))
        c.showPage()
    c.save()


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        pptx(tmp)
    pdf()
