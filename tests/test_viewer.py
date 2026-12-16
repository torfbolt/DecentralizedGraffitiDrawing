import json

import numpy as np
import pytest

import Viewer


@pytest.fixture
def viewer_env(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)
    saved = {
        name: getattr(Viewer, name, None)
        for name in ("img", "layers", "x_offset", "y_offset", "visible",
                     "need_to_set", "correct_pixels", "x_res", "y_res",
                     "bg_pixels_drawn", "wall", "wall_data", "replayTick",
                     "maxReplayTick", "eth1FilterEnabled", "hide",
                     "progressFilterEnabled", "background_color",
                     "show_animation_mask", "baseUrl")
    }
    yield Viewer
    for name, value in saved.items():
        setattr(Viewer, name, value)


def make_img(h=2, w=3):
    img = np.zeros((h, w, 4), dtype=np.uint8)
    img[:, :, 3] = 255
    img[0, 0] = [10, 20, 30, 255]
    img[1, 2, 3] = 0
    return img


def test_export_geometry_and_colors(viewer_env):
    Viewer.img = make_img()
    Viewer.layers = np.full((2, 3), -1, dtype=int)
    Viewer.layers[0, 1] = 2
    Viewer.x_offset = 5
    Viewer.y_offset = 7

    Viewer.export()

    with open("graffiti.json") as f:
        data = json.load(f)

    positions = {(p["x"], p["y"]): p for p in data}
    assert (5, 7) in positions
    assert (6, 8) in positions
    assert (8, 9) not in positions

    pixel = positions[(5, 7)]
    assert pixel["color"] == "1e140a"
    assert "prio" not in pixel
    assert positions[(6, 7)]["prio"] == 2


def test_export_skips_transparent(viewer_env):
    Viewer.img = make_img()
    Viewer.layers = np.full((2, 3), -1, dtype=int)
    Viewer.x_offset = 0
    Viewer.y_offset = 0

    Viewer.export()

    with open("graffiti.json") as f:
        data = json.load(f)
    assert len(data) == 5


def _parse_count_pixels(out):
    values = {}
    for line in out.splitlines():
        if line.startswith("Total pixels:"):
            values["total"] = int(line.split(":")[1].split()[0])
        elif line.startswith("Correct pixels:"):
            values["correct"] = int(line.split(":")[1].split()[0])
        elif line.startswith("Pixels left:"):
            values["left"] = int(line.split(":")[1].split()[0])
    return values


@pytest.mark.parametrize(
    "visible, need_to_set, correct_pixels, expected",
    [
        # all visible, all correct, nothing left to set
        (
            np.ones((2, 3), dtype=bool),
            np.zeros((2, 3), dtype=bool),
            np.ones((2, 3), dtype=bool),
            {"total": 6, "correct": 6, "left": 0},
        ),
        # one pixel needs setting, all correct otherwise
        (
            np.ones((2, 3), dtype=bool),
            np.array([[True, False, False], [False, False, False]]),
            np.ones((2, 3), dtype=bool),
            {"total": 6, "correct": 6, "left": 1},
        ),
        # half visible, all correct
        (
            np.array([[True, True, False], [False, False, False]]),
            np.zeros((2, 3), dtype=bool),
            np.ones((2, 3), dtype=bool),
            {"total": 2, "correct": 2, "left": 0},
        ),
    ],
)
def test_count_pixels_totals(viewer_env, capsys, visible, need_to_set, correct_pixels, expected):
    Viewer.img = make_img()
    Viewer.visible = visible
    Viewer.need_to_set = need_to_set
    Viewer.correct_pixels = correct_pixels
    Viewer.x_res = 3
    Viewer.y_res = 2
    Viewer.bg_pixels_drawn = 0

    Viewer.countPixels()

    values = _parse_count_pixels(capsys.readouterr().out)
    assert values == expected
    assert values["total"] == int(np.sum(visible))
    assert values["correct"] == int(np.sum(correct_pixels) - np.sum(~visible))
    assert values["left"] == int(np.sum(need_to_set))


def test_get_pixel_wall_data_urls(viewer_env, monkeypatch):
    class FakeResponse:
        status_code = 200

        def json(self):
            if "graffitiwall" in FakeResponse.last_url:
                return {"data": [{"x": 5, "y": 7, "color": "1e140a", "slot": 3, "validator": 0}]}
            return {"data": {"slot": 42}}

    urls = []

    def fake_get(url):
        urls.append(url)
        FakeResponse.last_url = url
        return FakeResponse()

    monkeypatch.setattr("requests.get", fake_get)
    Viewer.baseUrl = "https://beaconcha.in/api/v1/"

    wall = Viewer.getPixelWallData()

    assert urls == [
        "https://beaconcha.in/api/v1/graffitiwall?startSlot=0",
        "https://beaconcha.in/api/v1/block/latest",
    ]
    assert len(wall) == 1
    assert Viewer.maxReplayTick == 42


def test_paint_wall_maps_colors(viewer_env):
    Viewer.wall = np.zeros((20, 20, 4), dtype=np.uint8)
    Viewer.wall_data = [
        {"x": 5, "y": 7, "color": "1e140a", "slot": 1, "validator": 0},
        {"x": 6, "y": 7, "color": "ff0000", "slot": 5, "validator": 0},
        {"x": 7, "y": 7, "color": "00ff00", "slot": 100, "validator": 0},
    ]
    Viewer.replayTick = 10
    Viewer.eth1FilterEnabled = False
    Viewer.background_color = [255, 255, 255]

    Viewer.paintWall()

    painted = Viewer.wall[7, 5]
    assert tuple(painted[:3]) == (10, 20, 30)
    assert painted[3] == Viewer.DRAWN
    assert tuple(Viewer.wall[7, 6][:3]) == (0, 0, 255)
    assert Viewer.wall[7, 6][3] == Viewer.DRAWN
    # future pixels (slot > replayTick) are skipped entirely
    assert Viewer.wall[7, 7][3] == Viewer.NOT_DRAWN


def test_paint_image_correct_and_missing(viewer_env):
    img = make_img(4, 4)
    img[1, 1] = [10, 20, 30, 255]
    img[3, 3] = [255, 255, 255, 255]
    Viewer.img = img
    Viewer.hide = False
    Viewer.eth1FilterEnabled = False
    Viewer.progressFilterEnabled = False
    Viewer.x_offset = 0
    Viewer.y_offset = 0
    Viewer.x_res = 4
    Viewer.y_res = 4
    Viewer.show_animation_mask = np.ones((4, 4), dtype=bool)

    wall = np.zeros((4, 4, 4), dtype=np.uint8)
    wall[..., 3] = Viewer.DRAWN
    wall[0, 0, :3] = img[0, 0, :3]
    Viewer.wall = wall

    Viewer.paintImage()

    assert Viewer.correct_pixels[0, 0]
    assert not Viewer.correct_pixels[1, 1]
    assert Viewer.bg_pixels_drawn == 1