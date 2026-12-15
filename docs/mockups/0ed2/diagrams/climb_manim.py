"""The climb scene as a Manim scene: M7 option (a), for comparison with the steps in piece.yaml.

Unrun: Manim is not installed on the mockup's host, and this file claims nothing about feasibility. It shows
what an agent or the author writes under option (a): a Python class per animation, with the cue times and
the theme's colours that tudeo would hand it through the environment (M8 a), rendered by `manim render`
inside its own Python environment, with Cairo, Pango and, for formulae, LaTeX.
"""
import json
import os

from manim import DOWN, LEFT, RIGHT, UP, Circle, FadeIn, FadeOut, Rectangle, Scene, Text, VGroup, config

CUES = json.loads(os.environ["TUDEO_CUES"])    # {"mockup": 3.1, "review": 5.6, "accept": 7.4}, in seconds
THEME = json.loads(os.environ["TUDEO_THEME"])  # roles resolved to colours: {"node": "#F6F3EC", ...}
GATES = ["defined", "mockup", "function", "design", "implementation", "unit", "integrate", "validate",
         "release"]

config.background_color = THEME["background"]


class Climb(Scene):
    def construct(self):
        rungs = VGroup(*[
            VGroup(Rectangle(width=3.4, height=0.55, color=THEME["stroke"], fill_color=THEME["node"],
                             fill_opacity=1),
                   Text(g, font="DejaVu Sans", color=THEME["text"]).scale(0.4))
            for g in GATES]).arrange(UP, buff=0.22).shift(UP * 0.6)
        token = VGroup(Circle(radius=0.38, color=THEME["emphasis"]),
                       Text("9f31", font="DejaVu Sans").scale(0.35))
        token.next_to(rungs[0], LEFT, buff=0.6)
        badge = Text("review", font="DejaVu Sans", color=THEME["muted"]).scale(0.3)
        self.add(rungs, token)

        self.wait_until_cue("mockup")
        self.play(token.animate.next_to(rungs[1], LEFT, buff=0.6), run_time=1)
        badge.next_to(token, LEFT)
        self.play(FadeIn(badge), run_time=0.3)

        self.wait_until_cue("review")
        commit = Text("Reviewed: 9f31 mockup", font="DejaVu Sans", color=THEME["text"]).scale(0.35)
        commit.to_edge(RIGHT).shift(DOWN * 2)
        self.play(FadeIn(commit), run_time=0.4)

        self.wait_until_cue("accept")
        self.play(FadeOut(badge), rungs[1][0].animate.set_fill(THEME["stroke"]),
                  rungs[2][0].animate.set_stroke(THEME["emphasis"]), run_time=0.5)

    def wait_until_cue(self, name):
        # Manim keeps its own clock; tudeo's word-position cue times (TQ5) pace the scene.
        gap = CUES[name] - self.renderer.time
        if gap > 0:
            self.wait(gap)
